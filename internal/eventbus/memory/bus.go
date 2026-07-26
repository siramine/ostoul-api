package memory

import (
	"context"
	"sync"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Bus is a process-local EventBus for development and tests.
type Bus struct {
	mu   sync.RWMutex
	subs []eventbus.Subscription
}

func New() *Bus { return &Bus{} }

func (b *Bus) Publish(ctx context.Context, evt eventbus.Envelope) error {
	if evt.ID == "" {
		evt.ID = ids.New("evt")
	}
	b.mu.RLock()
	subs := append([]eventbus.Subscription(nil), b.subs...)
	b.mu.RUnlock()

	for _, sub := range subs {
		if !matches(sub.Types, evt.Type) {
			continue
		}
		// Scaffold: sync dispatch. Production bus should be async + retry/DLQ.
		if err := sub.Handler(ctx, evt); err != nil {
			return err
		}
	}
	return nil
}

func (b *Bus) Subscribe(sub eventbus.Subscription) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs = append(b.subs, sub)
	return nil
}

func (b *Bus) Close(context.Context) error { return nil }

func matches(types []eventbus.Type, t eventbus.Type) bool {
	if len(types) == 0 {
		return true
	}
	for _, x := range types {
		if x == t {
			return true
		}
	}
	return false
}
