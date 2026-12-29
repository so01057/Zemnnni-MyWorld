package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/extract"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/* resized opens another pool of at most size connections on pool's database. */
func resized(t *testing.T, ctx context.Context, pool *pgxpool.Pool, size int32) *pgxpool.Pool {
	t.Helper()
	cfg := pool.Config()
	cfg.MaxConns = size
	out, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(out.Close)
	return out
}

/* limited gives each request at most limit to answer. */
func limited(limit time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), limit)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

/* addHolidays marks days off with made-up names. */
func addHolidays(t *testing.T, ctx context.Context, pool *pgxpool.Pool, dates ...string) {
	t.Helper()
	for _, d := range dates {
		if _, err := pool.Exec(ctx, `INSERT INTO pl_holidays (id, locdate, date_name, source_type, is_holiday, use_yn)
			VALUES ($1, $2::text::date, '시험 휴일', 'REST_DE', 'Y', 'Y')`, platform.NewID(), d); err != nil {
			t.Fatal(err)
		}
	}
}

// TestIntegrationOccurrenceHolidays stores occurrences of rules that avoid holidays: each lands on
// the day the calendar showed before it was stored, one at a time and several together.
func TestIntegrationOccurrenceHolidays(t *testing.T) {
	ctx := context.Background()
	admin := roomyDatabase(t, ctx, "myworld_plan_it_holidays")
	pool := resized(t, ctx, admin, 4)
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(limited(10*time.Second, Router(Build(pool, platform.Config{StorageLocalDir: t.TempDir()}), guard)))
	defer srv.Close()
	c := client{t: t, url: srv.URL}
	owner := authheader.User{ID: "01ithdow000000000000000000", Role: authheader.RoleUser}
	c.call(owner, "POST", "/api/v1/plan/membership/join", nil, 200)
	calID := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "휴일"}, 200))["id"].(string)
	const events = "/api/v1/plan/events"
	addHolidays(t, ctx, admin, "2026-12-14", "2026-12-15", "2026-12-21")

	newRule := func(typ, direction, weekend string) string {
		return data(c.call(owner, "POST", events+"/recurrence-rules", map[string]any{"calendarId": calID, "title": "반복",
			"startDt": "2026-12-07T09:00:00", "endDt": "2026-12-07T10:00:00", "recurrenceType": typ,
			"avoidHolidayYn": "Y", "avoidWeekendYn": weekend, "adjustDirection": direction}, 200))["id"].(string)
	}
	for _, tc := range []struct{ direction, weekend, pattern, want string }{
		{"AFTER", "N", "2026-12-07", "2026-12-07"},
		{"AFTER", "N", "2026-12-14", "2026-12-16"},
		{"AFTER", "N", "2026-12-21", "2026-12-22"},
		{"BEFORE", "N", "2026-12-14", "2026-12-13"},
		{"BEFORE", "Y", "2026-12-14", "2026-12-11"},
		{"BEFORE", "Y", "2026-12-21", "2026-12-18"},
	} {
		t.Run(tc.direction+" weekend "+tc.weekend+" "+tc.pattern, func(t *testing.T) {
			c := client{t: t, url: srv.URL}
			id, want := newRule("WEEKLY", tc.direction, tc.weekend)+"~"+tc.pattern, tc.want+"T09:00:00"
			shown := ""
			for _, x := range list(c.call(owner, "GET", events+"?calendarId="+calID+"&from=2026-12-01T00:00:00&to=2026-12-31T23:00:00", nil, 200)) {
				if e := x.(map[string]any); e["id"] == id {
					shown, _ = e["startDt"].(string)
				}
			}
			stored := data(c.call(owner, "PUT", events+"/"+id, map[string]any{"memo": "저장"}, 200))["startDt"]
			if shown != want || stored != want {
				t.Errorf("shown %v, stored %v, want %s", shown, stored, want)
			}
		})
	}

	t.Run("several together", func(t *testing.T) {
		const count = 8
		ruleID := newRule("WEEKLY", "AFTER", "N")
		statuses := make([]int, count)
		var wg sync.WaitGroup
		err := platform.InTx(ctx, admin, func(tx platform.DB) error {
			if _, err := tx.Exec(ctx, `SELECT id FROM pl_calendars WHERE id = $1 FOR UPDATE`, calID); err != nil {
				return err
			}
			for i := range count {
				date := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 7*i).Format(time.DateOnly)
				wg.Go(func() {
					statuses[i] = c.send(owner, request{"PUT", events + "/" + ruleID + "~" + date, "application/json", `{"memo":"함께"}`})
				})
			}
			waitFor(t, func() bool {
				var waiting int32
				_ = admin.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
				return waiting == pool.Config().MaxConns
			}, "the requests have begun")
			return nil
		})
		wg.Wait()
		if err != nil {
			t.Fatal(err)
		}
		for i, status := range statuses {
			if status != 200 {
				t.Errorf("request %d = %d, want 200", i, status)
			}
		}
		if n, err := platform.Count(ctx, admin, `SELECT count(*) FROM pl_events WHERE recurrence_rule_id = $1`, ruleID); err != nil || n != count {
			t.Errorf("stored %d, %v, want %d", n, err, count)
		}
	})
}

