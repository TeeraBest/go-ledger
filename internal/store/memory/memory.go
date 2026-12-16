// Package memory is an in-process adapter for ledger.Store. It is the only
// store today; a PostgreSQL adapter would sit beside it and satisfy the same port.
package memory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/TeeraBest/go-ledger/internal/ledger"
)

type record struct {
	req      ledger.TransferRequest
	transfer ledger.Transfer
}

// Store is a concurrency-safe, in-memory ledger.Store that also serves as the
// outbox source for the relay.
type Store struct {
	mu        sync.Mutex
	accounts  map[string]ledger.Account
	keys      map[string]record
	events    []ledger.Event
	nextEvent int64
}

var _ ledger.Store = (*Store)(nil)

// New returns an empty Store.
func New() *Store {
	return &Store{accounts: map[string]ledger.Account{}, keys: map[string]record{}}
}

func (m *Store) CreateAccount(_ context.Context, a ledger.Account) error {
	if a.ID == "" || !ledger.ValidCurrency(a.Currency) || a.Balance != 0 {
		return ledger.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[a.ID]; ok {
		return ledger.ErrExists
	}
	m.accounts[a.ID] = a
	return nil
}

func (m *Store) GetAccount(_ context.Context, id string) (ledger.Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accounts[id]
	if !ok {
		return ledger.Account{}, ledger.ErrNotFound
	}
	return a, nil
}

func (m *Store) Post(ctx context.Context, key string, req ledger.TransferRequest) (ledger.Transfer, bool, error) {
	if !ledger.ValidKey(key) {
		return ledger.Transfer{}, false, ledger.ErrInvalid
	}
	if err := req.Validate(); err != nil {
		return ledger.Transfer{}, false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return ledger.Transfer{}, false, err
	}

	if rec, ok := m.keys[key]; ok {
		if rec.req != req {
			return ledger.Transfer{}, false, ledger.ErrKeyReused
		}
		return clone(rec.transfer), true, nil
	}

	from, ok1 := m.accounts[req.From]
	to, ok2 := m.accounts[req.To]
	switch {
	case !ok1 || !ok2:
		return ledger.Transfer{}, false, ledger.ErrNotFound
	case from.Currency != req.Currency || to.Currency != req.Currency:
		return ledger.Transfer{}, false, ledger.ErrCurrencyMismatch
	case !from.AllowNegative && from.Balance < req.Amount:
		return ledger.Transfer{}, false, ledger.ErrInsufficientFunds
	case from.Balance < math.MinInt64+req.Amount || to.Balance > math.MaxInt64-req.Amount:
		return ledger.Transfer{}, false, ledger.ErrOverflow
	}

	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return ledger.Transfer{}, false, err
	}
	t := ledger.Transfer{
		ID:       hex.EncodeToString(id),
		Currency: req.Currency,
		Entries: []ledger.Entry{
			{AccountID: req.From, Amount: -req.Amount},
			{AccountID: req.To, Amount: req.Amount},
		},
		CreatedAt: time.Now().UTC(),
	}

	// Nothing below can fail, so the whole posting is atomic under the lock.
	from.Balance -= req.Amount
	to.Balance += req.Amount
	m.accounts[from.ID], m.accounts[to.ID] = from, to
	m.keys[key] = record{req, t}
	m.nextEvent++
	m.events = append(m.events, ledger.Event{ID: m.nextEvent, Type: "transfer.posted", Transfer: t})
	return clone(t), false, nil
}

// Pending returns unpublished outbox events, oldest first.
func (m *Store) Pending(context.Context) ([]ledger.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := slices.Clone(m.events)
	for i := range out {
		out[i].Transfer = clone(out[i].Transfer)
	}
	return out, nil
}

// MarkPublished removes an event from the outbox.
func (m *Store) MarkPublished(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = slices.DeleteFunc(m.events, func(e ledger.Event) bool { return e.ID == id })
	return nil
}

func clone(t ledger.Transfer) ledger.Transfer {
	t.Entries = slices.Clone(t.Entries)
	return t
}
