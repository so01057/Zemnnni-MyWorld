package inbox

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

/*
A read, a delete and a withdrawal whose caller left are told about whenever the database may have
done them, and only after that.
*/
func TestAChangeIsToldWhenTheCallerLeaves(t *testing.T) {
	const leaves = time.Second
	broken := errors.New("database down")
	id := newID(time.Now(), time.Now())
	for name, do := range map[string]func(context.Context, *Service) error{
		"read":       func(ctx context.Context, s *Service) error { return second(s.Read(ctx, "u", "plan", id)) },
		"delete":     func(ctx context.Context, s *Service) error { return s.Delete(ctx, "u", id) },
		"withdrawal": func(ctx context.Context, s *Service) error { return s.RemoveUser(ctx, "u") },
	} {
		for when, c := range map[string]struct {
			change func(context.Context) error
			stays  bool
			ends   time.Duration
			told   int
			err    error
		}{
			"in a write that ends":  {hangs(3 * time.Second), false, 3 * time.Second, 1, nil},
			"in a write that hangs": {hangs(time.Hour), false, leaves + 3*time.Second, 1, context.Canceled},
			"stays, write fails":    {func(context.Context) error { return broken }, true, 0, 0, broken},
		} {
			t.Run(name+" "+when, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					captureLogs(t)
					ctx, leave := context.WithCancel(t.Context())
					defer leave()
					if !c.stays {
						time.AfterFunc(leaves, leave)
					}
					start := time.Now()
					var told time.Duration
					out := &fakeAnnouncer{onPublish: func() { told = time.Since(start) }}
					err := do(ctx, NewService(&fakeStore{deleted: true, changing: c.change}, out, testKeep))
					if took := time.Since(start); !errors.Is(err, c.err) || len(out.signals) != c.told || took != c.ends {
						t.Fatalf("ended after %s with %v and %d signals, want %s, %v, %d", took, err, len(out.signals), c.ends, c.err, c.told)
					}
					if c.told > 0 && told != c.ends {
						t.Fatalf("told after %s, want %s", told, c.ends)
					}
				})
			})
		}
	}
}
