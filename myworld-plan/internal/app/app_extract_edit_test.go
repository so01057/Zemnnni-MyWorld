package app

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
)

/* edited is the answer to a changed candidate. */
type edited struct {
	status     int
	code       string
	calendarID any
}

/* edit changes a candidate of the owner. It may run beside the test. */
func (w *extractWorld) edit(id, itemID, body string) edited {
	req, _ := http.NewRequest("PATCH", w.url+w.path(id, "items", itemID), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(authheader.HeaderUserID, w.owner.ID)
	req.Header.Set(authheader.HeaderUserRole, w.owner.Role)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return edited{}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out struct {
		Code string         `json:"code"`
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(raw, &out)
	return edited{status: resp.StatusCode, code: out.Code, calendarID: out.Data["calendarId"]}
}

// TestIntegrationExtractionEdit: a candidate that is changed never stays in a calendar that is
// deleted or that its user left, and an edit that does not name a calendar keeps the one it has.
func TestIntegrationExtractionEdit(t *testing.T) {
	w := newExtractWorld(t, "myworld_plan_it_extract_edit", nil)
	friend := authheader.User{ID: "01itxwfr000000000000000000", Role: authheader.RoleUser}
	w.call(friend, "POST", "/api/v1/plan/membership/join", nil, 200)
	logs := &logBuffer{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	defer slog.SetDefault(before)

	const (
		calendars    = "/api/v1/plan/calendars"
		title        = `{"title":"고친 제목"}`
		lockItem     = `SELECT id FROM pl_event_extraction_items WHERE id = $1 FOR UPDATE`
		lockCalendar = `SELECT id FROM pl_calendars WHERE id = $1 FOR UPDATE`
	)
	stays := func(string) string { return title }
	moves := func(calID string) string { return `{"title":"고친 제목","calendarId":"` + calID + `"}` }
	const (
		together = iota
		editFirst
		calendarFirst
		orders
	)

	/* round runs both sides at once, in the order given, and checks what is left. */
	round := func(t *testing.T, order int, by authheader.User, inside bool, body func(string) string) {
		t.Helper()
		w := w.in(t)
		cal := data(w.call(by, "POST", calendars, map[string]any{"calendarName": "지어낸 모임방"}, 200))
		calID := cal["id"].(string)
		gone := calendars + "/" + calID
		if by.ID != w.owner.ID {
			w.call(w.owner, "POST", calendars+"/join", map[string]any{"inviteCode": cal["inviteCode"]}, 200)
			gone += "/members/" + w.owner.ID
		}
		id, items := w.ready("하나")
		lock, held := lockCalendar, calID
		if inside {
			w.exec(`UPDATE pl_event_extraction_items SET calendar_id = $2 WHERE id = $1`, items[0], calID)
			lock, held = lockItem, items[0]
		}

		/* The row both sides need is held until they wait for it. */
		hold, err := w.pool.Begin(w.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = hold.Rollback(w.ctx) }()
		if _, err := hold.Exec(w.ctx, lock, held); err != nil {
			t.Fatal(err)
		}
		var got edited
		var left int
		var wg sync.WaitGroup
		first, second := func() { got = w.edit(id, items[0], body(calID)) }, func() { left = w.status(w.owner, "DELETE", gone) }
		if order == calendarFirst {
			first, second = second, first
		}
		wg.Go(first)
		if order != together {
			waitFor(t, func() bool { return lockWaiters(w.ctx, w.pool) == 1 }, "the first side waits")
		}
		wg.Go(second)
		waitFor(t, func() bool { return lockWaiters(w.ctx, w.pool) == 2 }, "both sides wait")
		if err := hold.Commit(w.ctx); err != nil {
			t.Fatal(err)
		}
		wg.Wait()

		if left != 200 {
			t.Errorf("the calendar answered %d", left)
		}
		refused := got.status == 400 && got.code == string(planerr.ExtractCalendarRequired)
		if got.status != 200 && (inside || !refused) {
			t.Errorf("the change answered %d %s", got.status, got.code)
		}
		if w.count(`SELECT count(*) FROM pl_event_extraction_items WHERE id = $1 AND calendar_id IS NOT NULL AND calendar_id <> $2`, items[0], w.calendarID) != 0 {
			t.Error("the candidate is still in the calendar")
		}
		if n := w.count(`SELECT count(*) FROM pl_event_extraction_items WHERE id = $1 AND title = '고친 제목'`, items[0]); (n == 1) != (got.status == 200) {
			t.Errorf("answered %d but %d candidates have the new title", got.status, n)
		}
		w.call(w.owner, "DELETE", w.path(id), nil, 200)
	}
	for _, tc := range []struct {
		name string
		/* by made the calendar: the owner deletes their own and leaves another's. */
		by authheader.User
		/* inside: the candidate is in that calendar already. */
		inside bool
		body   func(calID string) string
	}{
		{"calendar deleted, title only", w.owner, true, stays},
		{"calendar deleted, title and calendar", w.owner, false, moves},
		{"calendar left, title only", friend, true, stays},
		{"calendar left, title and calendar", friend, false, moves},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := range 8 * orders {
				round(t, i%orders, tc.by, tc.inside, tc.body)
			}
		})
	}
	if n := strings.Count(logs.String(), "deadlock"); n != 0 {
		t.Errorf("%d deadlocks", n)
	}

	t.Run("one after the other", func(t *testing.T) {
		w := w.in(t)
		id, items := w.ready("하나")
		other := data(w.call(w.owner, "POST", calendars, map[string]any{"calendarName": "지어낸 다른 방"}, 200))["id"].(string)
		for _, tc := range []struct {
			body string
			want any
		}{
			{title, w.calendarID},
			{moves(other), other},
			{title, other},
			{`{"calendarId":null}`, nil},
			{title, nil},
		} {
			if got := w.edit(id, items[0], tc.body); got.status != 200 || got.calendarID != tc.want {
				t.Errorf("%s: %+v, want calendar %v", tc.body, got, tc.want)
			}
			if now := itemsOf(w.settled(w.owner, id))[0]["calendarId"]; now != tc.want {
				t.Errorf("%s: stored calendar %v, want %v", tc.body, now, tc.want)
			}
		}
	})
}
