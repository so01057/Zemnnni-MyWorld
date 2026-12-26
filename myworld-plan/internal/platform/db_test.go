package platform

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRetryDeadlockRunsOnceMoreAtMost(t *testing.T) {
	deadlock := fmt.Errorf("delete: %w", &pgconn.PgError{Code: deadlockDetected})
	other := &pgconn.PgError{Code: "23503"}
	for name, c := range map[string]struct {
		results []error
		runs    int
		want    error
	}{
		"success":           {[]error{nil}, 1, nil},
		"deadlock, then ok": {[]error{deadlock, nil}, 2, nil},
		"deadlock twice":    {[]error{deadlock, deadlock}, 2, deadlock},
		"another error":     {[]error{other}, 1, other},
	} {
		runs := 0
		err := retryDeadlock(context.Background(), func() error {
			runs++
			return c.results[runs-1]
		})
		if runs != c.runs || !errors.Is(err, c.want) {
			t.Errorf("%s: %d runs, %v", name, runs, err)
		}
	}
}
