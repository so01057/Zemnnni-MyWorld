package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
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

/* assigning is a server and what the tests of assignees make with it. */
type assigning struct {
	ctx      context.Context
	pool     *pgxpool.Pool
	services *Services
	url      string
	prefix   string
	made     int
}

func newAssigning(t *testing.T, name, prefix string) *assigning {
	t.Helper()
	ctx := context.Background()
	pool := roomyDatabase(t, ctx, name)
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	services := Build(pool, platform.Config{StorageLocalDir: t.TempDir()})
	srv := httptest.NewServer(Router(services, guard))
	t.Cleanup(srv.Close)
	return &assigning{ctx: ctx, pool: pool, services: services, url: srv.URL, prefix: prefix}
}

func (a *assigning) person(c client) authheader.User {
	a.made++
	u := authheader.User{ID: fmt.Sprintf("%s%020d", a.prefix, a.made), Role: authheader.RoleUser}
	c.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
	return u
}

/* shared is a new calendar of the first user that the others joined. */
func (a *assigning) shared(c client, users ...authheader.User) string {
	cal := data(c.call(users[0], "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "함께"}, 200))
	for _, u := range users[1:] {
		c.call(u, "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": cal["inviteCode"]}, 200)
	}
	return cal["id"].(string)
}

/* item is an event, or a weekly rule, of the calendar. */
func item(calID, title string, assignees ...string) map[string]any {
	return map[string]any{"calendarId": calID, "title": title, "startDt": "2026-12-07T09:00:00", "endDt": "2026-12-07T10:00:00",
		"recurrenceType": "WEEKLY", "assigneeUserIds": append([]string{}, assignees...)}
}

/* insert stores an assignee row as it is, whether or not the user is a member. */
func (a *assigning) insert(t *testing.T, table, key, id, user string) {
	t.Helper()
	if _, err := a.pool.Exec(a.ctx, `INSERT INTO `+table+` (id, `+key+`, user_id, create_dt) VALUES ($1, $2, $3, '2026-12-01')`,
		platform.NewID(), id, user); err != nil {
		t.Fatal(err)
	}
}

/* membersOnly fails when an assignee of the calendar is not a member, or when user is still one. */
func (a *assigning) membersOnly(t *testing.T, calID, user string) {
	t.Helper()
	for _, sql := range []string{
		`SELECT s.user_id FROM pl_event_assignees s JOIN pl_events e ON e.id = s.event_id WHERE e.calendar_id = $1
			AND NOT EXISTS (SELECT 1 FROM pl_calendar_members m WHERE m.calendar_id = $1 AND m.user_id = s.user_id)`,
		`SELECT s.user_id FROM pl_recurrence_rule_assignees s JOIN pl_recurrence_rules r ON r.id = s.rule_id WHERE r.calendar_id = $1
			AND NOT EXISTS (SELECT 1 FROM pl_calendar_members m WHERE m.calendar_id = $1 AND m.user_id = s.user_id)`,
		`SELECT m.user_id FROM pl_calendar_members m WHERE m.calendar_id = $1 AND m.user_id = '` + user + `'`,
	} {
		if got, err := platform.Strings(a.pool.Query(a.ctx, sql, calID)); err != nil || len(got) != 0 {
			t.Errorf("left %v, %v: %s", got, err, sql)
		}
	}
}

// TestIntegrationAssigneesAreMembers assigns a member who is taken out of the calendar, in every way
// to do either: no assignee is left who is not a member.
func TestIntegrationAssigneesAreMembers(t *testing.T) {
	a := newAssigning(t, "myworld_plan_it_assignees", "01itas")
	const events = "/api/v1/plan/events"
	body := func(v map[string]any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	/* Each write assigns user; table is the one it adds a row to or changes after it has read the members. */
	writes := []struct {
		name, table string
		make        func(c client, calID string, owner authheader.User, user string) request
	}{
		{"new event", "pl_events", func(_ client, calID string, _ authheader.User, user string) request {
			return request{"POST", events, "application/json", body(item(calID, "일정", user))}
		}},
		{"new rule", "pl_recurrence_rules", func(_ client, calID string, _ authheader.User, user string) request {
			return request{"POST", events + "/recurrence-rules", "application/json", body(item(calID, "반복", user))}
		}},
		{"edited event", "pl_events", func(c client, calID string, owner authheader.User, user string) request {
			id := data(c.call(owner, "POST", events, item(calID, "일정"), 200))["id"].(string)
			return request{"PUT", events + "/" + id, "application/json", body(map[string]any{"assigneeUserIds": []string{user}})}
		}},
		{"edited occurrence", "pl_events", func(c client, calID string, owner authheader.User, user string) request {
			id := data(c.call(owner, "POST", events+"/recurrence-rules", item(calID, "반복", user), 200))["id"].(string)
			return request{"PUT", events + "/" + id + "~2026-12-14", "application/json", body(map[string]any{"assigneeUserIds": []string{user}})}
		}},
		{"comment on an occurrence", "pl_events", func(c client, calID string, owner authheader.User, user string) request {
			id := data(c.call(owner, "POST", events+"/recurrence-rules", item(calID, "반복", user), 200))["id"].(string)
			return request{"POST", events + "/" + id + "~2026-12-14/comments", "application/json", `{"content":"댓글"}`}
		}},
	}
	/* Each way out returns 200 when the user is out. */
	outs := []struct {
		name string
		run  func(c client, calID string, owner, user authheader.User) int
	}{
		{"leaves", func(c client, calID string, _, user authheader.User) int {
			return c.send(user, request{method: "DELETE", path: "/api/v1/plan/calendars/" + calID + "/members/" + user.ID})
		}},
		{"is removed", func(c client, calID string, owner, user authheader.User) int {
			return c.send(owner, request{method: "DELETE", path: "/api/v1/plan/calendars/" + calID + "/members/" + user.ID})
		}},
		{"withdraws", func(_ client, _ string, _, user authheader.User) int {
			if err := a.services.Cleanup.RemoveUser(a.ctx, user.ID); err != nil {
				return 0
			}
			return 200
		}},
	}

	for _, w := range writes {
		for _, out := range outs {
			for _, self := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, %s, by themself %v", w.name, out.name, self), func(t *testing.T) {
					c := client{t: t, url: a.url}
					owner, user := a.person(c), a.person(c)
					by := owner
					if self {
						by = user
					}
					calID := a.shared(c, owner, user)
					q := w.make(c, calID, owner, user.ID)
					wrote, left := make(chan int, 1), make(chan int, 1)
					if err := platform.InTx(a.ctx, a.pool, func(tx platform.DB) error {
						if _, err := tx.Exec(a.ctx, `LOCK TABLE `+w.table+` IN SHARE MODE`); err != nil {
							return err
						}
						go func() { wrote <- c.send(by, q) }()
						waitFor(t, func() bool { return lockWaiters(a.ctx, a.pool) == 1 }, "the write has begun")
						go func() { left <- out.run(c, calID, owner, user) }()
						waitFor(t, func() bool { return len(left) == 1 || lockWaiters(a.ctx, a.pool) == 2 }, "the user is out or waits")
						return nil
					}); err != nil {
						t.Fatal(err)
					}
					if x, y := <-wrote, <-left; x != 200 || y != 200 {
						t.Errorf("write = %d, out = %d, want 200", x, y)
					}
					a.membersOnly(t, calID, user.ID)
				})
			}
		}
	}

	t.Run("after the user is out", func(t *testing.T) {
		for _, w := range writes {
			for _, self := range []bool{false, true} {
				c := client{t: t, url: a.url}
				owner, user := a.person(c), a.person(c)
				calID := a.shared(c, owner, user)
				q := w.make(c, calID, owner, user.ID)
				by, want := owner, 400
				if w.name == "comment on an occurrence" {
					want = 200
				}
				if self {
					by, want = user, 403
				}
				wrote := make(chan int, 1)
				if err := platform.InTx(a.ctx, a.pool, func(tx platform.DB) error {
					if _, err := tx.Exec(a.ctx, `SELECT id FROM pl_calendars WHERE id = $1 FOR UPDATE`, calID); err != nil {
						return err
					}
					go func() { wrote <- c.send(by, q) }()
					waitFor(t, func() bool { return lockWaiters(a.ctx, a.pool) == 1 }, "the write waits for the calendar")
					/* The rule assignee stays, as an old row would. */
					_, err := tx.Exec(a.ctx, `DELETE FROM pl_calendar_members WHERE calendar_id = $1 AND user_id = $2`, calID, user.ID)
					return err
				}); err != nil {
					t.Fatal(err)
				}
				if got := <-wrote; got != want {
					t.Errorf("%s, by themself %v = %d, want %d", w.name, self, got, want)
				}
				if n, err := platform.Count(a.ctx, a.pool, `SELECT count(*) FROM pl_event_assignees WHERE user_id = $1`, user.ID); err != nil || n != 0 {
					t.Errorf("%s, by themself %v: %d event assignees, %v", w.name, self, n, err)
				}
			}
		}
	})

	t.Run("many times", func(t *testing.T) {
		const rounds = 10
		for _, w := range writes {
			for _, out := range outs {
				for round := range rounds {
					c := client{t: t, url: a.url}
					owner, user := a.person(c), a.person(c)
					calID := a.shared(c, owner, user)
					by := []authheader.User{owner, user, owner}
					requests := []request{w.make(c, calID, owner, user.ID), w.make(c, calID, owner, user.ID), w.make(c, calID, owner, user.ID)}
					statuses := make([]int, len(requests))
					var left int
					start := make(chan struct{})
					var wg sync.WaitGroup
					for i, q := range requests {
						wg.Go(func() { <-start; statuses[i] = c.send(by[i], q) })
					}
					wg.Go(func() {
						<-start
						time.Sleep(time.Duration(round%5) * time.Millisecond)
						left = out.run(c, calID, owner, user)
					})
					close(start)
					wg.Wait()
					if left != 200 {
						t.Errorf("%s, %s: out = %d", w.name, out.name, left)
					}
					for _, s := range statuses {
						if s != 200 && s != 400 && s != 403 {
							t.Errorf("%s, %s: write = %d", w.name, out.name, s)
						}
					}
					a.membersOnly(t, calID, user.ID)
				}
			}
		}
	})
}

