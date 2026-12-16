// Package ledger implements a double-entry money ledger with idempotent transfers.
package ledger

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalid           = errors.New("invalid request")
	ErrNotFound          = errors.New("account not found")
	ErrExists            = errors.New("account already exists")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrCurrencyMismatch  = errors.New("currency mismatch")
	ErrKeyReused         = errors.New("idempotency key reused with a different request")
	ErrOverflow          = errors.New("balance overflow")
)

// Account balances are integers in minor units (satang, cents). Never floats.
type Account struct {
	ID            string `json:"id"`
	Currency      string `json:"currency"`
	Balance       int64  `json:"balance"`
	AllowNegative bool   `json:"allow_negative"`
}

type TransferRequest struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

type Entry struct {
	AccountID string `json:"account_id"`
	Amount    int64  `json:"amount"`
}

type Transfer struct {
	ID        string    `json:"id"`
	Currency  string    `json:"currency"`
	Entries   []Entry   `json:"entries"`
	CreatedAt time.Time `json:"created_at"`
}

// Event is an outbox record, written atomically with the transfer it describes.
type Event struct {
	ID       int64
	Type     string
	Transfer Transfer
}

// MaxKeyLen bounds Idempotency-Key values. Keys are kept for the life of the
// store, so an unbounded key is an unbounded memory cost.
const MaxKeyLen = 255

// Store is the persistence boundary (a port). Adapters live outside this
// package, for example internal/store/memory. Post must be atomic: balance
// changes, the idempotency record and the outbox event all commit, or none do.
type Store interface {
	CreateAccount(ctx context.Context, a Account) error
	GetAccount(ctx context.Context, id string) (Account, error)
	Post(ctx context.Context, key string, req TransferRequest) (t Transfer, replayed bool, err error)
}

// Validate checks everything that can be checked without reading state.
func (r TransferRequest) Validate() error {
	if r.From == "" || r.To == "" || r.From == r.To || r.Amount <= 0 || !ValidCurrency(r.Currency) {
		return ErrInvalid
	}
	return nil
}

// ValidKey checks an Idempotency-Key without reading state.
func ValidKey(key string) bool {
	return key != "" && len(key) <= MaxKeyLen
}

func ValidCurrency(c string) bool {
	if len(c) != 3 {
		return false
	}
	for _, ch := range c {
		if ch < 'A' || ch > 'Z' {
			return false
		}
	}
	return true
}
