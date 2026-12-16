package ledger

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sync"
	"testing"
)

var ctx = context.Background()

func setup(t *testing.T, funds int64) *Memory {
	t.Helper()
	m := NewMemory()
	for _, a := range []Account{
		{ID: "bank", Currency: "THB", AllowNegative: true},
		{ID: "alice", Currency: "THB"},
		{ID: "bob", Currency: "THB"},
		{ID: "usd", Currency: "USD"},
	} {
		if err := m.CreateAccount(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	if funds > 0 {
		if _, _, err := m.Post(ctx, "seed", TransferRequest{"bank", "alice", funds, "THB"}); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func balance(t *testing.T, m *Memory, id string) int64 {
	t.Helper()
	a, err := m.GetAccount(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return a.Balance
}

func TestPostRejects(t *testing.T) {
	cases := []struct {
		name string
		key  string
		req  TransferRequest
		want error
	}{
		{"missing key", "", TransferRequest{"alice", "bob", 1, "THB"}, ErrInvalid},
		{"zero amount", "k", TransferRequest{"alice", "bob", 0, "THB"}, ErrInvalid},
		{"negative amount", "k", TransferRequest{"alice", "bob", -1, "THB"}, ErrInvalid},
		{"same account", "k", TransferRequest{"alice", "alice", 1, "THB"}, ErrInvalid},
		{"bad currency", "k", TransferRequest{"alice", "bob", 1, "baht"}, ErrInvalid},
		{"unknown account", "k", TransferRequest{"alice", "nobody", 1, "THB"}, ErrNotFound},
		{"currency mismatch", "k", TransferRequest{"alice", "usd", 1, "THB"}, ErrCurrencyMismatch},
		{"insufficient funds", "k", TransferRequest{"alice", "bob", 101, "THB"}, ErrInsufficientFunds},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := setup(t, 100)
			if _, _, err := m.Post(ctx, c.key, c.req); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			if balance(t, m, "alice") != 100 || balance(t, m, "bob") != 0 {
				t.Fatal("rejected transfer changed balances")
			}
			if ev, _ := m.Pending(ctx); len(ev) != 1 {
				t.Fatal("rejected transfer wrote an outbox event")
			}
		})
	}
}

func TestRetryReturnsOriginalTransfer(t *testing.T) {
	m := setup(t, 100)
	req := TransferRequest{"alice", "bob", 40, "THB"}
	first, replayed, err := m.Post(ctx, "k", req)
	if err != nil || replayed {
		t.Fatalf("first: replayed=%v err=%v", replayed, err)
	}
	second, replayed, err := m.Post(ctx, "k", req)
	if err != nil || !replayed || second.ID != first.ID {
		t.Fatalf("retry: id=%s replayed=%v err=%v", second.ID, replayed, err)
	}
	if got := balance(t, m, "alice"); got != 60 {
		t.Fatalf("alice = %d, want 60", got)
	}
}

func TestKeyReuseWithDifferentBody(t *testing.T) {
	m := setup(t, 100)
	if _, _, err := m.Post(ctx, "k", TransferRequest{"alice", "bob", 40, "THB"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Post(ctx, "k", TransferRequest{"alice", "bob", 41, "THB"}); !errors.Is(err, ErrKeyReused) {
		t.Fatalf("got %v", err)
	}
}

func TestOverflow(t *testing.T) {
	m := setup(t, math.MaxInt64)
	if _, _, err := m.Post(ctx, "k", TransferRequest{"bank", "alice", 1, "THB"}); !errors.Is(err, ErrOverflow) {
		t.Fatalf("got %v", err)
	}
}

func TestConcurrentRetriesPostOnce(t *testing.T) {
	m := setup(t, 1000)
	var wg sync.WaitGroup
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := m.Post(ctx, "same", TransferRequest{"alice", "bob", 10, "THB"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := balance(t, m, "bob"); got != 10 {
		t.Fatalf("bob = %d, want 10: money moved more than once", got)
	}
}

func TestNoDoubleSpend(t *testing.T) {
	m := setup(t, 100)
	var wg sync.WaitGroup
	for i := range 500 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := m.Post(ctx, fmt.Sprint("k", i), TransferRequest{"alice", "bob", 1, "THB"})
			if err != nil && !errors.Is(err, ErrInsufficientFunds) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if a, b := balance(t, m, "alice"), balance(t, m, "bob"); a != 0 || b != 100 {
		t.Fatalf("alice=%d bob=%d, want 0 and 100", a, b)
	}
}

func TestMoneyIsConserved(t *testing.T) {
	m := setup(t, 10_000)
	ids := []string{"bank", "alice", "bob"}
	r := rand.New(rand.NewPCG(1, 2))
	for i := range 20_000 {
		_, _, _ = m.Post(ctx, fmt.Sprint("k", i), TransferRequest{ids[r.IntN(3)], ids[r.IntN(3)], r.Int64N(500), "THB"})
		if sum := balance(t, m, "bank") + balance(t, m, "alice") + balance(t, m, "bob"); sum != 0 {
			t.Fatalf("after %d transfers balances sum to %d, want 0", i, sum)
		}
	}
}
