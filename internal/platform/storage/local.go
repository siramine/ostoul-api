package storage

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ostoul/ostoul-api/pkg/apperr"
)

// LocalStore writes blobs under Root.
type LocalStore struct {
	Root string
}

func NewLocal(root string) (*LocalStore, error) {
	if root == "" {
		root = "./data/uploads"
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return &LocalStore{Root: abs}, nil
}

func (s *LocalStore) resolve(key string) (string, error) {
	key = strings.TrimPrefix(filepath.ToSlash(key), "/")
	if key == "" || strings.Contains(key, "..") {
		return "", apperr.Validation("invalid storage key")
	}
	full := filepath.Join(s.Root, filepath.FromSlash(key))
	abs, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(abs, s.Root+string(os.PathSeparator)) && abs != s.Root {
		return "", apperr.Validation("invalid storage key")
	}
	return abs, nil
}

func (s *LocalStore) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	path, err := s.resolve(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r)
	return err
}

func (s *LocalStore) Get(_ context.Context, key string) (Object, error) {
	path, err := s.resolve(key)
	if err != nil {
		return Object{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Object{}, apperr.NotFound("file")
		}
		return Object{}, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return Object{}, err
	}
	return Object{Body: f, Size: st.Size(), ContentType: ""}, nil
}

func (s *LocalStore) Delete(_ context.Context, key string) error {
	path, err := s.resolve(key)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *LocalStore) Exists(_ context.Context, key string) (bool, error) {
	path, err := s.resolve(key)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}
