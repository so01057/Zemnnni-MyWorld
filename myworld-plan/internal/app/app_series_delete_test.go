package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/* series is a repeating event with a stored occurrence that has a comment and an assignee. */
type series struct {
	delete request
	/* writes change one occurrence of it, or add to one. */
	writes []request
	/* gone deletes its rows, with $1 as the rule or group. */
	gone []string
	id   string
}

/* rule is a series made of a rule; its other occurrences have no row. */
func (a *assigning) rule(c client, calID string, owner, member authheader.User) series {
	const events = "/api/v1/plan/events"
	id := data(c.call(owner, "POST", events+"/recurrence-rules", item(calID, "반복", owner.ID, member.ID), 200))["id"].(string)
	stored := data(c.call(owner, "PUT", events+"/"+id+"~2026-12-14", map[string]any{"title": "저장됨"}, 200))["id"].(string)
	c.call(owner, "POST", events+"/"+stored+"/comments", map[string]any{"content": "댓글"}, 200)
	writes := append(writesOf(stored, owner.ID), writesOf(id+"~2026-12-21", owner.ID)...)
	return series{id: id, delete: request{method: "DELETE", path: events + "/recurrence-rules/" + id}, writes: writes, gone: []string{
		`DELETE FROM pl_event_comments WHERE event_id IN (SELECT id FROM pl_events WHERE recurrence_rule_id = $1)`,
		`DELETE FROM pl_event_assignees WHERE event_id IN (SELECT id FROM pl_events WHERE recurrence_rule_id = $1)`,
		`DELETE FROM pl_events WHERE recurrence_rule_id = $1`,
		`DELETE FROM pl_recurrence_rule_assignees WHERE rule_id = $1`,
		`DELETE FROM pl_recurrence_rules WHERE id = $1`,
	}}
}

/* group is a legacy series: events that share a group. */
func (a *assigning) group(c client, calID string, owner, member authheader.User) series {
	const events = "/api/v1/plan/events"
	group := platform.NewID()
	var stored string
	for range 2 {
		stored = data(c.call(owner, "POST", events, item(calID, "옛 반복", owner.ID, member.ID), 200))["id"].(string)
		if _, err := a.pool.Exec(a.ctx, `UPDATE pl_events SET recurrence_group_id = $2 WHERE id = $1`, stored, group); err != nil {
			c.t.Fatal(err)
		}
	}
	c.call(owner, "POST", events+"/"+stored+"/comments", map[string]any{"content": "댓글"}, 200)
	return series{id: group, delete: request{method: "DELETE", path: events + "/series/" + group}, writes: writesOf(stored, owner.ID), gone: []string{
		`DELETE FROM pl_event_comments WHERE event_id IN (SELECT id FROM pl_events WHERE recurrence_group_id = $1)`,
		`DELETE FROM pl_event_assignees WHERE event_id IN (SELECT id FROM pl_events WHERE recurrence_group_id = $1)`,
		`DELETE FROM pl_events WHERE recurrence_group_id = $1`,
	}}
}

func writesOf(id, assignee string) []request {
	path := "/api/v1/plan/events/" + id
	return []request{
		{"PUT", path, "application/json", fmt.Sprintf(`{"title":"고침","assigneeUserIds":[%q]}`, assignee)},
		{"POST", path + "/comments", "application/json", `{"content":"동시 댓글"}`},
		{method: "DELETE", path: path},
	}
}