// TestIntegrationOccurrenceAssignees stores occurrences of a rule that still names someone who is not
// a member: the others are copied.
func TestIntegrationOccurrenceAssignees(t *testing.T) {
	a := newAssigning(t, "myworld_plan_it_occurrence_assignees", "01itoa")
	c := client{t: t, url: a.url}
	owner, member, gone := a.person(c), a.person(c), a.person(c)
	calID := a.shared(c, owner, member)
	/* Being a member of another calendar changes nothing. */
	a.shared(c, gone)
	const events = "/api/v1/plan/events"
	ruleID := data(c.call(owner, "POST", events+"/recurrence-rules", item(calID, "반복", member.ID, owner.ID), 200))["id"].(string)
	a.insert(t, "pl_recurrence_rule_assignees", "rule_id", ruleID, gone.ID)

	edited := data(c.call(owner, "PUT", events+"/"+ruleID+"~2026-12-14", map[string]any{"memo": "메모"}, 200))["id"].(string)
	commented := data(c.call(owner, "POST", events+"/"+ruleID+"~2026-12-21/comments", map[string]any{"content": "댓글"}, 200))["eventId"].(string)
	for _, id := range []string{edited, commented} {
		got, err := platform.Strings(a.pool.Query(a.ctx, `SELECT user_id FROM pl_event_assignees WHERE event_id = $1`, id))
		if err != nil || !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values([]string{member.ID, owner.ID}))) {
			t.Errorf("assignees %v, %v, want the two members", got, err)
		}
	}
}

