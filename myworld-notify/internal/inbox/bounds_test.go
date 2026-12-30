package inbox

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/live"
)

/* These tests run on synctest's clock: the times are exact, and no test really waits. */

/* silentAnnouncer is a Redis that never answers. */
type silentAnnouncer struct{ told int }

func (a *silentAnnouncer) Publish(ctx context.Context, _ live.Signal) error {
	a.told++
	<-ctx.Done()
	return ctx.Err()
}

func TestAnnouncingIsGivenUpAfterItsOwnLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := captureLogs(t)
		out := &silentAnnouncer{}
		/* The insert takes a while, and none of it counts against the telling. */
		const insert = 5 * time.Second
		s := NewService(&fakeStore{onInsert: func() { time.Sleep(insert) }}, out, testKeep)
		start := time.Now()
		sent, stored, err := s.Send(t.Context(), "u", SendInput{Title: "제목"})
		if err != nil || !stored || !isID(sent.ID) {
			t.Fatalf("send = %+v, %v, %v", sent, stored, err)
		}
		if took := time.Since(start) - insert; took != 2*time.Second || out.told != 1 {
			t.Fatalf("gave up after %s and %d tries, want 2s and one", took, out.told)
		}
		if !strings.Contains(logs.String(), "실시간 연결에 알리지 못함") {
			t.Fatalf("logs = %s", logs)
		}
	})
}

/* hangs returns a step of the store that takes d, or ends with the ctx it was given. */
func hangs(d time.Duration) func(context.Context) error {
	return func(ctx context.Context) error {
		select {
		case <-time.After(d):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func TestASendWhoseCallerLeftEndsSoon(t *testing.T) {
	const leaves = time.Second
	for name, c := range map[string]struct {
		store *fakeStore
		stays bool
		/* When the send ends, counted from its start, and how many signals it sent. */
		ends time.Duration
		told int
		err  error
	}{
		"before the write":           {&fakeStore{connect: hangs(time.Hour)}, false, leaves, 0, context.Canceled},
		"in a write that ends":       {&fakeStore{write: hangs(3 * time.Second)}, false, 3 * time.Second, 1, nil},
		"in a write that hangs":      {&fakeStore{write: hangs(time.Hour)}, false, leaves + 3*time.Second, 0, context.Canceled},
		"in a removal that hangs":    {&fakeStore{write: hangs(3 * time.Second), trimming: hangs(time.Hour)}, false, leaves + 3*time.Second, 1, nil},
		"caller stays, write hangs":  {&fakeStore{write: hangs(time.Hour)}, true, sendStoreTimeout, 0, context.DeadlineExceeded},
		"caller stays, no write yet": {&fakeStore{connect: hangs(time.Hour)}, true, sendStoreTimeout, 0, context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				captureLogs(t)
				ctx, leave := context.WithCancel(t.Context())
				defer leave()
				if !c.stays {
					time.AfterFunc(leaves, leave)
				}
				out := &fakeAnnouncer{}
				start := time.Now()
				_, _, err := NewService(c.store, out, testKeep).Send(ctx, "u", SendInput{Title: "제목"})
				if took := time.Since(start); took != c.ends || !errors.Is(err, c.err) || len(out.signals) != c.told {
					t.Fatalf("ended after %s with %v and %d signals, want %s, %v, %d", took, err, len(out.signals), c.ends, c.err, c.told)
				}
			})
		})
	}
}

func TestOldOnesAreRemovedBeforeTheTelling(t *testing.T) {
	fs := &fakeStore{}
	trimmed := -1
	out := &fakeAnnouncer{onPublish: func() { trimmed = len(fs.trims) }}
	if _, _, err := NewService(fs, out, testKeep).Send(context.Background(), "u", SendInput{Title: "제목"}); err != nil {
		t.Fatal(err)
	}
	if trimmed != 1 {
		t.Fatalf("removals before the telling = %d, want 1", trimmed)
	}
}
