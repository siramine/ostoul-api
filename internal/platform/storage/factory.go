package storage

import "fmt"

// Config selects S3 when Bucket is set, otherwise local disk.
type Config struct {
	S3              S3Config
	LocalDir        string
	MaxImageBytes   int64
	MaxDocumentBytes int64
}

// NewFromConfig returns an S3 store when bucket+region are set, else local.
func NewFromConfig(cfg Config) (Store, string, error) {
	if cfg.S3.Bucket != "" && cfg.S3.Region != "" {
		s, err := NewS3(cfg.S3)
		if err != nil {
			return nil, "", fmt.Errorf("s3 storage: %w", err)
		}
		return s, "s3", nil
	}
	s, err := NewLocal(cfg.LocalDir)
	if err != nil {
		return nil, "", fmt.Errorf("local storage: %w", err)
	}
	return s, "local", nil
}