// TestIntegrationReminderMembers sends "tomorrow" reminders of events with assignee rows of someone who
// is not a member: only members hear about them, all of them when no assignee is one.
func TestIntegrationReminderMembers(t *testing.T) {
	a := newAssigning(t, "myworld_plan_it_reminder_members", "01itrm")
	c := client{t: t, url: a.url}
	owner, member, gone := a.person(c), a.person(c), a.person(c)
	calID := a.shared(c, owner, member, gone)
	own := a.shared(c, gone)
	event := func(by authheader.User, cal, title string, assignees ...string) string {
		return data(c.call(by, "POST", "/api/v1/plan/events", item(cal, title, assignees...), 200))["id"].(string)
	}
	mixed := event(owner, calID, "둘", member.ID, gone.ID)
	alone := event(owner, calID, "하나", gone.ID)
	event(owner, calID, "없음")
	event(owner, calID, "멤버", member.ID)
	event(gone, own, "내 것", gone.ID)
	c.call(gone, "DELETE", "/api/v1/plan/calendars/"+calID+"/members/"+gone.ID, nil, 200)
	/* Rows from before. */
	a.insert(t, "pl_event_assignees", "event_id", mixed, gone.ID)
	a.insert(t, "pl_event_assignees", "event_id", alone, gone.ID)

	now := func() time.Time { return time.Date(2026, 12, 6, 9, 3, 0, 0, reminder.KST) }
	sent, err := reminder.New(a.services.Notification.Reminders(), now).TomorrowEvents(a.ctx)
	if err != nil || sent != 7 {
		t.Errorf("sent %d, %v, want 7", sent, err)
	}
	rows, err := a.pool.Query(a.ctx, `SELECT user_id, string_agg(replace(body, '내일 일정: ', ''), ',' ORDER BY body COLLATE "C") FROM pl_notifications
		WHERE title = '내일 일정' GROUP BY user_id`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	var user, titles string
	if _, err := pgx.ForEachRow(rows, []any{&user, &titles}, func() error { got[user] = titles; return nil }); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{owner.ID: "없음,하나", member.ID: "둘,멤버,없음,하나", gone.ID: "내 것"}
	if !maps.Equal(got, want) {
		t.Errorf("reminders %v, want %v", got, want)
	}
}
