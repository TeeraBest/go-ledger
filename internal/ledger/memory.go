package ledger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"math"
	"slices"
	"sync"
	"time"
)

type record struct {
	req      TransferRequest
	transfer Transfer
}

// Memory is a concurrency-safe, in-memory Store.
type Memory struct {
	mu        sync.Mutex
	accounts  map[string]Account
	keys      map[string]record
	events    []Event
	nextEvent int64
}

var _ Store = (*Memory)(nil)

func NewMemory() *Memory {
	return &Memory{accounts: map[string]Account{}, keys: map[string]record{}}
}

func (m *Memory) CreateAccount(_ context.Context, a Account) error {
	if a.ID == "" || !ValidCurrency(a.Currency) || a.Balance != 0 {
		return ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[a.ID]; ok {
		return ErrExists
	}
	m.accounts[a.ID] = a
	return nil
}

func (m *Memory) GetAccount(_ context.Context, id string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accounts[id]
	if !ok {
		return Account{}, ErrNotFound
	}
	return a, nil
}

func (m *Memory) Post(ctx context.Context, key string, req TransferRequest) (Transfer, bool, error) {
	if key == "" {
		return Transfer{}, false, ErrInvalid
	}
	if err := req.Validate(); err != nil {
		return Transfer{}, false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Transfer{}, false, err
	}

	if rec, ok := m.keys[key]; ok {
		if rec.req != req {
			return Transfer{}, false, ErrKeyReused
		}
		return clone(rec.transfer), true, nil
	}

	from, ok1 := m.accounts[req.From]
	to, ok2 := m.accounts[req.To]
	switch {
	case !ok1 || !ok2:
		return Transfer{}, false, ErrNotFound
	case from.Currency != req.Currency || to.Currency != req.Currency:
		return Transfer{}, false, ErrCurrencyMismatch
	case !from.AllowNegative && from.Balance < req.Amount:
		return Transfer{}, false, ErrInsufficientFunds
	case from.Balance < math.MinInt64+req.Amount || to.Balance > math.MaxInt64-req.Amount:
		return Transfer{}, false, ErrOverflow
	}

	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return Transfer{}, false, err
	}
	t := Transfer{
		ID:        hex.EncodeToString(id),
		Currency:  req.Currency,
		Entries:   []Entry{{req.From, -req.Amount}, {req.To, req.Amount}},
		CreatedAt: time.Now().UTC(),
	}

	// Nothing below can fail, so the whole posting is atomic under the lock.
	from.Balance -= req.Amount
	to.Balance += req.Amount
	m.accounts[from.ID], m.accounts[to.ID] = from, to
	m.keys[key] = record{req, t}
	m.nextEvent++
	m.events = append(m.events, Event{ID: m.nextEvent, Type: "transfer.posted", Transfer: t})
	return clone(t), false, nil
}

// Pending returns unpublished outbox events, oldest first.
func (m *Memory) Pending(context.Context) ([]Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := slices.Clone(m.events)
	for i := range out {
		out[i].Transfer = clone(out[i].Transfer)
	}
	return out, nil
}

// MarkPublished removes an event from the outbox.
func (m *Memory) MarkPublished(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = slices.DeleteFunc(m.events, func(e Event) bool { return e.ID == id })
	return nil
}

func clone(t Transfer) Transfer {
	t.Entries = slices.Clone(t.Entries)
	return t
}
