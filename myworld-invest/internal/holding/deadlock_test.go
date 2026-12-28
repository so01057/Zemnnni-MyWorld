package holding

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

/* How often a write runs, and what it ends as; two real rows that swap are tested on Postgres (internal/app). */
func TestADeadlockIsTriedOnceMore(t *testing.T) {
	deadlock := fmt.Errorf("made up: %w", &pgconn.PgError{Code: "40P01"})
	other := errors.New("made-up failure")
	for name, c := range map[string]struct {
		ends []error
		runs int
		want error
	}{
		"written at once":           {ends: []error{nil}, runs: 1},
		"written after a deadlock":  {ends: []error{deadlock, nil}, runs: 2},
		"two deadlocks":             {ends: []error{deadlock, deadlock}, runs: 2, want: errDuplicate},
		"taken after a deadlock":    {ends: []error{deadlock, errDuplicate}, runs: 2, want: errDuplicate},
		"failed after a deadlock":   {ends: []error{deadlock, other}, runs: 2, want: other},
		"another failure":           {ends: []error{other}, runs: 1, want: other},
		"a serialization failure":   {ends: []error{&pgconn.PgError{Code: "40001"}}, runs: 1, want: &pgconn.PgError{Code: "40001"}},
		"a taken label and a stock": {ends: []error{errDuplicate}, runs: 1, want: errDuplicate},
	} {
		runs := 0
		got, err := again(func() (int, error) {
			runs++
			return runs, c.ends[runs-1]
		})
		if runs != c.runs || got != runs || fmt.Sprint(err) != fmt.Sprint(c.want) {
			t.Errorf("%s: %d runs gave %d %v, want %d runs and %v", name, runs, got, err, c.runs, c.want)
		}
	}
}
