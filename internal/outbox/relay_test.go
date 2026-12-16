package outbox

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/TeeraBest/go-ledger/internal/ledger"
	"github.com/TeeraBest/go-ledger/internal/store/memory"
)

type fake struct {
	failAt int64
	got    []int64
}

func (f *fake) Publish(_ context.Context, e ledger.Event) error {
	if e.ID == f.failAt {
		return errors.New("broker down")
	}
	f.got = append(f.got, e.ID)
	return nil
}

func TestFlushResumesAfterBrokerFailure(t *testing.T) {
	ctx := context.Background()
	m := memory.New()
	_ = m.CreateAccount(ctx, ledger.Account{ID: "a", Currency: "THB", AllowNegative: true})
	_ = m.CreateAccount(ctx, ledger.Account{ID: "b", Currency: "THB"})
	for i := range 3 {
		if _, _, err := m.Post(ctx, fmt.Sprint(i), ledger.TransferRequest{From: "a", To: "b", Amount: 1, Currency: "THB"}); err != nil {
			t.Fatal(err)
		}
	}
	p := &fake{failAt: 2}
	if err := Flush(ctx, m, p); err == nil {
		t.Fatal("expected broker error")
	}
	if left, _ := m.Pending(ctx); len(left) != 2 {
		t.Fatalf("%d events pending, want 2", len(left))
	}
	p.failAt = 0
	if err := Flush(ctx, m, p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.got, []int64{1, 2, 3}) {
		t.Fatalf("published %v, want [1 2 3]", p.got)
	}
}