/* nothingLoose checks the tables after the series id was deleted. */
func (a *assigning) nothingLoose(t *testing.T, id string) {
	t.Helper()
	for what, sql := range map[string]string{
		"events of no calendar":         `pl_events x WHERE NOT EXISTS (SELECT 1 FROM pl_calendars c WHERE c.id = x.calendar_id)`,
		"rules of no calendar":          `pl_recurrence_rules x WHERE NOT EXISTS (SELECT 1 FROM pl_calendars c WHERE c.id = x.calendar_id)`,
		"events of no rule":             `pl_events x WHERE x.recurrence_rule_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM pl_recurrence_rules r WHERE r.id = x.recurrence_rule_id)`,
		"exclusions of no rule":         `pl_recurrence_exclusions x WHERE NOT EXISTS (SELECT 1 FROM pl_recurrence_rules r WHERE r.id = x.rule_id)`,
		"assignees of no rule":          `pl_recurrence_rule_assignees x WHERE NOT EXISTS (SELECT 1 FROM pl_recurrence_rules r WHERE r.id = x.rule_id)`,
		"assignees of no event":         `pl_event_assignees x WHERE NOT EXISTS (SELECT 1 FROM pl_events e WHERE e.id = x.event_id)`,
		"comments of no event":          `pl_event_comments x WHERE NOT EXISTS (SELECT 1 FROM pl_events e WHERE e.id = x.event_id)`,
		"events of the deleted series":  `pl_events x WHERE '` + id + `' IN (x.recurrence_rule_id, x.recurrence_group_id)`,
		"the rule of the series itself": `pl_recurrence_rules x WHERE x.id = '` + id + `'`,
	} {
		if n, err := platform.Count(a.ctx, a.pool, `SELECT count(*) FROM `+sql); err != nil || n != 0 {
			t.Errorf("%s: %d, %v", what, n, err)
		}
	}
}

/* while locks the calendar with strength, waits until q waits for it, runs then and commits; it returns q's status. */
func (a *assigning) while(t *testing.T, calID, strength string, u authheader.User, q request, then func(tx platform.DB) error) int {
	t.Helper()
	status := make(chan int, 1)
	if err := platform.InTx(a.ctx, a.pool, func(tx platform.DB) error {
		if _, err := tx.Exec(a.ctx, `SELECT id FROM pl_calendars WHERE id = $1 `+strength, calID); err != nil {
			return err
		}
		go func() { status <- client{t: t, url: a.url}.send(u, q) }()
		waitFor(t, func() bool { return lockWaiters(a.ctx, a.pool) == 1 }, q.method+" "+q.path+" waits for the calendar")
		return then(tx)
	}); err != nil {
		t.Fatal(err)
	}
	return <-status
}

