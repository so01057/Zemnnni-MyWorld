// Package objectstore stores files under keys in S3-compatible object storage (MinIO in production)
// or, when no endpoint is set, a folder on local disk so the local stack and tests need no
// MinIO. Keys use "/" between parts, the same on both. It is the same code as myworld-plan's
// objectstore; the bucket is private and every read goes through the service.
package objectstore

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
)

// ErrNotFound is returned by Get for a key that holds nothing.
var ErrNotFound = errors.New("objectstore: not found")

// Store is what the services need from storage.
type Store interface {
	Put(ctx context.Context, key, contentType string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	// Open streams the bytes of key without holding them in memory, with their size (-1 when the
	// store does not say). The caller closes the reader.
	Open(ctx context.Context, key string) (io.ReadCloser, int64, error)
	Delete(ctx context.Context, key string) error
	// DeletePrefix removes every key that starts with prefix.
	DeletePrefix(ctx context.Context, prefix string) error
}

// New picks S3 when cfg.Endpoint is set, the local folder otherwise.
func New(cfg platform.StorageConfig) Store {
	if cfg.Endpoint != "" {
		slog.Info("[objectstore] S3 호환 스토리지 사용", "endpoint", cfg.Endpoint, "bucket", cfg.Bucket)
		return NewS3(cfg.Endpoint, cfg.Region, cfg.Bucket, cfg.AccessKey, cfg.SecretKey)
	}
	dir := cfg.LocalDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "myworld-yuunnmy-storage")
	}
	slog.Info("[objectstore] STORAGE_ENDPOINT 가 없어 로컬 디스크 사용", "dir", dir)
	return NewLocal(dir)
}

/* A key never climbs out of its root: no empty, "." or ".." parts and no backslashes. */
func validKey(key string) bool {
	if key == "" || strings.Contains(key, "\\") {
		return false
	}
	for _, p := range strings.Split(strings.TrimSuffix(key, "/"), "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}

var errBadKey = errors.New("objectstore: invalid key")
