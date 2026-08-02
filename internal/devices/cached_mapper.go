package devices

import (
	"context"
	"time"

	"github.com/ostoul/ostoul-api/internal/platform/ttlcache"
)

// CachedMapper wraps Mapper with an in-process TTL cache for OstoulID / TraccarID.
type CachedMapper struct {
	Inner      Mapper
	ByTraccar  *ttlcache.Cache[Mapping]
	ByOstoul   *ttlcache.Cache[Mapping]
	TTL        time.Duration
}

// NewCachedMapper returns a caching mapper. ttl defaults to 5m when <= 0.
func NewCachedMapper(inner Mapper, ttl time.Duration) *CachedMapper {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &CachedMapper{
		Inner:     inner,
		ByTraccar: ttlcache.New[Mapping](ttl),
		ByOstoul:  ttlcache.New[Mapping](ttl),
		TTL:       ttl,
	}
}

func (m *CachedMapper) OstoulID(ctx context.Context, traccarDeviceID string) (Mapping, error) {
	if m == nil || m.Inner == nil {
		return Mapping{}, context.Canceled
	}
	if v, ok := m.ByTraccar.Get(traccarDeviceID); ok {
		return v, nil
	}
	v, err := m.Inner.OstoulID(ctx, traccarDeviceID)
	if err != nil {
		return Mapping{}, err
	}
	m.ByTraccar.Set(traccarDeviceID, v)
	if v.OstoulDeviceID != "" {
		m.ByOstoul.Set(v.OstoulDeviceID, v)
	}
	return v, nil
}

func (m *CachedMapper) TraccarID(ctx context.Context, ostoulDeviceID string) (Mapping, error) {
	if m == nil || m.Inner == nil {
		return Mapping{}, context.Canceled
	}
	if v, ok := m.ByOstoul.Get(ostoulDeviceID); ok {
		return v, nil
	}
	v, err := m.Inner.TraccarID(ctx, ostoulDeviceID)
	if err != nil {
		return Mapping{}, err
	}
	m.ByOstoul.Set(ostoulDeviceID, v)
	if v.TraccarDeviceID != "" {
		m.ByTraccar.Set(v.TraccarDeviceID, v)
	}
	return v, nil
}

func (m *CachedMapper) Upsert(ctx context.Context, mapping Mapping) error {
	if m == nil || m.Inner == nil {
		return context.Canceled
	}
	if err := m.Inner.Upsert(ctx, mapping); err != nil {
		return err
	}
	if mapping.TraccarDeviceID != "" {
		m.ByTraccar.Delete(mapping.TraccarDeviceID)
	}
	if mapping.OstoulDeviceID != "" {
		m.ByOstoul.Delete(mapping.OstoulDeviceID)
	}
	return nil
}
