package app

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/reminder"
)

/* roomyDatabase is freshDatabase with room for a lock holder, several blocked requests and the test's own queries. */
func roomyDatabase(t *testing.T, ctx context.Context, name string) *pgxpool.Pool {
	t.Helper()
	cfg := freshDatabase(t, ctx, adminURL(t), name).Config()
	cfg.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

// TestIntegrationOccurrenceAtOnce edits and comments on one occurrence that has no row yet, all
// at the same time, and deletes a stored occurrence by its virtual id.
func TestIntegrationOccurrenceAtOnce(t *testing.T) {
	ctx := context.Background()
	pool := roomyDatabase(t, ctx, "myworld_plan_it_occurrence")
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Router(Build(pool, platform.Config{StorageLocalDir: t.TempDir()}), guard))
	defer srv.Close()
	c := client{t: t, url: srv.URL}
	owner := authheader.User{ID: "01itocow000000000000000000", Role: authheader.RoleUser}
	member := authheader.User{ID: "01itocmb000000000000000000", Role: authheader.RoleUser}
	for _, u := range []authheader.User{owner, member} {
		c.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
	}
	const events = "/api/v1/plan/events"
	cal := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "동시"}, 200))
	c.call(member, "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": cal["inviteCode"]}, 200)
	newRule := func() string {
		return data(c.call(owner, "POST", events+"/recurrence-rules", map[string]any{"calendarId": cal["id"], "title": "반복",
			"startDt": "2026-12-07T09:00:00", "endDt": "2026-12-07T10:00:00", "recurrenceType": "WEEKLY", "assigneeUserIds": []string{owner.ID}}, 200))["id"].(string)
	}
	strs := func(sql string, args ...any) []string {
		t.Helper()
		out, err := platform.Strings(pool.Query(ctx, sql, args...))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	both := fmt.Sprintf(`{"title":"함께","assigneeUserIds":[%q,%q]}`, owner.ID, member.ID)
	one := fmt.Sprintf(`{"memo":"메모","assigneeUserIds":[%q]}`, member.ID)
	requests := func(id string) []request {
		edit := func(body string) request { return request{"PUT", events + "/" + id, "application/json", body} }
		comment := request{"POST", events + "/" + id + "/comments", "application/json", `{"content":"동시 댓글"}`}
		return []request{edit(both), comment, edit(one), comment, edit(both), comment}
	}
	check := func(t *testing.T, ruleID string, statuses []int) {
		t.Helper()
		for i, status := range statuses {
			if status != 200 {
				t.Errorf("request %d = %d, want 200", i, status)
			}
		}
		rows := strs(`SELECT id FROM pl_events WHERE recurrence_rule_id = $1`, ruleID)
		if len(rows) != 1 {
			t.Fatalf("stored rows %v, want one", rows)
		}
		if got := strs(`SELECT id FROM pl_event_comments WHERE event_id = $1`, rows[0]); len(got) != 3 {
			t.Errorf("comments %d, want 3", len(got))
		}
		got := strs(`SELECT user_id FROM pl_event_assignees WHERE event_id = $1 ORDER BY user_id`, rows[0])
		if !slices.Equal(got, []string{member.ID}) && !slices.Equal(got, []string{member.ID, owner.ID}) {
			t.Errorf("assignees %v, want one of the two sent lists", got)
		}
		/* Each edit changed its own field: neither may write back what it read before the other. */
		if got := strs(`SELECT title || '/' || COALESCE(memo, '') FROM pl_events WHERE id = $1`, rows[0]); got[0] != "함께/메모" {
			t.Errorf("title/memo %q, want both edits", got[0])
		}
	}

	/*
	 * Another transaction holds an uncommitted row for the occurrence and rolls it back, so every
	 * request has found no row before any of them can store one.
	 */
	t.Run("all find no row", func(t *testing.T) {
		ruleID := newRule()
		all := requests(ruleID + "~2026-12-14")
		statuses := make([]int, len(all))
		var wg sync.WaitGroup
		errRollback := errors.New("roll back")
		err := platform.InTx(ctx, pool, func(tx platform.DB) error {
			if _, err := tx.Exec(ctx, `INSERT INTO pl_events (id, calendar_id, title, start_dt, end_dt, all_day_yn, recurrence_rule_id, original_locdate)
				VALUES ($1, $2, '자리', '2026-12-14 09:00', '2026-12-14 10:00', 'N', $3, '2026-12-14')`, platform.NewID(), cal["id"], ruleID); err != nil {
				return err
			}
			for i, q := range all {
				wg.Go(func() { statuses[i] = c.send(owner, q) })
			}
			waitFor(t, func() bool {
				var waiting int
				_ = pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
				return waiting == len(all)
			}, "every request waits to store the occurrence")
			return errRollback
		})
		wg.Wait()
		if !errors.Is(err, errRollback) {
			t.Fatal(err)
		}
		check(t, ruleID, statuses)
	})

	t.Run("all together, many times", func(t *testing.T) {
		for range 15 {
			ruleID := newRule()
			check(t, ruleID, c.overlap(owner, requests(ruleID+"~2026-12-14"), 0))
		}
	})

	t.Run("delete a stored occurrence by its virtual id", func(t *testing.T) {
		ruleID := newRule()
		virtual := events + "/" + ruleID + "~2026-12-14"
		stored := data(c.call(owner, "PUT", virtual, map[string]any{"title": "저장됨"}, 200))["id"].(string)
		c.call(owner, "POST", events+"/"+stored+"/comments", map[string]any{"content": "남으면 안 됨"}, 200)
		c.call(owner, "DELETE", virtual, nil, 200)
		for _, table := range []string{"pl_events WHERE id", "pl_event_assignees WHERE event_id", "pl_event_comments WHERE event_id"} {
			if got := strs(`SELECT id FROM `+table+` = $1`, stored); len(got) != 0 {
				t.Errorf("%s: %d rows left", table, len(got))
			}
		}
		if got := strs(`SELECT id FROM pl_recurrence_exclusions WHERE rule_id = $1`, ruleID); len(got) != 1 {
			t.Errorf("exclusions %d, want 1", len(got))
		}
		for _, x := range list(c.call(owner, "GET", events+"?calendarId="+cal["id"].(string)+"&from=2026-12-14T00:00:00&to=2026-12-14T23:00:00", nil, 200)) {
			if e := x.(map[string]any); e["id"] == stored {
				t.Errorf("the deleted occurrence is still listed: %v", e)
			}
		}
		/* Deleting again, as a screen that has not reloaded would, stays 200. */
		c.call(owner, "DELETE", virtual, nil, 200)
	})
}

