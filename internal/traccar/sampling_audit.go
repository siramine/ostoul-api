package traccar

import (
	"context"
	"hash/fnv"
	"sync/atomic"
)

// SamplingAuditor wraps AuditStore and records only a fraction of successful audits.
// Error / bad_json statuses are always recorded.
type SamplingAuditor struct {
	Inner AuditStore
	// Rate is 0..1 (e.g. 0.01 = 1%). <=0 disables accepted/ignored audits; >=1 keeps all.
	Rate float64
	seq  atomic.Uint64
}

func (a *SamplingAuditor) Save(ctx context.Context, tenantID, status string, body []byte, errMsg string) error {
	if a == nil || a.Inner == nil {
		return nil
	}
	switch status {
	case "error", "bad_json":
		return a.Inner.Save(ctx, tenantID, status, body, errMsg)
	}
	if a.Rate <= 0 {
		return nil
	}
	if a.Rate >= 1 {
		return a.Inner.Save(ctx, tenantID, status, body, errMsg)
	}
	n := a.seq.Add(1)
	// Deterministic-ish sample without locking: keep ~Rate of events.
	h := fnv.New32a()
	_, _ = h.Write([]byte{byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)})
	if float64(h.Sum32()%10_000)/10_000.0 >= a.Rate {
		return nil
	}
	return a.Inner.Save(ctx, tenantID, status, body, errMsg)
}
