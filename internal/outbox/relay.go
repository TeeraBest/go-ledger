// Package outbox delivers committed ledger events to a message broker.
package outbox

import (
	"context"

	"github.com/TeeraBest/go-ledger/internal/ledger"
)

type Source interface {
	Pending(ctx context.Context) ([]ledger.Event, error)
	MarkPublished(ctx context.Context, id int64) error
}

type Publisher interface {
	Publish(ctx context.Context, e ledger.Event) error
}

// Flush publishes pending events in order and stops at the first failure.
// An event is marked only after the broker accepts it, so delivery is
// at-least-once and consumers must deduplicate on Event.Transfer.ID.
func Flush(ctx context.Context, s Source, p Publisher) error {
	events, err := s.Pending(ctx)
	if err != nil {
		return err
	}
	for _, e := range events {
		if err := p.Publish(ctx, e); err != nil {
			return err
		}
		if err := s.MarkPublished(ctx, e.ID); err != nil {
			return err
		}
	}
	return nil
}
