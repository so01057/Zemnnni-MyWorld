package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oklog/ulid/v2"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/inbox"
	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/live"
)

/* Made-up users of the steps in this file. */
const (
	userGone   = "it-user-gone"
	userResume = "it-user-resume"
	userNear   = "it-user-near"
)

/* testChangerLeaves reads and deletes, and leaves while the database still works on it. An open window gets the new counts. */
func testChangerLeaves(t *testing.T, ctx context.Context, pool *pgxpool.Pool, base string) {
	t.Helper()
	made := seed(t, ctx, pool, userGone, "plan", "it.made", 3, time.Now().UTC().Add(-time.Hour))
	window := openStream(t, base, userGone, "")
	defer window.close()
	if e := window.next(t); e.name != inbox.KindUnread || unreadOf(t, e) != 3 {
		t.Fatalf("event = %+v, want unread 3", e)
	}
	for _, c := range []struct {
		method, path, body string
		left               int64
	}{
		{http.MethodPost, "/rooms/plan/read", `{"upTo":"` + made[0] + `"}`, 2},
		{http.MethodDelete, "/notifications/" + made[1], "", 1},
	} {
		blocked, unlock := locked(t, ctx, pool)
		callCtx, leave := context.WithCancel(ctx)
		req, err := http.NewRequestWithContext(callCtx, c.method, base+BasePath+c.path, strings.NewReader(c.body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set(authheader.HeaderUserID, userGone)
		req.Header.Set(authheader.HeaderUserRole, authheader.RoleUser)
		done := make(chan error, 1)
		go func() {
			res, err := http.DefaultClient.Do(req)
			if err == nil {
				_ = res.Body.Close()
			}
			done <- err
		}()
		waitFor(t, "the change to wait", blocked)
		leave()
		if err := <-done; err == nil {
			t.Fatalf("%s was answered before its caller left", c.method)
		}
		/* The server needs a moment to notice. */
		time.Sleep(200 * time.Millisecond)
		unlock()
		if e := window.next(t); e.name != inbox.KindUnread || unreadOf(t, e) != c.left {
			t.Fatalf("after %s = %+v, want unread %d", c.method, e, c.left)
		}
	}
}

/*
testReplay is what a reconnect gets: one received before the last one but stored after it, ones
received shortly before the last one, and no more than the limit.
*/
func testReplay(t *testing.T, ctx context.Context, pool *pgxpool.Pool, base string) {
	t.Helper()
	pc := pool.Config()
	pc.MaxConns = 1
	own, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	defer own.Close()
	/* The first one waits for the only connection of its pool, so the second is stored before it. */
	taken, err := own.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := inbox.NewService(inbox.NewRepository(own), nil, 1000).Save(ctx,
			event(userResume, "plan", "먼저 받은 알림", "plan:first", time.Now().UTC()))
		done <- err
	}()
	time.Sleep(200 * time.Millisecond)
	_, saveErr := inbox.NewService(inbox.NewRepository(pool), nil, 1000).Save(ctx,
		event(userResume, "plan", "나중에 받은 알림", "plan:second", time.Now().UTC()))
	var second string
	/* No row unless the second one is there alone. */
	scanErr := pool.QueryRow(ctx, `SELECT max(id) FROM nt_notification WHERE user_id = $1 HAVING count(*) = 1`, userResume).Scan(&second)
	taken.Release()
	if err := errors.Join(saveErr, scanErr, <-done); err != nil {
		t.Fatal(err)
	}
	/* A window that got the second one and was cut off before the first. */
	window := openStream(t, base, userResume, second)
	got := window.replay(t)
	window.close()
	if len(got) != 1 || got[0].name != inbox.KindNotification || !strings.Contains(got[0].data, "먼저 받은 알림") {
		t.Fatalf("replayed = %+v", got)
	}

	/* Around the last one: exactly ten seconds before it comes again, a microsecond more does not. */
	repo := inbox.NewRepository(pool)
	last := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	put := func(at time.Time) string {
		t.Helper()
		id := ulid.MustNew(ulid.Timestamp(at), ulid.DefaultEntropy()).String()
		if stored, err := repo.Insert(ctx, ctx, id, event(userNear, "plan", "지어낸 제목", "near:"+id, at), at); err != nil || !stored {
			t.Fatalf("insert = %v, %v", stored, err)
		}
		return id
	}
	put(last.Add(-10*time.Second - time.Microsecond))
	want := []string{put(last.Add(-10 * time.Second))}
	lastID := put(last)
	resume := func() (names, ids []string) {
		t.Helper()
		w := openStream(t, base, userNear, lastID)
		defer w.close()
		for _, e := range w.replay(t) {
			names, ids = append(names, e.name), append(ids, e.id)
		}
		return names, ids
	}
	if _, ids := resume(); !slices.Equal(ids, want) {
		t.Fatalf("replayed = %v, want %v", ids, want)
	}
	/* The ones from before the last one count toward the limit too. */
	for len(want) < inbox.ReplayLimit {
		want = append(want, put(last.Add(time.Duration(len(want))*time.Second)))
	}
	if _, ids := resume(); !slices.Equal(ids, want) {
		t.Fatalf("at the limit %d were replayed, want %d", len(ids), len(want))
	}
	put(last.Add(time.Hour))
	if names, _ := resume(); !slices.Equal(names, []string{live.EventReset}) {
		t.Fatalf("past the limit = %d events, want one reset", len(names))
	}
}
