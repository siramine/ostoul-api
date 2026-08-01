package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"testing"

	"github.com/ostoul/ostoul-api/internal/gdpr"
	gdprpg "github.com/ostoul/ostoul-api/internal/gdpr/postgres"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
)

type memStore struct {
	objects map[string][]byte
}

func (m *memStore) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	if m.objects == nil {
		m.objects = map[string][]byte{}
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	m.objects[key] = b
	return nil
}
func (m *memStore) Get(_ context.Context, key string) (storage.Object, error) {
	b, ok := m.objects[key]
	if !ok {
		return storage.Object{}, io.EOF
	}
	return storage.Object{Body: io.NopCloser(bytes.NewReader(b)), Size: int64(len(b)), ContentType: "application/json"}, nil
}
func (m *memStore) Delete(_ context.Context, key string) error {
	delete(m.objects, key)
	return nil
}
func (m *memStore) Exists(_ context.Context, key string) (bool, error) {
	_, ok := m.objects[key]
	return ok, nil
}

func TestSplitSubjectViaExportUnknown(t *testing.T) {
	// Processor without pool still builds unknown-subject export when Storage set.
	// Use nil Pool only for unknown kind path which doesn't query.
	p := &gdprpg.Processor{Storage: &memStore{}}
	res, err := p.Process(context.Background(), gdpr.Request{
		ID: "gdpr_1", TenantID: "org_demo", Type: "export", Subject: "unknown-ref",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.ArtifactKey == "" {
		t.Fatal("expected artifact key")
	}
	raw := p.Storage.(*memStore).objects[res.ArtifactKey]
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["subject"] != "unknown-ref" {
		t.Fatalf("payload=%v", payload)
	}
}
