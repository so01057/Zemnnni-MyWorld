package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

// TestIntegrationLeavingCalendars takes members out of calendars while those are deleted or change
// hands: by leaving, by the owner removing them and by the withdrawal cleanup. Every
// calendar left has one owner who is a member, and no row outlives its calendar.
func TestIntegrationLeavingCalendars(t *testing.T) {
	ctx := context.Background()
	pool := roomyDatabase(t, ctx, "myworld_plan_it_leaving")
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	services := Build(pool, platform.Config{StorageLocalDir: t.TempDir()})
	srv := httptest.NewServer(Router(services, guard))
	defer srv.Close()

	const (
		calendars = "/api/v1/plan/calendars"
		events    = "/api/v1/plan/events"
	)
	made := 0
	/* people are new users of the service. */
	people := func(c client, n int) []authheader.User {
		out := make([]authheader.User, n)
		for i := range out {
			made++
			out[i] = authheader.User{ID: fmt.Sprintf("01itlv%020d", made), Role: authheader.RoleUser}
			c.call(out[i], "POST", "/api/v1/plan/membership/join", nil, 200)
		}
		return out
	}
	/* shared is a calendar of the first user that the others joined in order, with an event, a rule and a comment. */
	shared := func(c client, users ...authheader.User) string {
		cal := data(c.call(users[0], "POST", calendars, map[string]any{"calendarName": "함께"}, 200))
		ids := []string{users[0].ID}
		for _, u := range users[1:] {
			c.call(u, "POST", calendars+"/join", map[string]any{"inviteCode": cal["inviteCode"]}, 200)
			ids = append(ids, u.ID)
		}
		item := map[string]any{"calendarId": cal["id"], "title": "일정", "startDt": "2026-12-14T09:00:00", "endDt": "2026-12-14T10:00:00",
			"recurrenceType": "WEEKLY", "assigneeUserIds": ids}
		ev := data(c.call(users[0], "POST", events, item, 200))["id"].(string)
		c.call(users[0], "POST", events+"/recurrence-rules", item, 200)
		c.call(users[0], "POST", events+"/"+ev+"/comments", map[string]any{"content": "댓글"}, 200)
		return cal["id"].(string)
	}
	member := func(calID string, u authheader.User) request {
		return request{method: "DELETE", path: calendars + "/" + calID + "/members/" + u.ID}
	}
	consistent := func(t *testing.T) {
		t.Helper()
		for what, sql := range map[string]string{
			"calendars without their one owner": `SELECT count(*) FROM pl_calendars c WHERE
				(SELECT string_agg(m.user_id, ',') FROM pl_calendar_members m WHERE m.calendar_id = c.id AND m.member_role = 'OWNER') IS DISTINCT FROM c.owner_id`,
			"members of no calendar":  `SELECT count(*) FROM pl_calendar_members m WHERE NOT EXISTS (SELECT 1 FROM pl_calendars c WHERE c.id = m.calendar_id)`,
			"events of no calendar":   `SELECT count(*) FROM pl_events e WHERE NOT EXISTS (SELECT 1 FROM pl_calendars c WHERE c.id = e.calendar_id)`,
			"rules of no calendar":    `SELECT count(*) FROM pl_recurrence_rules r WHERE NOT EXISTS (SELECT 1 FROM pl_calendars c WHERE c.id = r.calendar_id)`,
			"comments of no event":    `SELECT count(*) FROM pl_event_comments x WHERE NOT EXISTS (SELECT 1 FROM pl_events e WHERE e.id = x.event_id)`,
			"event assignees outside": `SELECT count(*) FROM pl_event_assignees a WHERE NOT EXISTS (SELECT 1 FROM pl_events e JOIN pl_calendar_members m ON m.calendar_id = e.calendar_id WHERE e.id = a.event_id AND m.user_id = a.user_id)`,
			"rule assignees outside":  `SELECT count(*) FROM pl_recurrence_rule_assignees a WHERE NOT EXISTS (SELECT 1 FROM pl_recurrence_rules r JOIN pl_calendar_members m ON m.calendar_id = r.calendar_id WHERE r.id = a.rule_id AND m.user_id = a.user_id)`,
		} {
			if n, err := platform.Count(ctx, pool, sql); err != nil || n != 0 {
				t.Errorf("%s: %d, %v", what, n, err)
			}
		}
	}
	members := func(t *testing.T, calID string) []string {
		t.Helper()
		out, err := platform.Strings(pool.Query(ctx, `SELECT user_id || ' ' || member_role FROM pl_calendar_members WHERE calendar_id = $1 ORDER BY create_dt, id`, calID))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	together := func(delay time.Duration, first func(), others ...func()) {
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Go(func() { <-start; time.Sleep(delay); first() })
		for _, f := range others {
			wg.Go(func() { <-start; f() })
		}
		close(start)
		wg.Wait()
	}
	withdraw := func(t *testing.T, u authheader.User) func() {
		return func() {
			if err := services.Cleanup.RemoveUser(ctx, u.ID); err != nil {
				t.Errorf("withdrawal cleanup: %v", err)
			}
		}
	}
	/* waiting runs change in a transaction that holds the calendar while q waits for it, and returns q's answer. */
	waiting := func(t *testing.T, calID string, u authheader.User, q request, change string, args ...any) int {
		t.Helper()
		status := make(chan int, 1)
		if err := platform.InTx(ctx, pool, func(tx platform.DB) error {
			if _, err := tx.Exec(ctx, `SELECT id FROM pl_calendars WHERE id = $1 FOR UPDATE`, calID); err != nil {
				return err
			}
			go func() { status <- client{t: t, url: srv.URL}.send(u, q) }()
			waitFor(t, func() bool {
				n, _ := platform.Count(ctx, pool, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`)
				return n == 1
			}, "the request waits for the calendar")
			_, err := tx.Exec(ctx, change, args...)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return <-status
	}

	t.Run("answers", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		p := people(c, 5)
		owner, one, two, outsider, stranger := p[0], p[1], p[2], p[3], p[4]
		calID := shared(c, owner, one, two)
		path := func(cal string, u authheader.User) string { return member(cal, u).path }
		check := func() {
			t.Helper()
			c.code(outsider, "DELETE", path(calID, one), nil, 403, "PLAN002")
			c.code(outsider, "DELETE", path(calID, stranger), nil, 403, "PLAN002")
			c.code(outsider, "DELETE", path(calID, owner), nil, 403, "PLAN002")
			c.code(outsider, "DELETE", path(calID, outsider), nil, 404, "PLAN006")
			c.code(one, "DELETE", path(calID, stranger), nil, 404, "PLAN006")
			c.code(one, "DELETE", path(calID, two), nil, 403, "PLAN003")
			c.code(one, "DELETE", path(calID, owner), nil, 403, "PLAN003")
			c.code(owner, "DELETE", path(calID, outsider), nil, 404, "PLAN006")
			c.code(owner, "DELETE", path(calID, owner), nil, 400, "PLAN007")
			c.code(outsider, "DELETE", path(platform.NewID(), one), nil, 404, "PLAN001")
		}
		check()
		/* Refused requests do not wait for the calendar. */
		if err := platform.InTx(ctx, pool, func(tx platform.DB) error {
			_, err := tx.Exec(ctx, `SELECT id FROM pl_calendars WHERE id = $1 FOR UPDATE`, calID)
			check()
			return err
		}); err != nil {
			t.Fatal(err)
		}
		c.call(one, "DELETE", path(calID, one), nil, 200)
		c.call(owner, "DELETE", path(calID, two), nil, 200)
		if got := members(t, calID); !slices.Equal(got, []string{owner.ID + " OWNER"}) {
			t.Errorf("members %v", got)
		}
		consistent(t)
	})

	t.Run("the calendar changed while waiting", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		p := people(c, 2)
		owner, one := p[0], p[1]
		for _, u := range []authheader.User{one, owner} {
			calID := shared(c, owner, one)
			if got := c.behindPurge(ctx, pool, calID, u, member(calID, one)); got != 404 {
				t.Errorf("after the calendar went = %d, want 404", got)
			}
			calID = shared(c, owner, one)
			if got := waiting(t, calID, u, member(calID, one), `WITH a AS (DELETE FROM pl_event_assignees WHERE user_id = $2),
				b AS (DELETE FROM pl_recurrence_rule_assignees WHERE user_id = $2)
				DELETE FROM pl_calendar_members WHERE calendar_id = $1 AND user_id = $2`, calID, one.ID); got != 404 {
				t.Errorf("after the member went = %d, want 404", got)
			}
		}
		calID := shared(c, owner, one)
		if got := waiting(t, calID, one, member(calID, one), `WITH c AS (UPDATE pl_calendars SET owner_id = $2 WHERE id = $1)
			UPDATE pl_calendar_members SET member_role = CASE user_id WHEN $2 THEN 'OWNER' ELSE 'MEMBER' END WHERE calendar_id = $1`, calID, one.ID); got != 400 {
			t.Errorf("after becoming the owner = %d, want 400", got)
		}
		consistent(t)
	})

	const rounds = 25
	delay := func(round int) time.Duration { return time.Duration(round%5) * time.Millisecond }

	for _, tc := range []struct {
		name  string
		as    int
		times int
	}{{"delete and leave", 1, 1}, {"delete and remove", 0, 1}, {"delete, leave and remove", 1, 2}} {
		t.Run(tc.name, func(t *testing.T) {
			c := client{t: t, url: srv.URL}
			p := people(c, 3)
			for round := range rounds {
				calID := shared(c, p...)
				var deleted int
				statuses := make([]int, 2*tc.times)
				others := []func(){}
				for i := range statuses {
					target := p[1+i%2]
					by := target
					if tc.as == 0 || i >= 2 {
						by = p[0]
					}
					others = append(others, func() { statuses[i] = c.send(by, member(calID, target)) })
				}
				together(delay(round), func() { deleted = c.send(p[0], request{method: "DELETE", path: calendars + "/" + calID}) }, others...)
				if deleted != 200 {
					t.Errorf("round %d: delete = %d", round, deleted)
				}
				for _, s := range statuses {
					if s != 200 && s != 403 && s != 404 {
						t.Errorf("round %d: member = %d", round, s)
					}
				}
				if got := members(t, calID); len(got) != 0 {
					t.Errorf("round %d: members %v", round, got)
				}
			}
			consistent(t)
		})
	}

	t.Run("owner withdraws, next owner leaves", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		for round := range rounds {
			p := people(c, 2+round%2)
			calID := shared(c, p...)
			var left int
			together(delay(round), withdraw(t, p[0]), func() { left = c.send(p[1], member(calID, p[1])) })
			if left != 200 && left != 400 && left != 404 {
				t.Errorf("round %d: leave = %d", round, left)
			}
			/* Whoever is first in line after both owns the calendar; with nobody left it is gone. */
			want := []string{}
			for i, u := range p[1:] {
				if i > 0 || left != 200 {
					role := " MEMBER"
					if len(want) == 0 {
						role = " OWNER"
					}
					want = append(want, u.ID+role)
				}
			}
			if got := members(t, calID); !slices.Equal(got, want) {
				t.Errorf("round %d: leave = %d, members %v, want %v", round, left, got, want)
			}
		}
		consistent(t)
	})

	t.Run("two withdraw", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		for round := range rounds {
			p := people(c, 3)
			one, two, stays := p[0], p[1], p[2]
			gone := []string{shared(c, one, two), shared(c, two, one), shared(c, one, two)}
			kept := []string{shared(c, one, two, stays), shared(c, two, one, stays), shared(c, stays, two, one)}
			together(delay(round), withdraw(t, one), withdraw(t, two))
			/* Again: nothing more changes. */
			withdraw(t, one)()
			for _, calID := range gone {
				if got := members(t, calID); len(got) != 0 {
					t.Errorf("round %d: members %v of a calendar nobody is left in", round, got)
				}
			}
			for _, calID := range kept {
				if got := members(t, calID); !slices.Equal(got, []string{stays.ID + " OWNER"}) {
					t.Errorf("round %d: members %v", round, got)
				}
			}
		}
		consistent(t)
	})
}
