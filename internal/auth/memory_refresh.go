package auth

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/ids"
)

// MemoryRefreshStore is an in-memory RefreshStore for unit tests.
type MemoryRefreshStore struct {
	mu   sync.Mutex
	byHash map[string]RefreshRecord
	rawByID map[string]string
}

func NewMemoryRefreshStore() *MemoryRefreshStore {
	return &MemoryRefreshStore{
		byHash:  make(map[string]RefreshRecord),
		rawByID: make(map[string]string),
	}
}

func (m *MemoryRefreshStore) Create(ctx context.Context, tenantID, subjectType, subjectID string, ttl time.Duration, meta map[string]any) (string, RefreshRecord, error) {
	_ = ctx
	raw, err := NewRawToken()
	if err != nil {
		return "", RefreshRecord{}, apperr.Internal("refresh token generate", err)
	}
	if ttl <= 0 {
		ttl = DefaultRefreshTTL
	}
	id := ids.New("arf")
	expires := time.Now().UTC().Add(ttl)
	rec := RefreshRecord{
		ID: id, TenantID: tenantID, SubjectType: subjectType, SubjectID: subjectID,
		ExpiresAt: expires, Meta: meta,
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byHash[HashToken(raw)] = rec
	m.rawByID[id] = raw
	return raw, rec, nil
}

func (m *MemoryRefreshStore) Consume(ctx context.Context, rawToken string) (RefreshRecord, error) {
	_ = ctx
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return RefreshRecord{}, apperr.Validation("refreshToken is required", apperr.FieldIssue{Field: "refreshToken", Issue: "required"})
	}
	hash := HashToken(rawToken)
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.byHash[hash]
	if !ok || rec.RevokedAt != nil {
		return RefreshRecord{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	if time.Now().UTC().After(rec.ExpiresAt) {
		return RefreshRecord{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	now := time.Now().UTC()
	rec.RevokedAt = &now
	m.byHash[hash] = rec
	delete(m.rawByID, rec.ID)
	return rec, nil
}

func (m *MemoryRefreshStore) RevokeAllForSubject(ctx context.Context, subjectType, subjectID string) error {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	for hash, rec := range m.byHash {
		if rec.SubjectType == subjectType && rec.SubjectID == subjectID && rec.RevokedAt == nil {
			rec.RevokedAt = &now
			m.byHash[hash] = rec
			delete(m.rawByID, rec.ID)
		}
	}
	return nil
}