// TestIntegrationDeleteSeries deletes a whole series, a rule or a legacy group, together with other
// requests: the calendar is held first.
func TestIntegrationDeleteSeries(t *testing.T) {
	a := newAssigning(t, "myworld_plan_it_series", "01itsd")
	const (
		calendars = "/api/v1/plan/calendars/"
		forUpdate = "FOR UPDATE"
	)
	for _, kind := range []struct {
		name, missing string
		make          func(c client, calID string, owner, member authheader.User) series
	}{{"rule", "PLAN010", a.rule}, {"legacy group", "PLAN011", a.group}} {
		/* made is a new calendar of owner and member with a series. */
		made := func(t *testing.T) (c client, calID string, owner, member authheader.User, s series) {
			c = client{t: t, url: a.url}
			owner, member = a.person(c), a.person(c)
			calID = a.shared(c, owner, member)
			return c, calID, owner, member, kind.make(c, calID, owner, member)
		}

		t.Run(kind.name+": answers", func(t *testing.T) {
			c, calID, _, member, s := made(t)
			outsider := a.person(c)
			refused := func() {
				t.Helper()
				c.code(outsider, "DELETE", s.delete.path, nil, 403, "PLAN002")
				c.code(member, "DELETE", s.delete.path+"0", nil, 404, kind.missing)
			}
			refused()
			/* Refused requests do not wait for the calendar. */
			if err := platform.InTx(a.ctx, a.pool, func(tx platform.DB) error {
				_, err := tx.Exec(a.ctx, `SELECT id FROM pl_calendars WHERE id = $1 FOR UPDATE`, calID)
				refused()
				return err
			}); err != nil {
				t.Fatal(err)
			}
			c.call(member, "DELETE", s.delete.path, nil, 200)
			c.code(member, "DELETE", s.delete.path, nil, 404, kind.missing)
			a.nothingLoose(t, s.id)
		})

		t.Run(kind.name+": holds the calendar first", func(t *testing.T) {
			c, calID, owner, _, s := made(t)
			if got := c.behindPurge(a.ctx, a.pool, calID, owner, s.delete); got != 404 {
				t.Errorf("after the calendar went = %d, want 404", got)
			}
			a.nothingLoose(t, s.id)

			_, calID, owner, member, s := made(t)
			if got := a.while(t, calID, forUpdate, member, s.delete, func(tx platform.DB) error {
				_, err := tx.Exec(a.ctx, `DELETE FROM pl_calendar_members WHERE calendar_id = $1 AND user_id = $2`, calID, member.ID)
				return err
			}); got != 403 {
				t.Errorf("after the member went = %d, want 403", got)
			}

			if got := a.while(t, calID, "FOR KEY SHARE", owner, s.delete, func(tx platform.DB) error {
				_, err := tx.Exec(a.ctx, `INSERT INTO pl_event_comments (id, event_id, content, creator)
					SELECT id, id, '늦은 댓글', $2 FROM pl_events WHERE calendar_id = $1`, calID, owner.ID)
				return err
			}); got != 200 {
				t.Errorf("after another holder = %d, want 200", got)
			}
			a.nothingLoose(t, s.id)

			_, _, _, _, s = made(t)
			for i := range append(s.writes, s.delete) {
				_, calID, owner, _, s := made(t)
				q := append(s.writes, s.delete)[i]
				if got := a.while(t, calID, forUpdate, owner, q, func(tx platform.DB) error {
					for _, sql := range s.gone {
						if _, err := tx.Exec(a.ctx, sql, s.id); err != nil {
							return err
						}
					}
					return nil
				}); got != 404 {
					t.Errorf("%s %s after the series went = %d, want 404", q.method, q.path, got)
				}
				a.nothingLoose(t, s.id)
			}
		})

		t.Run(kind.name+": deleting one occurrence holds the calendar first", func(t *testing.T) {
			_, _, _, _, s := made(t)
			for i, q := range s.writes {
				if q.method != "DELETE" {
					continue
				}
				_, calID, owner, _, s := made(t)
				q = s.writes[i]
				events := func() int64 {
					n, err := platform.Count(a.ctx, a.pool, `SELECT count(*) FROM pl_events WHERE calendar_id = $1`, calID)
					if err != nil {
						t.Fatal(err)
					}
					return n
				}
				/* An occurrence without a row gets one below, so it is not counted here. */
				ruleID, date, virtual := strings.Cut(strings.TrimPrefix(q.path, "/api/v1/plan/events/"), "~")
				want := events()
				if !virtual {
					want--
				}
				if got := a.while(t, calID, "FOR KEY SHARE", owner, q, func(tx platform.DB) error {
					if virtual {
						if _, err := tx.Exec(a.ctx, `INSERT INTO pl_events (id, calendar_id, title, start_dt, end_dt, all_day_yn, recurrence_rule_id, original_locdate)
							SELECT $1, calendar_id, title, start_dt, end_dt, all_day_yn, recurrence_rule_id, $3::text::date FROM pl_events WHERE recurrence_rule_id = $2`,
							platform.NewID(), ruleID, date); err != nil {
							return err
						}
					}
					_, err := tx.Exec(a.ctx, `INSERT INTO pl_event_comments (id, event_id, content, creator)
						SELECT id, id, '늦은 댓글', $2 FROM pl_events WHERE calendar_id = $1`, calID, owner.ID)
					return err
				}); got != 200 {
					t.Errorf("%s = %d, want 200", q.path, got)
				}
				if n := events(); n != want {
					t.Errorf("%s: %d events left, want %d", q.path, n, want)
				}
				a.nothingLoose(t, "")
			}
		})

		for _, beside := range []struct {
			name string
			/* ok is what the delete of the series may answer besides 200. */
			ok       []int
			requests func(calID string, owner, member authheader.User, s series) (authheader.User, []request)
		}{
			{"the calendar", []int{403, 404}, func(calID string, owner, _ authheader.User, _ series) (authheader.User, []request) {
				return owner, []request{{method: "DELETE", path: calendars + calID}}
			}},
			{"a member", nil, func(calID string, _, member authheader.User, _ series) (authheader.User, []request) {
				return member, []request{{method: "DELETE", path: calendars + calID + "/members/" + member.ID}}
			}},
			{"occurrences", nil, func(_ string, _, member authheader.User, s series) (authheader.User, []request) {
				return member, s.writes
			}},
		} {
			t.Run(kind.name+": with "+beside.name, func(t *testing.T) {
				for round := range 25 {
					c, calID, owner, member, s := made(t)
					by, requests := beside.requests(calID, owner, member, s)
					deleted := make(chan int, 1)
					go func() {
						time.Sleep(time.Duration(round%5) * time.Millisecond)
						deleted <- c.send(owner, s.delete)
					}()
					for i, got := range c.overlap(by, requests, 0) {
						if got != http.StatusOK && (len(requests) == 1 || got != http.StatusNotFound) {
							t.Errorf("round %d: %s %s = %d", round, requests[i].method, requests[i].path, got)
						}
					}
					got := <-deleted
					ok := got == http.StatusOK
					for _, status := range beside.ok {
						ok = ok || got == status
					}
					if !ok {
						t.Errorf("round %d: delete the series = %d", round, got)
					}
					a.nothingLoose(t, s.id)
				}
			})
		}
	}

	t.Run("a member color: holds the calendar first", func(t *testing.T) {
		c := client{t: t, url: a.url}
		owner := a.person(c)
		calID := a.shared(c, owner)
		if _, err := a.pool.Exec(a.ctx, `UPDATE pl_calendar_members SET color = NULL WHERE calendar_id = $1`, calID); err != nil {
			t.Fatal(err)
		}
		if got := c.behindPurge(a.ctx, a.pool, calID, owner, request{method: "GET", path: calendars + calID}); got != 404 {
			t.Errorf("after the calendar went = %d, want 404", got)
		}
	})
}

