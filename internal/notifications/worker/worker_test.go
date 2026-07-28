package worker_test

import (
	"testing"

	"github.com/ostoul/ostoul-api/internal/eventbus"
	notifyworker "github.com/ostoul/ostoul-api/internal/notifications/worker"
)

func TestConsumerName(t *testing.T) {
	if notifyworker.ConsumerNotifications != "notifications" {
		t.Fatalf("unexpected consumer name %q", notifyworker.ConsumerNotifications)
	}
	_ = eventbus.TypeOverspeed
	_ = eventbus.TypeAlertCreated
}