// TestIntegrationOneConnection calls every API that writes, one after another, on a pool of one
// connection: a request that opened a transaction reads and writes through it only. A new write
// route has to be called here too.
func TestIntegrationOneConnection(t *testing.T) {
	ctx := context.Background()
	admin := roomyDatabase(t, ctx, "myworld_plan_it_one_connection")
	pool := resized(t, ctx, admin, 1)
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	claude := &fakeServer{}
	claudeSrv := httptest.NewServer(claude)
	defer claudeSrv.Close()
	owner := authheader.User{ID: "01itonow000000000000000000", Role: authheader.RoleUser}
	dir := t.TempDir()
	services := Build(pool, platform.Config{StorageLocalDir: dir})
	services.Extract = extract.NewService(pool, objectstore.NewLocal(dir), services.Event,
		extract.Settings{UserIDs: []string{owner.ID}, APIKey: fmt.Sprintf("it-%d", time.Now().UnixNano()), BaseURL: claudeSrv.URL})
	router := Router(services, guard)
	routes := router.(chi.Routes)
	name := func(method, pattern string) string { return method + " " + strings.TrimSuffix(pattern, "/") }
	var mu sync.Mutex
	called := map[string]bool{}
	srv := httptest.NewServer(limited(5*time.Second, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rc := chi.NewRouteContext(); routes.Match(rc, r.Method, r.URL.Path) {
			mu.Lock()
			called[name(r.Method, rc.RoutePattern())] = true
			mu.Unlock()
		}
		router.ServeHTTP(w, r)
	})))
	defer srv.Close()
	c := client{t: t, url: srv.URL}
	member := authheader.User{ID: "01itonmb000000000000000000", Role: authheader.RoleUser}
	manager := authheader.User{ID: "01itonad000000000000000000", Role: authheader.RoleAdmin}
	const (
		plan      = "/api/v1/plan"
		calendars = plan + "/calendars"
		events    = plan + "/events"
		period    = plan + "/period"
	)
	type body = map[string]any
	id := func(m map[string]any) string { return data(m)["id"].(string) }
	for _, u := range []authheader.User{owner, member} {
		c.call(u, "POST", plan+"/membership/join", nil, 200)
	}
	addHolidays(t, ctx, admin, "2026-12-14", "2026-12-15", "2026-12-21", "2026-12-28")

	/* Calendars. */
	calID := id(c.call(owner, "POST", calendars, body{"calendarName": "하나"}, 200))
	cal := calendars + "/" + calID
	c.call(owner, "PUT", cal, body{"calendarName": "하나 고침"}, 200)
	invite := data(c.call(owner, "POST", cal+"/invite-code/regenerate", nil, 200))["inviteCode"]
	c.call(member, "POST", calendars+"/join", body{"inviteCode": invite}, 200)
	c.call(member, "PUT", cal+"/nickname", body{"nickname": "별명"}, 200)

	/* Events, rules that avoid holidays, and comments. */
	item := body{"calendarId": calID, "title": "일정", "startDt": "2026-12-07T09:00:00", "endDt": "2026-12-07T10:00:00",
		"recurrenceType": "WEEKLY", "avoidHolidayYn": "Y", "adjustDirection": "AFTER", "assigneeUserIds": []string{owner.ID, member.ID}}
	evID := id(c.call(owner, "POST", events, item, 200))
	c.call(owner, "PUT", events+"/"+evID, body{"title": "고침", "assigneeUserIds": []string{member.ID}}, 200)
	ruleID := id(c.call(owner, "POST", events+"/recurrence-rules", item, 200))
	c.call(owner, "PUT", events+"/"+ruleID+"~2026-12-14", body{"title": "회차 고침"}, 200)
	comment := data(c.call(owner, "POST", events+"/"+ruleID+"~2026-12-21/comments", body{"content": "댓글"}, 200))
	c.call(owner, "DELETE", events+"/"+comment["eventId"].(string)+"/comments/"+comment["id"].(string), nil, 200)
	c.call(owner, "DELETE", events+"/"+ruleID+"~2026-12-14", nil, 200)
	c.call(owner, "DELETE", events+"/"+ruleID+"~2026-12-28", nil, 200)
	c.call(owner, "DELETE", events+"/recurrence-rules/"+ruleID, nil, 200)
	group := platform.NewID()
	if _, err := admin.Exec(ctx, `UPDATE pl_events SET recurrence_group_id = $2 WHERE id = $1`, evID, group); err != nil {
		t.Fatal(err)
	}
	c.call(owner, "DELETE", events+"/series/"+group, nil, 200)
	c.call(owner, "DELETE", events+"/"+id(c.call(owner, "POST", events, item, 200)), nil, 200)

	/* Day photos and gifticons. */
	image := testImage("png", 4, 4)
	photos := []string{}
	for range 3 {
		photos = append(photos, id(c.upload(owner, "POST", cal+"/days/2026-12-14/photos", image, 200)))
	}
	c.upload(owner, "PUT", cal+"/photos/"+photos[0], image, 200)
	c.call(owner, "PUT", cal+"/days/2026-12-14/cover", body{"photoId": photos[1]}, 200)
	c.call(owner, "DELETE", cal+"/photos/"+photos[1], nil, 200)
	c.call(owner, "DELETE", cal+"/photos", body{"photoIds": []string{photos[0], photos[2]}}, 200)
	gifticon := cal + "/gifticons/" + id(c.upload(owner, "POST", cal+"/gifticons", image, 200))
	c.call(owner, "PUT", gifticon, body{"title": "쿠폰"}, 200)
	c.call(owner, "PUT", gifticon+"/used", nil, 200)
	c.call(owner, "DELETE", gifticon+"/used", nil, 200)
	c.call(owner, "DELETE", gifticon, nil, 200)

	/* Event extraction: the work after the upload shares the one connection with the requests. */
	claude.answer(500, `{}`)
	extraction := extractions + "/" + c.settled(owner, id(c.submit(owner, "text", nil, "지어낸 글", "", 202)))["id"].(string)
	claude.answer(200, claudeSays(found(body{"title": "하나"}), found(body{"title": "둘"})))
	c.call(owner, "POST", extraction+"/retry", nil, 202)
	candidates := itemsOf(c.settled(owner, strings.TrimPrefix(extraction, extractions+"/")))
	if len(candidates) != 2 {
		t.Fatalf("candidates %v", candidates)
	}
	first, second := extraction+"/items/"+candidates[0]["id"].(string), extraction+"/items/"+candidates[1]["id"].(string)
	c.call(owner, "PATCH", first, body{"title": "하나 고침", "calendarId": calID}, 200)
	c.call(owner, "POST", first+"/save", nil, 200)
	c.call(owner, "DELETE", second, nil, 200)
	c.call(owner, "DELETE", extraction, nil, 200)
	services.Extract.Wait()

	/* Notifications, push and settings. */
	c.call(owner, "POST", plan+"/notifications/test", nil, 200)
	note := list(c.call(owner, "GET", plan+"/notifications", nil, 200))[0].(map[string]any)["id"].(string)
	c.call(owner, "PUT", plan+"/notifications/"+note+"/read", nil, 200)
	c.call(owner, "PUT", plan+"/notifications/read-all", nil, 200)
	sub := browserSubscription(t)
	c.call(owner, "POST", plan+"/push/subscribe", sub, 200)
	c.call(owner, "DELETE", plan+"/push/subscribe", sub, 200)
	c.call(owner, "PUT", plan+"/settings", body{"showHolidaysYn": "N"}, 200)
	c.call(owner, "PATCH", plan+"/settings", body{"showHolidaysYn": "Y"}, 200)

	/* Period records and share links. */
	marker := period + "/markers/" + id(c.call(owner, "POST", period+"/markers", body{"date": "2026-12-01", "type": "START"}, 200))
	c.call(owner, "PUT", marker, body{"date": "2026-12-02", "type": "START"}, 200)
	c.call(owner, "DELETE", marker, nil, 200)
	share := data(c.call(owner, "POST", period+"/shares", nil, 200))
	c.call(member, "POST", period+"/shares/redeem", body{"inviteCode": share["inviteCode"]}, 200)
	c.call(owner, "PUT", period+"/shares/"+share["id"].(string)+"/label", body{"label": "이름"}, 200)
	c.call(owner, "DELETE", period+"/shares/"+share["id"].(string), nil, 200)

	/* Grades and access policies. */
	grades, policies := plan+"/admin/grades", plan+"/admin/access-policies"
	grade := body{"gradeCode": "ITONE", "gradeName": "시험", "priority": 90}
	c.call(manager, "POST", grades, grade, 200)
	c.call(manager, "PUT", grades+"/ITONE", grade, 200)
	c.call(manager, "DELETE", grades+"/ITONE", nil, 200)
	policy := body{"pathPattern": plan + "/it-one/**", "httpMethod": "GET", "accessLevel": "AUTHENTICATED", "sortOrder": 900}
	policyID := data(c.call(manager, "POST", policies, policy, 200))["policyId"].(string)
	c.call(manager, "PUT", policies+"/"+policyID, policy, 200)
	c.call(manager, "POST", policies+"/refresh", nil, 200)
	c.call(manager, "DELETE", policies+"/"+policyID, nil, 200)

	/* Leaving, deleting, and the withdrawal cleanup of a user who has a calendar alone and a shared one. */
	c.call(member, "DELETE", cal+"/members/"+member.ID, nil, 200)
	c.call(member, "POST", calendars+"/join", body{"inviteCode": invite}, 200)
	c.call(owner, "DELETE", cal+"/members/"+member.ID, nil, 200)
	c.call(member, "POST", calendars+"/join", body{"inviteCode": invite}, 200)
	c.call(owner, "DELETE", calendars+"/"+id(c.call(owner, "POST", calendars, body{"calendarName": "지움"}, 200)), nil, 200)
	c.call(owner, "POST", calendars, body{"calendarName": "혼자"}, 200)
	limit, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := services.Cleanup.RemoveUser(limit, owner.ID); err != nil {
		t.Errorf("withdrawal cleanup: %v", err)
	}
	c.call(member, "DELETE", plan+"/membership/withdraw", nil, 200)

	if err := chi.Walk(routes, func(method, pattern string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if route := name(method, strings.ReplaceAll(pattern, "/*/", "/")); method != http.MethodGet && !called[route] {
			return fmt.Errorf("%s is not called by this test", route)
		}
		return nil
	}); err != nil {
		t.Error(err)
	}
}
