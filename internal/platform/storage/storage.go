package storage

import (
	"context"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/ostoul/ostoul-api/pkg/ids"
)

// Object is a retrieved blob.
type Object struct {
	Body        io.ReadCloser
	ContentType string
	Size        int64
}

// Store persists opaque blobs keyed by string.
type Store interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (Object, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
}

var unsafeName = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// SafeFilename strips path separators and unsafe characters.
func SafeFilename(name string) string {
	base := path.Base(strings.ReplaceAll(name, "\\", "/"))
	base = unsafeName.ReplaceAllString(base, "_")
	base = strings.Trim(base, "._")
	if base == "" {
		base = "file"
	}
	if len(base) > 120 {
		base = base[:120]
	}
	return base
}

// ObjectKey builds a tenant-scoped storage key.
func ObjectKey(tenantID, entityType, entityID, kind, filename string) string {
	return strings.Join([]string{
		tenantID,
		entityType,
		entityID,
		kind,
		ids.New("") + "-" + SafeFilename(filename),
	}, "/")
}
