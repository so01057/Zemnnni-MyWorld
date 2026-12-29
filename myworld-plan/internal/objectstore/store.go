// Package objectstore stores files under keys in S3-compatible object storage (MinIO in production)
// or, when no endpoint is set, a folder on local disk so the local stack and tests need no
// MinIO. Keys use "/" between parts, the same on both.
package objectstore

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

// ErrNotFound is returned by Get for a key that holds nothing.
var ErrNotFound = errors.New("objectstore: not found")

// Store is what the services need from storage.
type Store interface {
	Put(ctx context.Context, key, contentType string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
	// DeletePrefix removes every key that starts with prefix.
	DeletePrefix(ctx context.Context, prefix string) error
	// List returns, in order, at most limit keys that start with prefix and come after the key
	// after ("" for the first ones). The prefix must be a folder: not empty, ending in "/".
	List(ctx context.Context, prefix, after string, limit int) ([]string, error)
}

// New picks S3 when cfg.StorageEndpoint is set, the local folder otherwise.
func New(cfg platform.Config) Store {
	if cfg.StorageEndpoint != "" {
		slog.Info("[objectstore] S3 호환 스토리지 사용", "endpoint", cfg.StorageEndpoint, "bucket", cfg.StorageBucket)
		return NewS3(cfg.StorageEndpoint, cfg.StorageRegion, cfg.StorageBucket, cfg.StorageAccessKey, cfg.StorageSecretKey)
	}
	dir := cfg.StorageLocalDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "myworld-plan-storage")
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

/* validFolder: a prefix List may read, so no call goes through everything that is stored. */
func validFolder(prefix string) bool { return strings.HasSuffix(prefix, "/") && validKey(prefix) }

var errBadKey = errors.New("objectstore: invalid key")