// TestIntegrationReminderAtOnce sends the same "tomorrow" reminder from many places at once, as
// two servers running together would.
func TestIntegrationReminderAtOnce(t *testing.T) {
	ctx := context.Background()
	pool := roomyDatabase(t, ctx, "myworld_plan_it_reminder")
	services := Build(pool, platform.Config{})
	pushes := &pushed{}
	services.Notification.SetPusher(pushes)
	store := services.Notification.Reminders()
	day := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

	const rounds, senders = 10, 8
	for round := range rounds {
		note := reminder.Note{UserID: fmt.Sprintf("01itrmnd%018d", round), Title: "내일 일정", Body: "내일 일정: 시험", EventID: platform.NewID()}
		start := make(chan struct{})
		var wg sync.WaitGroup
		for range senders {
			wg.Go(func() {
				<-start
				if err := store.NotifyEvent(ctx, note, note.EventID, day); err != nil {
					t.Error(err)
				}
			})
		}
		close(start)
		wg.Wait()
		waitFor(t, func() bool { return pushes.count(note.UserID) >= 1 }, "pushed after commit")
		for _, table := range []string{"pl_notifications", "pl_event_notification_logs"} {
			rows, _ := pool.Query(ctx, `SELECT id FROM `+table+` WHERE user_id = $1`, note.UserID)
			ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil || len(ids) != 1 {
				t.Errorf("round %d: %s has %d rows, %v", round, table, len(ids), err)
			}
		}
	}
	/* Pushes go out in the background: give a wrong second one time to arrive. */
	time.Sleep(300 * time.Millisecond)
	for round := range rounds {
		if n := pushes.count(fmt.Sprintf("01itrmnd%018d", round)); n != 1 {
			t.Errorf("round %d: %d pushes, want 1", round, n)
		}
	}
}
