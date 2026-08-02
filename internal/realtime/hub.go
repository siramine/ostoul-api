// Package realtime fans out Postgres LISTEN/NOTIFY wakes to SSE/WS subscribers (ADR-0012).
package realtime

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	ChannelPosition = "ostoul_position"
	ChannelAlert    = "ostoul_alert"

	KindPosition = "position"
	KindAlert    = "alert"

	defaultCoalesce = 150 * time.Millisecond
)

// Signal is a wake for one tenant entity (vehicle or alert).
type Signal struct {
	Kind     string
	TenantID string
	EntityID string
}

// Hub broadcasts LISTEN notifications to in-process subscribers.
type Hub struct {
	mu   sync.RWMutex
	subs map[string]map[chan Signal]struct{} // tenantID → set of chans
	Log  *slog.Logger

	// CoalesceWindow batches position wakes per tenant (0 = default 150ms; <0 disables).
	CoalesceWindow time.Duration

	pendingMu sync.Mutex
	pending   map[string]map[string]Signal // tenant → entityID → signal
	flushing  map[string]bool
}

// NewHub creates an empty fan-out hub with position wake coalescing enabled.
func NewHub() *Hub {
	return &Hub{
		subs:    make(map[string]map[chan Signal]struct{}),
		pending: make(map[string]map[string]Signal),
		flushing: make(map[string]bool),
	}
}

// Subscribe receives Signals for tenantID. Call the returned cancel to unsubscribe.
// Buffer absorbs bursts; slow consumers may drop (reconcile poll recovers).
func (h *Hub) Subscribe(tenantID string) (<-chan Signal, func()) {
	ch := make(chan Signal, 256)
	h.mu.Lock()
	if h.subs[tenantID] == nil {
		h.subs[tenantID] = make(map[chan Signal]struct{})
	}
	h.subs[tenantID][ch] = struct{}{}
	h.mu.Unlock()
	cancel := func() {
		h.mu.Lock()
		if set, ok := h.subs[tenantID]; ok {
			delete(set, ch)
			if len(set) == 0 {
				delete(h.subs, tenantID)
			}
		}
		h.mu.Unlock()
		close(ch)
	}
	return ch, cancel
}

// Publish delivers a signal to all subscribers of the tenant (tests / in-process).
// Position signals are coalesced per tenant to cut SSE DB reads under high ingest.
func (h *Hub) Publish(sig Signal) {
	if sig.TenantID == "" || sig.Kind == "" {
		return
	}
	if sig.Kind == KindPosition && h.coalesceEnabled() {
		h.enqueueCoalesced(sig)
		return
	}
	h.deliver(sig)
}

func (h *Hub) coalesceEnabled() bool {
	w := h.CoalesceWindow
	if w < 0 {
		return false
	}
	if w == 0 {
		w = defaultCoalesce
	}
	return w > 0
}

func (h *Hub) coalesceWindow() time.Duration {
	w := h.CoalesceWindow
	if w == 0 {
		return defaultCoalesce
	}
	return w
}

func (h *Hub) enqueueCoalesced(sig Signal) {
	h.pendingMu.Lock()
	if h.pending[sig.TenantID] == nil {
		h.pending[sig.TenantID] = make(map[string]Signal)
	}
	h.pending[sig.TenantID][sig.EntityID] = sig
	start := !h.flushing[sig.TenantID]
	if start {
		h.flushing[sig.TenantID] = true
	}
	h.pendingMu.Unlock()
	if start {
		tenant := sig.TenantID
		go func() {
			time.Sleep(h.coalesceWindow())
			h.flushTenant(tenant)
		}()
	}
}

func (h *Hub) flushTenant(tenantID string) {
	h.pendingMu.Lock()
	batch := h.pending[tenantID]
	delete(h.pending, tenantID)
	delete(h.flushing, tenantID)
	h.pendingMu.Unlock()
	for _, sig := range batch {
		h.deliver(sig)
	}
}

func (h *Hub) deliver(sig Signal) {
	h.mu.RLock()
	set := h.subs[sig.TenantID]
	targets := make([]chan Signal, 0, len(set))
	for ch := range set {
		targets = append(targets, ch)
	}
	h.mu.RUnlock()
	for _, ch := range targets {
		select {
		case ch <- sig:
		default:
			// Drop if buffer full; slow client will reconcile on next poll.
		}
	}
}

// ParsePayload splits "tenant_id|entity_id" notify payloads.
func ParsePayload(payload string) (tenantID, entityID string, ok bool) {
	tenantID, entityID, found := strings.Cut(strings.TrimSpace(payload), "|")
	if !found || tenantID == "" || entityID == "" {
		return "", "", false
	}
	return tenantID, entityID, true
}

// RunListen holds a dedicated connection, LISTENs on position/alert channels, and Publishes.
// Reconnects with backoff until ctx is cancelled.
func (h *Hub) RunListen(ctx context.Context, pool *pgxpool.Pool) {
	if pool == nil {
		return
	}
	log := h.Log
	if log == nil {
		log = slog.Default()
	}
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := h.listenOnce(ctx, pool, log)
		if ctx.Err() != nil {
			return
		}
		log.Warn("realtime listen disconnected", "err", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func (h *Hub) listenOnce(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "LISTEN "+ChannelPosition); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, "LISTEN "+ChannelAlert); err != nil {
		return err
	}
	log.Info("realtime listen ready", "channels", []string{ChannelPosition, ChannelAlert})

	for {
		n, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		tenantID, entityID, ok := ParsePayload(n.Payload)
		if !ok {
			continue
		}
		kind := ""
		switch n.Channel {
		case ChannelPosition:
			kind = KindPosition
		case ChannelAlert:
			kind = KindAlert
		default:
			continue
		}
		h.Publish(Signal{Kind: kind, TenantID: tenantID, EntityID: entityID})
	}
}

// NotifyTest is a helper for unit tests that do not need Postgres triggers.
func NotifyTest(ctx context.Context, conn *pgx.Conn, channel, payload string) error {
	_, err := conn.Exec(ctx, "SELECT pg_notify($1, $2)", channel, payload)
	return err
}