// TestIntegrationPhotosWithDeletes changes the photos of one date together with deleting events: the
// calendar is held first.
func TestIntegrationPhotosWithDeletes(t *testing.T) {
	a := newAssigning(t, "myworld_plan_it_photos_deletes", "01itpd")
	contentType, body := photoForm(testImage("png", 20, 10))
	/* made is a new calendar with an event and two photos of one date; the second one is not the cover. */
	made := func(t *testing.T) (owner authheader.User, calID string, remove, upload, replace, cover request) {
		c := client{t: t, url: a.url}
		owner = a.person(c)
		calID = a.shared(c, owner)
		calendarPath := "/api/v1/plan/calendars/" + calID
		day := calendarPath + "/days/2026-12-14"
		event := data(c.call(owner, "POST", "/api/v1/plan/events", item(calID, "일정", owner.ID), 200))["id"].(string)
		var photoID string
		for range 2 {
			photoID = data(c.upload(owner, "POST", day+"/photos", testImage("png", 8, 8), 200))["id"].(string)
		}
		return owner, calID, request{method: "DELETE", path: "/api/v1/plan/events/" + event},
			request{"POST", day + "/photos", contentType, body},
			request{"PUT", calendarPath + "/photos/" + photoID, contentType, body},
			request{"PUT", day + "/cover", "application/json", fmt.Sprintf(`{"photoId":%q}`, photoID)}
	}
	for _, name := range []string{"upload", "cover"} {
		t.Run(name, func(t *testing.T) {
			owner, calID, remove, upload, replace, cover := made(t)
			other := upload
			if name == "cover" {
				other = cover
			}
			requests := []request{other, remove, replace}
			statuses := make([]chan int, len(requests))
			if err := platform.InTx(a.ctx, a.pool, func(tx platform.DB) error {
				if _, err := tx.Exec(a.ctx, `SELECT id FROM pl_calendars WHERE id = $1 FOR UPDATE`, calID); err != nil {
					return err
				}
				for i, q := range requests {
					statuses[i] = make(chan int, 1)
					go func() { statuses[i] <- client{t: t, url: a.url}.send(owner, q) }()
					waitFor(t, func() bool { return lockWaiters(a.ctx, a.pool) == int64(i+1) }, q.method+" "+q.path+" waits for the calendar")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			for i, q := range requests {
				if got := <-statuses[i]; got != http.StatusOK {
					t.Errorf("%s %s = %d, want 200", q.method, q.path, got)
				}
			}
		})
	}
}
