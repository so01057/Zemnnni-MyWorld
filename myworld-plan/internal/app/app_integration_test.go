package app

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/dayphoto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/event"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/gifticon"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/notification"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/reminder"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/migrations"
)

// The integration tests run against a real Postgres. They need PLAN_IT_ADMIN_URL, an admin
// connection to a throwaway server (verify.sh e2e points it at the local stack's Postgres).
// Without it they are skipped, so plain `go test` stays fast and offline.
//
// They carry the Java tests that needed a database: CalendarServiceReleaseTest,
// CalendarServiceRemoveMemberTest, CommentServiceLimitTest, EventServiceTest,
// PushNotificationListenerTest and ServiceMemberControllerTest.
func adminURL(t *testing.T) string {
	u := os.Getenv("PLAN_IT_ADMIN_URL")
	if u == "" {
		t.Skip("PLAN_IT_ADMIN_URL not set")
	}
	return u
}

type pushed struct {
	mu    sync.Mutex
	users []string
}

func (p *pushed) SendToUser(_ context.Context, userID, _, _ string, _ *string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.users = append(p.users, userID)
}

func (p *pushed) count(user string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, u := range p.users {
		if u == user {
			n++
		}
	}
	return n
}

type client struct {
	t   *testing.T
	url string
}

func (c client) call(u authheader.User, method, path string, body any, want int) map[string]any {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.url+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if u.ID != "" {
		req.Header.Set(authheader.HeaderUserID, u.ID)
		req.Header.Set(authheader.HeaderUserRole, u.Role)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		c.t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func (c client) code(u authheader.User, method, path string, body any, want int, code string) map[string]any {
	c.t.Helper()
	out := c.call(u, method, path, body, want)
	if out["code"] != code {
		c.t.Fatalf("%s %s code = %v, want %s (%v)", method, path, out["code"], code, out["detail"])
	}
	return out
}

func data(m map[string]any) map[string]any { return m["data"].(map[string]any) }

/* has reports whether the JSON object carries key at all (null counts). */
func has(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}
func list(m map[string]any) []any { return m["data"].([]any) }

func TestIntegrationAPI(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatalf("second Prepare must change nothing: %v", err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "01itownr") {
			_, _ = w.Write([]byte(`{"success":true,"data":"주인"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer authSrv.Close()
	cfg := platform.Config{AuthServiceURL: authSrv.URL, StorageLocalDir: t.TempDir()}
	services := Build(pool, cfg)
	pushes := &pushed{}
	services.Notification.SetPusher(pushes)
	srv := httptest.NewServer(Router(services, guard))
	defer srv.Close()
	c := client{t: t, url: srv.URL}

	owner := authheader.User{ID: "01itownr000000000000000000", Role: authheader.RoleUser}
	member := authheader.User{ID: "01itmmbr000000000000000000", Role: authheader.RoleUser}
	outsider := authheader.User{ID: "01itoutr000000000000000000", Role: authheader.RoleUser}
	anon := authheader.User{}

	c.call(anon, "GET", "/health", nil, 200)
	c.code(anon, "GET", "/api/v1/plan/calendars", nil, 401, "COMMON401")

	/* ServiceMemberControllerTest: the status is the signed-in user's. */
	if got := c.call(owner, "GET", "/api/v1/plan/membership/status", nil, 200)["data"]; got != false {
		t.Fatalf("status before join = %v", got)
	}
	c.call(owner, "POST", "/api/v1/plan/membership/join", nil, 200)
	c.call(member, "POST", "/api/v1/plan/membership/join", nil, 200)
	if got := c.call(owner, "GET", "/api/v1/plan/membership/status", nil, 200)["data"]; got != true {
		t.Fatalf("status after join = %v", got)
	}
	c.code(owner, "GET", "/api/v1/plan/admin/grades", nil, 403, "COMMON106")

	/* Calendars */
	cal := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "우리집", "color": "#4f46e5"}, 200))
	calID := cal["id"].(string)
	if cal["myRole"] != "OWNER" || len(cal["inviteCode"].(string)) != 8 || cal["members"] != nil {
		t.Fatalf("created %v", cal)
	}
	if len(calID) != 26 || strings.ToLower(calID) != calID {
		t.Fatalf("calendar ids are lowercase ULIDs: %q", calID)
	}
	c.code(member, "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": "NOPE2345"}, 404, "PLAN004")
	joined := data(c.call(member, "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": cal["inviteCode"]}, 200))
	if joined["myRole"] != "MEMBER" {
		t.Fatalf("joined %v", joined)
	}
	c.code(member, "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": cal["inviteCode"]}, 409, "PLAN005")
	detail := data(c.call(member, "GET", "/api/v1/plan/calendars/"+calID, nil, 200))
	members := detail["members"].([]any)
	if len(members) != 2 {
		t.Fatalf("members %v", members)
	}
	first, second := members[0].(map[string]any), members[1].(map[string]any)
	if first["displayName"] != "주인" || first["color"] != "#3172E0" || second["displayName"] != "멤버 0000" || second["color"] != "#E0527A" {
		t.Fatalf("display names and colors: %v", members)
	}
	c.code(outsider, "GET", "/api/v1/plan/calendars/"+calID, nil, 403, "PLAN002")
	c.code(member, "PUT", "/api/v1/plan/calendars/"+calID, map[string]any{"calendarName": "x"}, 403, "PLAN003")
	c.code(owner, "GET", "/api/v1/plan/calendars/nope", nil, 404, "PLAN001")
	nick := data(c.call(member, "PUT", "/api/v1/plan/calendars/"+calID+"/nickname", map[string]any{"nickname": "  둘째  "}, 200))
	if nick["nickname"] != "둘째" || nick["displayName"] != "둘째" {
		t.Fatalf("nickname %v", nick)
	}
	c.code(member, "PUT", "/api/v1/plan/calendars/"+calID+"/nickname", map[string]any{"nickname": strings.Repeat("가", 51)}, 400, "PLAN008")
	if mine := list(c.call(member, "GET", "/api/v1/plan/calendars", nil, 200)); len(mine) != 1 {
		t.Fatalf("mine %v", mine)
	}

	/* Events */
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Truncate(24 * time.Hour)
	iso := func(t time.Time) string { return t.Format("2006-01-02T15:04:05") }
	c.code(owner, "POST", "/api/v1/plan/events", map[string]any{"calendarId": calID, "title": "x",
		"startDt": iso(tomorrow.Add(2 * time.Hour)), "endDt": iso(tomorrow.Add(time.Hour))}, 400, "PLAN015")
	c.code(owner, "POST", "/api/v1/plan/events", map[string]any{"calendarId": calID, "title": "x",
		"startDt": iso(tomorrow), "endDt": iso(tomorrow), "assigneeUserIds": []string{outsider.ID}}, 400, "PLAN012")
	ev := data(c.call(owner, "POST", "/api/v1/plan/events", map[string]any{"calendarId": calID, "title": "장보기",
		"startDt": iso(tomorrow.Add(9 * time.Hour)), "endDt": strings.TrimSuffix(iso(tomorrow.Add(10*time.Hour)), ":00"),
		"assigneeUserIds": []string{member.ID, member.ID, " "}}, 200))
	evID := ev["id"].(string)
	if ev["virtual"] != false || has(ev, "status") || ev["creator"] != owner.ID || ev["allDayYn"] != "N" ||
		ev["startDt"] != iso(tomorrow.Add(9*time.Hour)) || len(ev["assignees"].([]any)) != 1 {
		t.Fatalf("event %v", ev)
	}
	if a := ev["assignees"].([]any)[0].(map[string]any); a["nickname"] != "둘째" {
		t.Fatalf("assignee %v", a)
	}
	waitFor(t, func() bool { return pushes.count(member.ID) == 1 }, "the member is pushed the new event after the commit")
	if pushes.count(owner.ID) != 0 {
		t.Fatal("the author is not notified")
	}
	c.code(outsider, "GET", "/api/v1/plan/events/"+evID, nil, 403, "PLAN002")
	/* The event status is gone. A screen from before still sends it, with any value: it is
	   ignored, not refused, and the rest of the request is applied. */
	c.call(owner, "PUT", "/api/v1/plan/events/"+evID, map[string]any{"status": "LATER"}, 200)
	moved := data(c.call(owner, "PUT", "/api/v1/plan/events/"+evID, map[string]any{"status": "IN_PROGRESS", "assigneeUserIds": []string{}}, 200))
	if has(moved, "status") || len(moved["assignees"].([]any)) != 0 || moved["title"] != "장보기" {
		t.Fatalf("moved %v", moved)
	}
	if got := data(c.call(owner, "GET", "/api/v1/plan/events/"+evID, nil, 200)); has(got, "status") || got["title"] != "장보기" {
		t.Fatalf("read back %v", got)
	}

	/* A weekly rule from tomorrow: virtual occurrences, copy on write, exclusions. */
	rule := data(c.call(owner, "POST", "/api/v1/plan/events/recurrence-rules", map[string]any{"calendarId": calID, "title": "운동",
		"startDt": iso(tomorrow.Add(7 * time.Hour)), "endDt": iso(tomorrow.Add(8 * time.Hour)), "recurrenceType": "WEEKLY",
		"assigneeUserIds": []string{member.ID}}, 200))
	ruleID := rule["id"].(string)
	wantWeekday := fmt.Sprint(int(tomorrow.Weekday()))
	if rule["weekdays"] != wantWeekday || rule["calendarName"] != nil || rule["recurrenceType"] != "WEEKLY" {
		t.Fatalf("rule %v", rule)
	}
	c.code(owner, "POST", "/api/v1/plan/events/recurrence-rules", map[string]any{"calendarId": calID, "title": "x",
		"startDt": iso(tomorrow), "endDt": iso(tomorrow), "recurrenceType": "DAILY"}, 400, "PLAN016")
	c.code(owner, "POST", "/api/v1/plan/events/recurrence-rules", map[string]any{"calendarId": calID, "title": "x",
		"startDt": iso(tomorrow), "endDt": iso(tomorrow), "recurrenceType": "WEEKLY", "avoidWeekendYn": "Y"}, 400, "PLAN018")
	rules := list(c.call(member, "GET", "/api/v1/plan/events/recurrence-rules", nil, 200))
	if len(rules) != 1 || rules[0].(map[string]any)["calendarName"] != "우리집" {
		t.Fatalf("rules %v", rules)
	}

	from, to := iso(tomorrow.AddDate(0, 0, -1)), iso(tomorrow.AddDate(0, 0, 21))
	events := func(u authheader.User) []map[string]any {
		var out []map[string]any
		for _, x := range list(c.call(u, "GET", "/api/v1/plan/events?calendarId="+calID+"&from="+from+"&to="+to, nil, 200)) {
			out = append(out, x.(map[string]any))
		}
		return out
	}
	all := events(member)
	var virtual []map[string]any
	for _, x := range all {
		if x["virtual"] == true {
			virtual = append(virtual, x)
		}
	}
	if len(all) != 4 || len(virtual) != 3 {
		t.Fatalf("1 event + 3 weekly occurrences, got %v", all)
	}
	firstOcc := ruleID + "~" + jtime.FormatDate(tomorrow)
	if virtual[0]["id"] != firstOcc || virtual[0]["startDt"] != iso(tomorrow.Add(7*time.Hour)) || has(virtual[0], "status") ||
		virtual[0]["assignees"].([]any)[0].(map[string]any)["nickname"] != "둘째" {
		t.Fatalf("first occurrence %v", virtual[0])
	}
	for i := 1; i < len(all); i++ {
		if all[i-1]["startDt"].(string) > all[i]["startDt"].(string) {
			t.Fatalf("not ordered by start: %v", all)
		}
	}

	/* EventServiceTest: outsiders are refused before anything is stored; a virtual occurrence
	   with no row yet has no comments, and reading them stores nothing. The to-do routes are gone. */
	c.code(outsider, "PUT", "/api/v1/plan/events/"+firstOcc, map[string]any{"title": "x"}, 403, "PLAN002")
	c.code(outsider, "GET", "/api/v1/plan/events/"+firstOcc+"/comments", nil, 403, "PLAN002")
	if got := list(c.call(member, "GET", "/api/v1/plan/events/"+firstOcc+"/comments", nil, 200)); len(got) != 0 {
		t.Fatalf("comments of a virtual occurrence %v", got)
	}
	c.code(member, "GET", "/api/v1/plan/events/"+firstOcc+"/todos", nil, 404, "COMMON404")
	c.code(member, "POST", "/api/v1/plan/events/"+evID+"/todos", map[string]any{"content": "물"}, 404, "COMMON404")
	countRows := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := countRows(`SELECT count(*) FROM pl_events WHERE recurrence_rule_id = $1`, ruleID); n != 0 {
		t.Fatalf("reads stored %d occurrences", n)
	}

	/* Commenting stores the occurrence (with the rule's assignees) once. */
	cm := data(c.call(member, "POST", "/api/v1/plan/events/"+firstOcc+"/comments", map[string]any{"content": "몇 시?"}, 200))
	storedID := cm["eventId"].(string)
	if storedID == firstOcc || cm["creator"] != member.ID {
		t.Fatalf("comment %v", cm)
	}
	c.call(owner, "POST", "/api/v1/plan/events/"+firstOcc+"/comments", map[string]any{"content": "7시"}, 200)
	if n := countRows(`SELECT count(*) FROM pl_events WHERE recurrence_rule_id = $1`, ruleID); n != 1 {
		t.Fatalf("stored occurrences %d", n)
	}
	stored := data(c.call(owner, "GET", "/api/v1/plan/events/"+storedID, nil, 200))
	if stored["recurrenceRuleId"] != ruleID || len(stored["assignees"].([]any)) != 1 {
		t.Fatalf("stored occurrence %v", stored)
	}
	again := events(member)
	if len(again) != 4 {
		t.Fatalf("the stored occurrence replaces the virtual one: %v", again)
	}
	c.code(owner, "DELETE", "/api/v1/plan/events/"+storedID+"/comments/"+cm["id"].(string), nil, 403, "PLAN023")
	c.code(member, "DELETE", "/api/v1/plan/events/"+storedID+"/comments/nope", nil, 404, "PLAN022")
	c.call(member, "DELETE", "/api/v1/plan/events/"+storedID+"/comments/"+cm["id"].(string), nil, 200)

	/* CommentServiceLimitTest: the latest 100, oldest first. */
	base := time.Now().UTC().Add(-time.Hour)
	for i := 0; i < 105; i++ {
		if _, err := pool.Exec(ctx, `INSERT INTO pl_event_comments (id, event_id, content, creator, create_dt) VALUES ($1, $2, $3, $4, $5)`,
			fmt.Sprintf("01itcmt%019d", i), evID, fmt.Sprintf("c%03d", i), owner.ID, base.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	comments := list(c.call(owner, "GET", "/api/v1/plan/events/"+evID+"/comments", nil, 200))
	if len(comments) != 100 || comments[0].(map[string]any)["content"] != "c005" || comments[99].(map[string]any)["content"] != "c104" {
		t.Fatalf("comments %d, first %v", len(comments), comments[0])
	}

	/* Editing the second occurrence stores it too, with the rule's assignee. */
	secondOcc := ruleID + "~" + jtime.FormatDate(tomorrow.AddDate(0, 0, 7))
	edited := data(c.call(owner, "PUT", "/api/v1/plan/events/"+secondOcc, map[string]any{"title": "운동(실내)", "status": "DONE"}, 200))
	if edited["id"] == secondOcc || edited["virtual"] != false || edited["title"] != "운동(실내)" || has(edited, "status") ||
		len(edited["assignees"].([]any)) != 1 {
		t.Fatalf("edited occurrence %v", edited)
	}
	if n := countRows(`SELECT count(*) FROM pl_events WHERE recurrence_rule_id = $1`, ruleID); n != 2 {
		t.Fatalf("stored occurrences %d", n)
	}

	/* Deleting the third occurrence (still virtual) excludes it; deleting the stored first one
	   excludes its date too, so the virtual default does not come back. */
	thirdOcc := ruleID + "~" + jtime.FormatDate(tomorrow.AddDate(0, 0, 14))
	c.call(member, "DELETE", "/api/v1/plan/events/"+thirdOcc, nil, 200)
	c.call(member, "DELETE", "/api/v1/plan/events/"+storedID, nil, 200)
	left := events(owner)
	if len(left) != 2 {
		t.Fatalf("after deleting two occurrences: %v", left)
	}
	c.code(owner, "GET", "/api/v1/plan/events?from="+from+"&to="+iso(tomorrow.AddDate(0, 0, 400)), nil, 400, "PLAN044")
	c.code(owner, "GET", "/api/v1/plan/events?from="+from, nil, 400, "COMMON400")

	/* CalendarServiceRemoveMemberTest: leaving drops the member's assignments; the owner cannot leave. */
	c.call(owner, "PUT", "/api/v1/plan/events/"+evID, map[string]any{"assigneeUserIds": []string{member.ID}}, 200)
	c.code(owner, "DELETE", "/api/v1/plan/calendars/"+calID+"/members/"+owner.ID, nil, 400, "PLAN007")
	c.code(member, "DELETE", "/api/v1/plan/calendars/"+calID+"/members/"+owner.ID, nil, 403, "PLAN003")
	c.call(member, "DELETE", "/api/v1/plan/calendars/"+calID+"/members/"+member.ID, nil, 200)
	if n := countRows(`SELECT (SELECT count(*) FROM pl_event_assignees WHERE user_id = $1) + (SELECT count(*) FROM pl_recurrence_rule_assignees WHERE user_id = $1)`, member.ID); n != 0 {
		t.Fatalf("assignments left after leaving: %d", n)
	}
	c.code(member, "GET", "/api/v1/plan/events/"+evID, nil, 403, "PLAN002")
	c.call(member, "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": cal["inviteCode"]}, 200)

	/* Settings */
	def := data(c.call(owner, "GET", "/api/v1/plan/settings", nil, 200))
	if def["notificationTime"] != "09:00:00" || has(def, "dueDateNotificationYn") || def["defaultCycleLength"] != nil {
		t.Fatalf("defaults %v", def)
	}
	bad := c.code(owner, "PUT", "/api/v1/plan/settings", map[string]any{"defaultCycleLength": 70}, 400, "PLAN041")
	if bad["detail"] != "주기 길이는 15~60일 사이로 입력해주세요." {
		t.Fatalf("detail %v", bad["detail"])
	}
	/* A screen from before still sends the due-date switch: ignored, the rest is saved. */
	saved := data(c.call(member, "PUT", "/api/v1/plan/settings", map[string]any{"showHolidaysYn": "N", "notificationTime": "07:30", "historyCycleCount": 3,
		"dueDateNotificationYn": "N"}, 200))
	if saved["showHolidaysYn"] != "N" || saved["showPeriodYn"] != "Y" || saved["notificationTime"] != "07:30:00" || saved["historyCycleCount"] != float64(3) ||
		has(saved, "dueDateNotificationYn") {
		t.Fatalf("saved %v", saved)
	}
	if got := data(c.call(member, "GET", "/api/v1/plan/settings", nil, 200)); got["notificationTime"] != "07:30:00" || has(got, "dueDateNotificationYn") {
		t.Fatalf("read back %v", got)
	}

	/* Period records, predictions and a share link. */
	c.code(owner, "POST", "/api/v1/plan/period/markers", map[string]any{"date": "2026-09-26", "type": "MIDDLE"}, 400, "PLAN031")
	c.code(owner, "POST", "/api/v1/plan/period/markers", map[string]any{"type": "START"}, 400, "PLAN026")
	for _, m := range [][2]string{{"2026-08-29", "START"}, {"2026-09-02", "END"}, {"2026-09-26", "START"}, {"2026-09-30", "END"}} {
		c.call(owner, "POST", "/api/v1/plan/period/markers", map[string]any{"date": m[0], "type": m[1]}, 200)
	}
	dup := c.code(owner, "POST", "/api/v1/plan/period/markers", map[string]any{"date": "2026-09-26", "type": "START"}, 409, "PLAN027")
	if dup["detail"] != "이미 2026-09-26에 같은 종류(시작) 기록이 있어요." {
		t.Fatalf("detail %v", dup["detail"])
	}
	markers := list(c.call(owner, "GET", "/api/v1/plan/period/markers", nil, 200))
	if len(markers) != 4 {
		t.Fatalf("markers %v", markers)
	}
	markerID := markers[0].(map[string]any)["id"].(string)
	c.code(member, "DELETE", "/api/v1/plan/period/markers/"+markerID, nil, 403, "PLAN030")
	days := list(c.call(owner, "GET", "/api/v1/plan/period/predictions?from=2026-10-01&to=2026-10-31", nil, 200))
	predicted := 0
	for _, d := range days {
		if x := d.(map[string]any); x["type"] == "PERIOD" && x["predicted"] == true {
			predicted++
			if x["date"] == "2026-10-24" && x["markerId"] != nil {
				t.Fatalf("predicted day with a marker %v", x)
			}
		}
	}
	if predicted != 5 {
		t.Fatalf("predicted period days %d in %v", predicted, days)
	}
	share := data(c.call(owner, "POST", "/api/v1/plan/period/shares", nil, 200))
	if share["status"] != "PENDING" || len(share["inviteCode"].(string)) != 8 {
		t.Fatalf("share %v", share)
	}
	c.code(owner, "POST", "/api/v1/plan/period/shares/redeem", map[string]any{"inviteCode": share["inviteCode"]}, 400, "PLAN034")
	c.code(member, "POST", "/api/v1/plan/period/shares/redeem", map[string]any{"inviteCode": " "}, 400, "PLAN032")
	active := data(c.call(member, "POST", "/api/v1/plan/period/shares/redeem", map[string]any{"inviteCode": strings.ToLower(share["inviteCode"].(string))}, 200))
	if active["status"] != "ACTIVE" || active["inviteCode"] != nil || active["viewerDisplayName"] != "멤버 0000" {
		t.Fatalf("active %v", active)
	}
	c.code(owner, "PUT", "/api/v1/plan/period/shares/"+share["id"].(string)+"/label", map[string]any{"label": strings.Repeat("a", 51)}, 400, "PLAN040")
	c.call(owner, "PUT", "/api/v1/plan/period/shares/"+share["id"].(string)+"/label", map[string]any{"label": "언니"}, 200)
	shared := list(c.call(member, "GET", "/api/v1/plan/period/shared?from=2026-09-01&to=2026-11-30", nil, 200))
	if len(shared) != 3 || shared[0].(map[string]any)["nickname"] != "언니" || shared[2].(map[string]any)["predicted"] != true {
		t.Fatalf("shared %v", shared)
	}

	/* Holidays and a rule that avoids them. */
	monday := tomorrow.AddDate(0, 0, (8-int(tomorrow.Weekday()))%7)
	if _, err := pool.Exec(ctx, `INSERT INTO pl_holidays (id, locdate, date_name, source_type, is_holiday, use_yn) VALUES ('01ithol0000000000000000000', $1, '임시공휴일', 'REST_DE', 'Y', 'Y')`, monday); err != nil {
		t.Fatal(err)
	}
	hol := list(c.call(owner, "GET", "/api/v1/plan/holidays?from="+jtime.FormatDate(monday)+"&to="+jtime.FormatDate(monday), nil, 200))
	if len(hol) != 1 || hol[0].(map[string]any)["locdate"] != jtime.FormatDate(monday) {
		t.Fatalf("holidays %v", hol)
	}
	avoid := data(c.call(owner, "POST", "/api/v1/plan/events/recurrence-rules", map[string]any{"calendarId": calID, "title": "월급",
		"startDt": iso(monday.Add(10 * time.Hour)), "endDt": iso(monday.Add(11 * time.Hour)), "recurrenceType": "MONTHLY",
		"recurrenceUntil": jtime.FormatDate(monday), "avoidHolidayYn": "Y", "adjustDirection": "AFTER"}, 200))
	found := 0
	for _, x := range events(owner) {
		if x["recurrenceRuleId"] == avoid["id"] {
			found++
			if x["startDt"] != iso(monday.AddDate(0, 0, 1).Add(10*time.Hour)) {
				t.Fatalf("holiday not avoided: %v", x)
			}
		}
	}
	if found != 1 {
		t.Fatalf("avoiding rule occurrences %d", found)
	}

	/* Notifications: the member heard about the event and both rules. */
	notes := list(c.call(member, "GET", "/api/v1/plan/notifications", nil, 200))
	if len(notes) != 3 || notes[0].(map[string]any)["title"] != "새 일정 등록" {
		t.Fatalf("notifications %v", notes)
	}
	if got := data(c.call(member, "GET", "/api/v1/plan/notifications/unread-count", nil, 200))["count"]; got != float64(3) {
		t.Fatalf("unread %v", got)
	}
	c.code(owner, "PUT", "/api/v1/plan/notifications/"+notes[0].(map[string]any)["id"].(string)+"/read", nil, 404, "PLAN025")
	c.call(member, "PUT", "/api/v1/plan/notifications/read-all", nil, 200)
	if got := data(c.call(member, "GET", "/api/v1/plan/notifications/unread-count", nil, 200))["count"]; got != float64(0) {
		t.Fatalf("unread after read-all %v", got)
	}

	/* Push subscriptions (sending is off without VAPID keys). */
	if got := data(c.call(owner, "GET", "/api/v1/plan/push/public-key", nil, 200)); got["publicKey"] != "" {
		t.Fatalf("public key %v", got)
	}
	sub := browserSubscription(t)
	p256dh := sub["p256dh"].(string)
	c.call(owner, "POST", "/api/v1/plan/push/subscribe", sub, 200)
	c.call(owner, "POST", "/api/v1/plan/push/subscribe", sub, 200)
	if subs := list(c.call(owner, "GET", "/api/v1/plan/push/subscriptions", nil, 200)); len(subs) != 1 || subs[0].(map[string]any)["p256dhLen"] != float64(len(p256dh)) {
		t.Fatalf("subscriptions %v", subs)
	}
	/* A user keeps 20 subscriptions: registering again counts as recent, the least recent goes. */
	refreshed := sub["endpoint"]
	subscribe := func(endpoint any) {
		sub["endpoint"] = endpoint
		c.call(owner, "POST", "/api/v1/plan/push/subscribe", sub, 200)
	}
	device := func(i int) string { return fmt.Sprintf("https://web.push.apple.com/device-%d", i) }
	for i := 1; i <= 19; i++ {
		subscribe(device(i))
	}
	subscribe(refreshed)
	subscribe(device(20))
	kept := map[any]bool{}
	for _, x := range list(c.call(owner, "GET", "/api/v1/plan/push/subscriptions", nil, 200)) {
		kept[x.(map[string]any)["endpoint"]] = true
	}
	if len(kept) != 20 || kept[device(1)] || !kept[refreshed] || !kept[device(2)] || !kept[device(20)] {
		t.Fatalf("kept subscriptions %v", kept)
	}
	sub["endpoint"] = "https://push.example.com/abc"
	c.code(owner, "POST", "/api/v1/plan/push/subscribe", sub, 400, "COMMON400")

	/* Reminders: an event starting tomorrow (Korean date) reaches the calendar members inside
	   their own window, once. The member's window is 07:30, the owner's the default 09:00. */
	kstNow := time.Now().In(reminder.KST)
	startDay := jtime.Day(kstNow.Year(), kstNow.Month(), kstNow.Day()).AddDate(0, 0, 1)
	if _, err := pool.Exec(ctx, `UPDATE pl_events SET start_dt = $2, end_dt = $3 WHERE id = $1`, evID, startDay.Add(10*time.Hour), startDay.Add(11*time.Hour)); err != nil {
		t.Fatal(err)
	}
	at732 := func() time.Time {
		return time.Date(kstNow.Year(), kstNow.Month(), kstNow.Day(), 7, 32, 0, 0, reminder.KST)
	}
	sched := reminder.New(services.Notification.Reminders(), at732)
	for i, want := range []int{1, 0} {
		sent, err := sched.TomorrowEvents(ctx)
		if err != nil || sent != want {
			t.Fatalf("round %d: sent %d err %v", i, sent, err)
		}
	}
	if n := countRows(`SELECT count(*) FROM pl_notifications WHERE user_id = $1 AND title = '내일 일정' AND body = '내일 일정: 장보기' AND event_id = $2`, member.ID, evID); n != 1 {
		t.Fatalf("tomorrow notifications of the member: %d", n)
	}
	if n := countRows(`SELECT count(*) FROM pl_notifications WHERE user_id = $1 AND title = '내일 일정'`, owner.ID); n != 0 {
		t.Fatalf("the owner's window is not open, got %d", n)
	}
	if n := countRows(`SELECT count(*) FROM pl_event_notification_logs WHERE event_id = $1 AND user_id = $2`, evID, member.ID); n != 1 {
		t.Fatalf("sent records %d", n)
	}
	if first := list(c.call(member, "GET", "/api/v1/plan/notifications", nil, 200))[0].(map[string]any); first["title"] != "내일 일정" {
		t.Fatalf("newest notification %v", first)
	}

	/* Deleting a whole rule removes its stored occurrence (the edited second one) without error. */
	c.call(owner, "DELETE", "/api/v1/plan/events/recurrence-rules/"+ruleID, nil, 200)
	if n := countRows(`SELECT count(*) FROM pl_events WHERE recurrence_rule_id = $1`, ruleID); n != 0 {
		t.Fatalf("occurrences left after deleting the rule: %d", n)
	}
	c.code(owner, "DELETE", "/api/v1/plan/events/recurrence-rules/"+ruleID, nil, 404, "PLAN010")

	/* CalendarServiceReleaseTest and the withdrawal cleanup: the shared calendar goes to the
	   member, the owner's solo calendar is deleted, personal data is gone, twice is harmless. */
	solo := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "혼자"}, 200))
	if solo["color"] != "#3172E0" {
		t.Fatalf("default color %v", solo)
	}
	c.call(owner, "POST", "/api/v1/plan/events", map[string]any{"calendarId": solo["id"], "title": "혼자 일정", "startDt": iso(tomorrow), "endDt": iso(tomorrow)}, 200)
	for i := 0; i < 2; i++ {
		if err := services.Cleanup.RemoveUser(ctx, owner.ID); err != nil {
			t.Fatal(err)
		}
	}
	moved2 := data(c.call(member, "GET", "/api/v1/plan/calendars/"+calID, nil, 200))
	if moved2["ownerId"] != member.ID || moved2["myRole"] != "OWNER" || len(moved2["members"].([]any)) != 1 {
		t.Fatalf("shared calendar after the owner left: %v", moved2)
	}
	if n := countRows(`SELECT count(*) FROM pl_calendars WHERE id = $1`, solo["id"]); n != 0 {
		t.Fatal("the solo calendar must be deleted")
	}
	if n := countRows(`SELECT count(*) FROM pl_events WHERE id = $1`, evID); n != 1 {
		t.Fatal("events in the shared calendar stay")
	}
	for _, q := range []string{
		`SELECT count(*) FROM pl_service_member WHERE user_id = $1`,
		`SELECT count(*) FROM pl_period_markers WHERE user_id = $1`,
		`SELECT count(*) FROM pl_period_shares WHERE owner_id = $1 OR viewer_id = $1`,
		`SELECT count(*) FROM pl_push_subscriptions WHERE user_id = $1`,
		`SELECT count(*) FROM pl_calendar_members WHERE user_id = $1`,
	} {
		if n := countRows(q, owner.ID); n != 0 {
			t.Fatalf("%s = %d after withdrawal", q, n)
		}
	}
	/* Deleting a calendar removes its events, comments and rules without error. */
	c.call(member, "DELETE", "/api/v1/plan/calendars/"+calID, nil, 200)
	if n := countRows(`SELECT (SELECT count(*) FROM pl_events WHERE calendar_id = $1) + (SELECT count(*) FROM pl_recurrence_rules WHERE calendar_id = $1)
		+ (SELECT count(*) FROM pl_event_comments WHERE event_id = $2)`, calID, evID); n != 0 {
		t.Fatalf("rows left after deleting the calendar: %d", n)
	}
	c.call(member, "DELETE", "/api/v1/plan/membership/withdraw", nil, 200)
	c.call(member, "DELETE", "/api/v1/plan/membership/withdraw", nil, 404)
}

/* browserSubscription is the push subscription of a new browser. */
func browserSubscription(t *testing.T) map[string]any {
	t.Helper()
	browser, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"endpoint": "https://fcm.googleapis.com/fcm/send/abc",
		"p256dh": base64.RawURLEncoding.EncodeToString(browser.PublicKey().Bytes()),
		"auth":   base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 16))}
}

/* upload sends data as the multipart part "file", the way a browser form does. */
func (c client) upload(u authheader.User, method, path string, data []byte, want int) map[string]any {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if data != nil {
		fw, _ := mw.CreateFormFile("file", "photo")
		_, _ = fw.Write(data)
	}
	_ = mw.Close()
	return c.form(u, method, path, mw.FormDataContentType(), &body, want)
}

/* form sends a multipart body and returns the JSON answer. */
func (c client) form(u authheader.User, method, path, contentType string, body io.Reader, want int) map[string]any {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.url+path, body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set(authheader.HeaderUserID, u.ID)
	req.Header.Set(authheader.HeaderUserRole, u.Role)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		c.t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

/* raw GETs a path and returns the response with its body read. */
func (c client) raw(u authheader.User, path string) (*http.Response, []byte) {
	c.t.Helper()
	req, _ := http.NewRequest("GET", c.url+path, nil)
	req.Header.Set(authheader.HeaderUserID, u.ID)
	req.Header.Set(authheader.HeaderUserRole, u.Role)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, body
}

func testImage(format string, w, h int) []byte {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range m.Pix {
		m.Pix[i] = uint8(i)
	}
	var b bytes.Buffer
	if format == "png" {
		_ = png.Encode(&b, m)
	} else {
		_ = jpeg.Encode(&b, m, nil)
	}
	return b.Bytes()
}

// TestIntegrationDayPhotos covers the day photos: members share every photo of the calendar,
// the cover rules, the history rows, serving the files, and removing rows and files with the
// calendar (by its owner and by the withdrawal cleanup).
func TestIntegrationDayPhotos(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_photos")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	services := Build(pool, platform.Config{StorageLocalDir: dir})
	srv := httptest.NewServer(Router(services, guard))
	defer srv.Close()
	c := client{t: t, url: srv.URL}
	countRows := func(q string, args ...any) int {
		var n int
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	owner := authheader.User{ID: "01itphow000000000000000000", Role: authheader.RoleUser}
	member := authheader.User{ID: "01itphmb000000000000000000", Role: authheader.RoleUser}
	outsider := authheader.User{ID: "01itphot000000000000000000", Role: authheader.RoleUser}
	for _, u := range []authheader.User{owner, member, outsider} {
		c.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
	}
	cal := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "사진", "color": "#4f46e5"}, 200))
	calID := cal["id"].(string)
	c.call(member, "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": cal["inviteCode"]}, 200)
	base := "/api/v1/plan/calendars/" + calID
	day := base + "/days/2026-12-14"

	/* Validation and access */
	if got := c.upload(outsider, "POST", day+"/photos", testImage("png", 8, 8), 403); got["code"] != "PLAN002" {
		t.Fatalf("outsider upload: %v", got)
	}
	if got := c.upload(owner, "POST", day+"/photos", []byte("GIF89a\x01\x00\x01\x00"), 400); got["code"] != "PLAN048" {
		t.Fatalf("gif: %v", got)
	}
	if got := c.upload(owner, "POST", day+"/photos", nil, 400); got["code"] != "PLAN046" {
		t.Fatalf("no file: %v", got)
	}
	c.code(owner, "GET", base+"/days/2026-13-01/photos", nil, 400, "COMMON400")

	/* The first photo is the cover, the second is not. */
	p1 := data(c.upload(owner, "POST", day+"/photos", testImage("png", 800, 600), 200))
	p2 := data(c.upload(member, "POST", day+"/photos", testImage("jpeg", 300, 500), 200))
	if p1["coverYn"] != "Y" || p2["coverYn"] != "N" || p1["contentType"] != "image/png" || p1["width"] != float64(800) || p1["date"] != "2026-12-14" {
		t.Fatalf("uploaded %v / %v", p1, p2)
	}
	if p2["uploaderId"] != member.ID || p1["thumbnailUrl"] != base+"/photos/"+p1["id"].(string)+"/thumbnail?v=1" {
		t.Fatalf("uploader and urls %v", p2)
	}
	photos := list(c.call(member, "GET", day+"/photos", nil, 200))
	if len(photos) != 2 || photos[0].(map[string]any)["id"] != p1["id"] {
		t.Fatalf("photos %v", photos)
	}
	c.code(outsider, "GET", day+"/photos", nil, 403, "PLAN002")

	/* Files are served to members only, with cache headers by version. */
	resp, body := c.raw(member, p1["thumbnailUrl"].(string))
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/jpeg" || resp.Header.Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Fatalf("thumbnail %d %v", resp.StatusCode, resp.Header)
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(body)); err != nil || cfg.Width != 400 || cfg.Height != 300 {
		t.Fatalf("thumbnail size %v %v", cfg, err)
	}
	resp, _ = c.raw(owner, p1["imageUrl"].(string))
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("original %d %v", resp.StatusCode, resp.Header)
	}
	if resp, _ = c.raw(outsider, p1["imageUrl"].(string)); resp.StatusCode != 403 {
		t.Fatalf("outsider got the file: %d", resp.StatusCode)
	}

	/* Month view */
	covers := list(c.call(member, "GET", base+"/photo-covers?from=2026-12-01&to=2026-12-31", nil, 200))
	if len(covers) != 1 {
		t.Fatalf("covers %v", covers)
	}
	cv := covers[0].(map[string]any)
	if cv["date"] != "2026-12-14" || cv["photoCount"] != float64(2) || cv["coverPhotoId"] != p1["id"] || cv["coverThumbnailUrl"] != p1["thumbnailUrl"] {
		t.Fatalf("cover %v", cv)
	}
	c.code(member, "GET", base+"/photo-covers?from=2026-01-01&to=2027-12-31", nil, 400, "PLAN044")
	c.code(member, "GET", base+"/photo-covers?from=2026-12-31&to=2026-12-01", nil, 400, "PLAN043")

	/* Any member moves the cover; a photo of another day is PLAN045. */
	moved := list(c.call(member, "PUT", day+"/cover", map[string]any{"photoId": p2["id"]}, 200))
	if moved[0].(map[string]any)["coverYn"] != "N" || moved[1].(map[string]any)["coverYn"] != "Y" {
		t.Fatalf("cover moved %v", moved)
	}
	c.code(member, "PUT", base+"/days/2026-12-15/cover", map[string]any{"photoId": p2["id"]}, 404, "PLAN045")

	/* Replace: new version, new URL, the old version's files are gone. */
	oldFile := filepath.Join(dir, "plan", "day-photos", calID, "2026-12-14", p1["id"].(string), "v1", "original")
	if _, err := os.Stat(oldFile); err != nil {
		t.Fatalf("stored file: %v", err)
	}
	r1 := data(c.upload(member, "PUT", base+"/photos/"+p1["id"].(string), testImage("jpeg", 200, 100), 200))
	if r1["contentType"] != "image/jpeg" || r1["imageUrl"] != base+"/photos/"+p1["id"].(string)+"/original?v=2" || r1["coverYn"] != "N" {
		t.Fatalf("replaced %v", r1)
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("old version file left: %v", err)
	}
	if resp, _ = c.raw(owner, p1["imageUrl"].(string)); resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("stale URL %d %v", resp.StatusCode, resp.Header)
	}
	c.upload(member, "PUT", base+"/photos/nope", testImage("png", 4, 4), 404)

	/* Deleting the cover hands it to the oldest photo left. */
	c.call(owner, "DELETE", base+"/photos/"+p2["id"].(string), nil, 200)
	c.code(owner, "DELETE", base+"/photos/"+p2["id"].(string), nil, 404, "PLAN045")
	left := list(c.call(owner, "GET", day+"/photos", nil, 200))
	if len(left) != 1 || left[0].(map[string]any)["coverYn"] != "Y" {
		t.Fatalf("after deleting the cover %v", left)
	}

	/* History, newest first, with names from the code table. */
	history := list(c.call(member, "GET", day+"/photo-logs", nil, 200))
	var actions []string
	for _, h := range history {
		actions = append(actions, h.(map[string]any)["action"].(string))
	}
	if strings.Join(actions, ",") != "COVER,DELETE,REPLACE,COVER,UPLOAD,UPLOAD" {
		t.Fatalf("history %v", actions)
	}
	if h := history[1].(map[string]any); h["actionName"] != "사진 삭제" || h["actorId"] != owner.ID || h["photoId"] != p2["id"] {
		t.Fatalf("delete log %v", h)
	}

	/* The last photo goes: no cover, no month entry. */
	c.call(member, "DELETE", base+"/photos/"+p1["id"].(string), nil, 200)
	if got := list(c.call(member, "GET", base+"/photo-covers?from=2026-12-01&to=2026-12-31", nil, 200)); len(got) != 0 {
		t.Fatalf("covers after all deleted %v", got)
	}

	/* Deleting the calendar removes its photo rows, history and files. */
	data(c.upload(member, "POST", day+"/photos", testImage("png", 4, 4), 200))
	c.call(owner, "DELETE", base, nil, 200)
	if n := countRows(`SELECT count(*) FROM pl_day_photos WHERE calendar_id = $1`, calID) + countRows(`SELECT count(*) FROM pl_day_photo_logs WHERE calendar_id = $1`, calID); n != 0 {
		t.Fatalf("rows left after calendar delete: %d", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "plan", "day-photos", calID)); !os.IsNotExist(err) {
		t.Fatalf("files left after calendar delete: %v", err)
	}

	/* Withdrawal: a lone calendar is deleted with its files; a shared one keeps the photos. */
	solo := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "혼자"}, 200))["id"].(string)
	c.upload(owner, "POST", "/api/v1/plan/calendars/"+solo+"/days/2026-12-20/photos", testImage("png", 4, 4), 200)
	shared := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "같이"}, 200))
	c.call(member, "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": shared["inviteCode"]}, 200)
	kept := data(c.upload(owner, "POST", "/api/v1/plan/calendars/"+shared["id"].(string)+"/days/2026-12-20/photos", testImage("png", 4, 4), 200))
	if err := services.Cleanup.RemoveUser(ctx, owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "plan", "day-photos", solo)); !os.IsNotExist(err) {
		t.Fatalf("lone calendar files left: %v", err)
	}
	still := list(c.call(member, "GET", "/api/v1/plan/calendars/"+shared["id"].(string)+"/days/2026-12-20/photos", nil, 200))
	if len(still) != 1 || still[0].(map[string]any)["uploaderId"] != owner.ID {
		t.Fatalf("shared photos after withdrawal %v", still)
	}
	if resp, _ = c.raw(member, kept["thumbnailUrl"].(string)); resp.StatusCode != 200 {
		t.Fatalf("shared photo file after withdrawal: %d", resp.StatusCode)
	}
}

// TestIntegrationPhotoAlbum covers the calendar-wide photo routes: paging without a gap or a
// repeat even when photos share a date and a moment, the month counts, access, and deleting
// several at once (all or none, history, files, and the next cover).
func TestIntegrationPhotoAlbum(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_album")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	srv := httptest.NewServer(Router(Build(pool, platform.Config{StorageLocalDir: dir}), guard))
	defer srv.Close()
	c := client{t: t, url: srv.URL}

	owner := authheader.User{ID: "01italow000000000000000000", Role: authheader.RoleUser}
	member := authheader.User{ID: "01italmb000000000000000000", Role: authheader.RoleUser}
	outsider := authheader.User{ID: "01italot000000000000000000", Role: authheader.RoleUser}
	for _, u := range []authheader.User{owner, member, outsider} {
		c.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
	}
	cal := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "앨범"}, 200))
	c.call(member, "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": cal["inviteCode"]}, 200)
	calID := cal["id"].(string)
	base := "/api/v1/plan/calendars/" + calID
	other := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "다른 앨범"}, 200))["id"].(string)

	if got := data(c.call(owner, "GET", base+"/photos", nil, 200)); len(got["photos"].([]any)) != 0 || got["nextCursor"] != nil {
		t.Fatalf("empty album %v", got)
	}
	if got := list(c.call(owner, "GET", base+"/photo-months", nil, 200)); len(got) != 0 {
		t.Fatalf("empty months %v", got)
	}

	upload := func(calendarID, date string) string {
		return data(c.upload(owner, "POST", "/api/v1/plan/calendars/"+calendarID+"/days/"+date+"/photos", testImage("png", 8, 6), 200))["id"].(string)
	}
	var want []string
	byDate := map[string][]string{}
	for _, date := range []string{"2026-11-30", "2026-12-14", "2026-12-15"} {
		for range 4 {
			id := upload(calID, date)
			byDate[date] = append(byDate[date], id)
			want = append([]string{id}, want...)
		}
	}
	foreign := upload(other, "2026-12-14")
	/* The four of 12-14 share one moment, so only the ID orders them; IDs grow with each upload. */
	if _, err := pool.Exec(ctx, `UPDATE pl_day_photos SET create_dt = timestamp '2026-12-20 01:02:03.456789' WHERE calendar_id = $1 AND photo_date = '2026-12-14'`, calID); err != nil {
		t.Fatal(err)
	}

	for _, limit := range []int{1, 3, 5, 12, 120} {
		var got []string
		cursor := ""
		for range want {
			page := data(c.call(member, "GET", fmt.Sprintf("%s/photos?limit=%d&cursor=%s", base, limit, cursor), nil, 200))
			for _, p := range page["photos"].([]any) {
				got = append(got, p.(map[string]any)["id"].(string))
			}
			next, more := page["nextCursor"].(string)
			if !more {
				break
			}
			cursor = next
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("limit %d: got %v, want %v", limit, got, want)
		}
	}
	first := data(c.call(member, "GET", base+"/photos", nil, 200))["photos"].([]any)[3].(map[string]any)
	if first["photoDate"] != "2026-12-15" || first["uploaderId"] != owner.ID || first["width"] != float64(8) || first["height"] != float64(6) ||
		first["imageVersion"] != float64(1) || first["coverYn"] != "Y" || first["createDt"] == nil {
		t.Fatalf("album photo %v", first)
	}
	months := list(c.call(member, "GET", base+"/photo-months", nil, 200))
	if len(months) != 2 || months[0].(map[string]any)["month"] != "2026-12" || months[0].(map[string]any)["count"] != float64(8) ||
		months[1].(map[string]any)["month"] != "2026-11" || months[1].(map[string]any)["count"] != float64(4) {
		t.Fatalf("months %v", months)
	}
	for _, q := range []string{"limit=0", "limit=121", "limit=x", "cursor=x"} {
		c.code(member, "GET", base+"/photos?"+q, nil, 400, "COMMON400")
	}

	/* Only members; a refused or partly wrong delete removes nothing. */
	d14, d15 := byDate["2026-12-14"], byDate["2026-12-15"]
	ids := func(v ...string) map[string]any { return map[string]any{"photoIds": v} }
	c.code(outsider, "GET", base+"/photos", nil, 403, "PLAN002")
	c.code(outsider, "GET", base+"/photo-months", nil, 403, "PLAN002")
	c.code(outsider, "DELETE", base+"/photos", ids(d14[0]), 403, "PLAN002")
	c.code(member, "DELETE", base+"/photos", ids(d14[0], foreign), 404, "PLAN045")
	c.code(member, "DELETE", base+"/photos", ids(), 400, "COMMON400")
	if got := data(c.call(member, "GET", base+"/photos", nil, 200))["photos"].([]any); len(got) != len(want) {
		t.Fatalf("photos after refused deletes: %d", len(got))
	}

	/* 12-14 loses its cover and the next oldest; 12-15 loses one that is not the cover; 11-30 is emptied. */
	gone := append([]string{d15[1], d14[1], d14[0], d14[0]}, byDate["2026-11-30"]...)
	c.call(member, "DELETE", base+"/photos", ids(gone...), 200)
	left := []string{d15[3], d15[2], d15[0], d14[3], d14[2]}
	covers := map[string]bool{d15[0]: true, d14[2]: true}
	photos := data(c.call(member, "GET", base+"/photos", nil, 200))["photos"].([]any)
	if len(photos) != len(left) {
		t.Fatalf("left %v", photos)
	}
	for i, p := range photos {
		m := p.(map[string]any)
		if m["id"] != left[i] || (m["coverYn"] == "Y") != covers[left[i]] {
			t.Fatalf("photo %d = %v, want %s cover %v", i, m, left[i], covers[left[i]])
		}
	}
	history := func(date string) string {
		var out []string
		for _, h := range list(c.call(member, "GET", base+"/days/"+date+"/photo-logs", nil, 200)) {
			m := h.(map[string]any)
			if m["action"] != "UPLOAD" {
				out = append(out, m["action"].(string)+":"+m["photoId"].(string)+":"+m["actorId"].(string))
			}
		}
		return strings.Join(out, ",")
	}
	if got, want := history("2026-12-14"), "COVER:"+d14[2]+":"+member.ID+",DELETE:"+d14[1]+":"+member.ID+",DELETE:"+d14[0]+":"+member.ID; got != want {
		t.Fatalf("history of 12-14: %s, want %s", got, want)
	}
	if got, want := history("2026-12-15"), "DELETE:"+d15[1]+":"+member.ID; got != want {
		t.Fatalf("history of 12-15: %s, want %s", got, want)
	}
	if got := strings.Count(history("2026-11-30"), "DELETE:"); got != 4 || strings.Contains(history("2026-11-30"), "COVER:") {
		t.Fatalf("history of 11-30: %s", history("2026-11-30"))
	}
	folder := func(date, id string) string { return filepath.Join(dir, "plan", "day-photos", calID, date, id) }
	if _, err := os.Stat(folder("2026-12-14", d14[0])); !os.IsNotExist(err) {
		t.Fatalf("files of a deleted photo: %v", err)
	}
	if _, err := os.Stat(folder("2026-12-14", d14[2])); err != nil {
		t.Fatalf("files of a kept photo: %v", err)
	}
}

// TestIntegrationMalformedIDs sends IDs Postgres would fail on: each answers exactly like an ID
// that does not exist, to a member and to an outsider.
func TestIntegrationMalformedIDs(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_ids")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Router(Build(pool, platform.Config{StorageLocalDir: t.TempDir()}), guard))
	defer srv.Close()
	c := client{t: t, url: srv.URL}
	owner := authheader.User{ID: "01itidow000000000000000000", Role: authheader.RoleUser}
	outsider := authheader.User{ID: "01itidot000000000000000000", Role: authheader.RoleUser}
	for _, u := range []authheader.User{owner, outsider} {
		c.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
	}
	const (
		calendars = "/api/v1/plan/calendars/"
		events    = "/api/v1/plan/events/"
		day       = "/days/2026-12-14"
	)
	calID := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "아이디"}, 200))["id"].(string)
	at := map[string]any{"startDt": "2026-12-14T09:00:00", "endDt": "2026-12-14T10:00:00", "title": "x"}
	evID := data(c.call(owner, "POST", "/api/v1/plan/events", map[string]any{"calendarId": calID, "title": "x",
		"startDt": at["startDt"], "endDt": at["endDt"]}, 200))["id"].(string)

	for _, id := range []string{"01missing00000000000000000", "%00", "a%00b", "%FF", "%0A", strings.Repeat("0", 300)} {
		c.code(owner, "GET", calendars+id, nil, 404, "PLAN001")
		c.code(owner, "DELETE", calendars+id, nil, 404, "PLAN001")
		c.code(owner, "DELETE", calendars+calID+"/members/"+id, nil, 404, "PLAN006")
		c.code(owner, "GET", calendars+id+"/photos", nil, 403, "PLAN002")
		c.code(owner, "GET", calendars+id+"/photo-months", nil, 403, "PLAN002")
		c.code(owner, "GET", calendars+id+day+"/photos", nil, 403, "PLAN002")
		c.code(owner, "DELETE", calendars+id+"/photos/"+id, nil, 403, "PLAN002")
		c.code(owner, "DELETE", calendars+calID+"/photos/"+id, nil, 404, "PLAN045")
		c.code(outsider, "DELETE", calendars+calID+"/photos/"+id, nil, 403, "PLAN002")
		c.code(owner, "GET", calendars+calID+"/photos/"+id+"/original", nil, 404, "PLAN045")
		c.code(owner, "GET", events+id, nil, 404, "PLAN009")
		c.code(owner, "DELETE", events+id, nil, 404, "PLAN009")
		c.code(owner, "GET", events+id+"/comments", nil, 404, "PLAN009")
		c.code(owner, "DELETE", events+id+"~2026-12-14", nil, 404, "PLAN010")
		c.code(owner, "DELETE", events+evID+"/comments/"+id, nil, 404, "PLAN022")
		c.code(owner, "DELETE", events+"recurrence-rules/"+id, nil, 404, "PLAN010")
		c.code(owner, "DELETE", events+"series/"+id, nil, 404, "PLAN011")
		if id != "%0A" { /* a blank calendarId means every calendar */
			c.code(owner, "GET", "/api/v1/plan/events?from=2026-12-01T00:00:00&to=2026-12-31T00:00:00&calendarId="+id, nil, 403, "PLAN002")
		}
		c.code(owner, "PUT", "/api/v1/plan/notifications/"+id+"/read", nil, 404, "PLAN025")
	}
	for _, id := range []string{"01missing00000000000000000", "", "a\nb", strings.Repeat("0", 300)} {
		c.code(owner, "PUT", calendars+calID+day+"/cover", map[string]any{"photoId": id}, 404, "PLAN045")
		at["calendarId"] = id
		c.code(owner, "POST", "/api/v1/plan/events", at, 403, "PLAN002")
		c.code(owner, "POST", "/api/v1/plan/events/recurrence-rules", at, 403, "PLAN002")
	}
	at["calendarId"] = calID
	for _, id := range []string{"01missing00000000000000000", "a\nb", strings.Repeat("0", 300)} {
		at["assigneeUserIds"] = []string{owner.ID, id}
		c.code(owner, "POST", "/api/v1/plan/events", at, 400, "PLAN012")
		c.code(owner, "POST", "/api/v1/plan/events/recurrence-rules", at, 400, "PLAN012")
	}
	c.code(owner, "DELETE", calendars+calID+"/photos", map[string]any{"photoIds": []string{"\x00"}}, 400, "COMMON400")
	c.call(owner, "DELETE", calendars+calID+"/photos/", nil, 404)
}

// TestIntegrationOverlappingDeletes deletes a calendar while its photos are changed. First each
// change waits behind a calendar delete that then commits, and answers PLAN001. Then real requests
// overlap many times: the calendar always goes, nothing answers 500 and no row is left.
func TestIntegrationOverlappingDeletes(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_overlap")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Router(Build(pool, platform.Config{StorageLocalDir: t.TempDir()}), guard))
	defer srv.Close()
	c := client{t: t, url: srv.URL}
	owner := authheader.User{ID: "01itovow000000000000000000", Role: authheader.RoleUser}
	c.call(owner, "POST", "/api/v1/plan/membership/join", nil, 200)

	photo := testImage("png", 4, 4)
	formType, form := photoForm(photo)

	newCalendar := func() (calID, base string, ids []string) {
		calID = data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "겹침"}, 200))["id"].(string)
		base = "/api/v1/plan/calendars/" + calID
		for _, date := range []string{"2026-12-14", "2026-12-14", "2026-12-14", "2026-12-15", "2026-12-15"} {
			ids = append(ids, data(c.upload(owner, "POST", base+"/days/"+date+"/photos", photo, 200))["id"].(string))
		}
		return calID, base, ids
	}

	for _, change := range []func(base string, ids []string) request{
		func(base string, ids []string) request {
			return request{method: "DELETE", path: base + "/photos/" + ids[0]}
		},
		func(base string, ids []string) request {
			return request{"PUT", base + "/days/2026-12-15/cover", "application/json", `{"photoId":"` + ids[4] + `"}`}
		},
		func(base string, _ []string) request {
			return request{"POST", base + "/days/2026-12-14/photos", formType, form}
		},
		func(base string, ids []string) request {
			return request{"PUT", base + "/photos/" + ids[0], formType, form}
		},
	} {
		calID, base, ids := newCalendar()
		q := change(base, ids)
		if got := c.behindPurge(ctx, pool, calID, owner, q); got != 404 {
			t.Errorf("%s %s after the calendar went = %d, want 404", q.method, q.path, got)
		}
	}

	const rounds = 25
	for round := range rounds {
		calID, base, ids := newCalendar()
		requests := []request{
			{method: "DELETE", path: base},
			{method: "DELETE", path: base + "/photos/" + ids[0]},
			{method: "DELETE", path: base + "/photos/" + ids[1]},
			{"DELETE", base + "/photos", "application/json", `{"photoIds":["` + strings.Join([]string{ids[4], ids[1], ids[2]}, `","`) + `"]}`},
			{"PUT", base + "/days/2026-12-15/cover", "application/json", `{"photoId":"` + ids[4] + `"}`},
		}
		statuses := c.overlap(owner, requests, time.Duration(round%10)*time.Millisecond)
		for i, status := range statuses {
			if status != 200 && (i == 0 || status != 403 && status != 404) {
				t.Errorf("round %d: %s %s = %d", round, requests[i].method, requests[i].path, status)
			}
		}
		var left int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM pl_calendars WHERE id = $1) + (SELECT count(*) FROM pl_day_photos WHERE calendar_id = $1)
			+ (SELECT count(*) FROM pl_day_photo_logs WHERE calendar_id = $1)`, calID).Scan(&left); err != nil || left != 0 {
			t.Errorf("round %d: %d rows left, %v", round, left, err)
		}
	}
}

/* request is one call of the overlap tests. */
type request struct{ method, path, contentType, body string }

/* send is call for goroutines: no Fatal, the status comes back (0 when the request failed). */
func (c client) send(u authheader.User, q request) int {
	req, _ := http.NewRequest(q.method, c.url+q.path, strings.NewReader(q.body))
	req.Header.Set("Content-Type", q.contentType)
	req.Header.Set(authheader.HeaderUserID, u.ID)
	req.Header.Set(authheader.HeaderUserRole, u.Role)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

/* behindPurge sends q while the calendar is locked, waits until it is blocked, deletes the calendar and returns q's status. */
func (c client) behindPurge(ctx context.Context, pool *pgxpool.Pool, calID string, u authheader.User, q request) int {
	c.t.Helper()
	status := make(chan int, 1)
	err := platform.InTx(ctx, pool, func(tx platform.DB) error {
		if _, err := tx.Exec(ctx, `SELECT id FROM pl_calendars WHERE id = $1 FOR UPDATE`, calID); err != nil {
			return err
		}
		go func() { status <- c.send(u, q) }()
		waitFor(c.t, func() bool {
			var waiting bool
			_ = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting)
			return waiting
		}, q.method+" "+q.path+" waits for the calendar")
		found, err := calendar.Purge(ctx, tx, calID)
		if err == nil && !found {
			return fmt.Errorf("the locked calendar is missing")
		}
		return err
	})
	if err != nil {
		c.t.Fatal(err)
	}
	return <-status
}

/* overlap sends the requests together, the first one after delay, and returns their statuses. */
func (c client) overlap(u authheader.User, requests []request, delay time.Duration) []int {
	statuses := make([]int, len(requests))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, q := range requests {
		wg.Go(func() {
			<-start
			if i == 0 {
				time.Sleep(delay)
			}
			statuses[i] = c.send(u, q)
		})
	}
	close(start)
	wg.Wait()
	return statuses
}

/* photoForm is a multipart body with data as the part "file", and its content type. */
func photoForm(data []byte) (contentType, body string) {
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	fw, _ := mw.CreateFormFile("file", "photo")
	_, _ = fw.Write(data)
	_ = mw.Close()
	return mw.FormDataContentType(), form.String()
}

// TestIntegrationOverlappingCreates deletes a calendar while rows are added to it: events, rules,
// stored occurrences, exclusions, comments, members and gifticons. A create that waits behind the delete
// answers 404, and once the calendar is gone nothing of it is left in any table.
func TestIntegrationOverlappingCreates(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_creates")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Router(Build(pool, platform.Config{StorageLocalDir: t.TempDir()}), guard))
	defer srv.Close()
	c := client{t: t, url: srv.URL}
	owner := authheader.User{ID: "01itcrow000000000000000000", Role: authheader.RoleUser}
	joiner := authheader.User{ID: "01itcrjo000000000000000000", Role: authheader.RoleUser}
	for _, u := range []authheader.User{owner, joiner} {
		c.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
	}

	const (
		calendars = "/api/v1/plan/calendars"
		events    = "/api/v1/plan/events"
		jsonType  = "application/json"
		upload    = "upload a gifticon"
	)
	type target struct{ calID, invite, evID, ruleID, gifticonID string }
	body := func(calID string) map[string]any {
		return map[string]any{"calendarId": calID, "title": "겹침", "startDt": "2026-12-14T09:00:00", "endDt": "2026-12-14T10:00:00",
			"recurrenceType": "WEEKLY", "assigneeUserIds": []string{owner.ID}}
	}
	text := func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	photo := testImage("png", 4, 4)
	formType, form := photoForm(photo)
	newTarget := func(c client) target {
		cal := data(c.call(owner, "POST", calendars, map[string]any{"calendarName": "겹침"}, 200))
		x := target{calID: cal["id"].(string), invite: cal["inviteCode"].(string)}
		x.evID = data(c.call(owner, "POST", events, body(x.calID), 200))["id"].(string)
		x.ruleID = data(c.call(owner, "POST", events+"/recurrence-rules", body(x.calID), 200))["id"].(string)
		x.gifticonID = data(c.upload(owner, "POST", calendars+"/"+x.calID+"/gifticons", photo, 200))["id"].(string)
		return x
	}
	/* Every calendar of this database has been deleted, so every one of these tables is empty. */
	leftRows := func(t *testing.T) {
		t.Helper()
		for _, table := range []string{"pl_gifticons", "pl_calendars", "pl_calendar_members", "pl_events", "pl_event_assignees", "pl_event_comments",
			"pl_recurrence_rules", "pl_recurrence_rule_assignees", "pl_recurrence_exclusions"} {
			var n int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil || n != 0 {
				t.Errorf("%s: %d rows left, %v", table, n, err)
			}
			if _, err := pool.Exec(ctx, `DELETE FROM `+table); err != nil {
				t.Fatal(err)
			}
		}
	}

	changes := []struct {
		name string
		user authheader.User
		make func(x target) request
	}{
		{"event", owner, func(x target) request { return request{"POST", events, jsonType, text(body(x.calID))} }},
		{"rule", owner, func(x target) request {
			return request{"POST", events + "/recurrence-rules", jsonType, text(body(x.calID))}
		}},
		{"comment on an event", owner, func(x target) request {
			return request{"POST", events + "/" + x.evID + "/comments", jsonType, `{"content":"겹침"}`}
		}},
		{"comment on an occurrence", owner, func(x target) request {
			return request{"POST", events + "/" + x.ruleID + "~2026-12-21/comments", jsonType, `{"content":"겹침"}`}
		}},
		{"edit an occurrence", owner, func(x target) request {
			return request{"PUT", events + "/" + x.ruleID + "~2026-12-28", jsonType, `{"title":"고침"}`}
		}},
		{"exclude an occurrence", owner, func(x target) request {
			return request{method: "DELETE", path: events + "/" + x.ruleID + "~2027-01-04"}
		}},
		{"join", joiner, func(x target) request {
			return request{"POST", calendars + "/join", jsonType, text(map[string]string{"inviteCode": x.invite})}
		}},
		{"use a gifticon", owner, func(x target) request {
			return request{method: "PUT", path: calendars + "/" + x.calID + "/gifticons/" + x.gifticonID + "/used"}
		}},
		{upload, owner, func(x target) request {
			return request{"POST", calendars + "/" + x.calID + "/gifticons", formType, form}
		}},
	}
	for _, change := range changes {
		t.Run(change.name, func(t *testing.T) {
			c := client{t: t, url: srv.URL}
			x := newTarget(c)
			if got := c.behindPurge(ctx, pool, x.calID, change.user, change.make(x)); got != 404 {
				t.Errorf("after the calendar went = %d, want 404", got)
			}
			leftRows(t)
		})
	}

	t.Run("all together", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		for round := range 25 {
			x := newTarget(c)
			requests := []request{{method: "DELETE", path: calendars + "/" + x.calID}}
			for _, change := range changes {
				/* Not the upload: on local disk its folder can vanish between making it and writing the file, which object storage has no counterpart of. */
				if change.user == owner && change.name != upload {
					requests = append(requests, change.make(x))
				}
			}
			for i, status := range c.overlap(owner, requests, time.Duration(round%10)*time.Millisecond) {
				if status != 200 && (i == 0 || status != 403 && status != 404) {
					t.Errorf("round %d: %s %s = %d", round, requests[i].method, requests[i].path, status)
				}
			}
			leftRows(t)
		}
	})
}

// TestIntegrationNulInBody sends a NUL character in the text of request bodies. Postgres cannot
// store one, so each is refused as COMMON400 before any query, at any depth and in fields the
// service does not know, and the answer does not repeat the value. Line breaks and emoji are text
// like any other.
func TestIntegrationNulInBody(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_nul")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Router(Build(pool, platform.Config{StorageLocalDir: t.TempDir()}), guard))
	defer srv.Close()
	c := client{t: t, url: srv.URL}
	owner := authheader.User{ID: "01itnlow000000000000000000", Role: authheader.RoleUser}
	c.call(owner, "POST", "/api/v1/plan/membership/join", nil, 200)
	calID := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "글자"}, 200))["id"].(string)
	eventBody := func(key string, value any) map[string]any {
		out := map[string]any{"calendarId": calID, "title": "글자", "startDt": "2026-12-14T09:00:00", "endDt": "2026-12-14T10:00:00", "recurrenceType": "WEEKLY"}
		out[key] = value
		return out
	}
	const plain = "첫 줄\n둘째 줄 🎂 \\u0000"
	ev := data(c.call(owner, "POST", "/api/v1/plan/events", eventBody("memo", plain), 200))
	if ev["memo"] != plain {
		t.Fatalf("memo %q, want %q", ev["memo"], plain)
	}
	evPath := "/api/v1/plan/events/" + ev["id"].(string)
	shareID := data(c.call(owner, "POST", "/api/v1/plan/period/shares", nil, 200))["id"].(string)

	const bad = "지어낸\x00값"
	for _, q := range []struct {
		name, method, path string
		body               any
	}{
		{"event title", "POST", "/api/v1/plan/events", eventBody("title", bad)},
		{"event calendar", "POST", "/api/v1/plan/events", eventBody("calendarId", bad)},
		{"event assignee", "POST", "/api/v1/plan/events", eventBody("assigneeUserIds", []string{owner.ID, bad})},
		{"event unknown field", "POST", "/api/v1/plan/events", eventBody("extra", map[string]any{"list": []any{1, map[string]any{"x": bad}}})},
		{"event unknown key", "POST", "/api/v1/plan/events", eventBody(bad, 1)},
		{"event edit", "PUT", evPath, map[string]any{"memo": bad}},
		{"rule title", "POST", "/api/v1/plan/events/recurrence-rules", eventBody("title", bad)},
		{"comment", "POST", evPath + "/comments", map[string]any{"content": bad}},
		{"calendar name", "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": bad}},
		{"invite code", "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": bad}},
		{"nickname", "PUT", "/api/v1/plan/calendars/" + calID + "/nickname", map[string]any{"nickname": bad}},
		{"photo id", "PUT", "/api/v1/plan/calendars/" + calID + "/days/2026-12-14/cover", map[string]any{"photoId": bad}},
		{"share code", "POST", "/api/v1/plan/period/shares/redeem", map[string]any{"inviteCode": bad}},
		{"share label", "PUT", "/api/v1/plan/period/shares/" + shareID + "/label", map[string]any{"label": bad}},
	} {
		t.Run(q.name, func(t *testing.T) {
			out := client{t: t, url: srv.URL}.code(owner, q.method, q.path, q.body, 400, "COMMON400")
			if answer, _ := json.Marshal(out); strings.Contains(string(answer), "지어낸") {
				t.Fatalf("the answer repeats the value: %s", answer)
			}
		})
	}
	var events int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pl_events`).Scan(&events); err != nil || events != 1 {
		t.Fatalf("events %d, want the one before, %v", events, err)
	}
}

// TestIntegrationSettingsPatch saves settings one field at a time: the other fields stay, a null
// is told from a missing field, a bad value saves nothing, a body without a known field makes no
// row, and overlapping requests for different fields all stay, with and without a row before them.
func TestIntegrationSettingsPatch(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_settings")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(Router(Build(pool, platform.Config{StorageLocalDir: t.TempDir()}), guard))
	defer srv.Close()

	const path = "/api/v1/plan/settings"
	newUser := func() authheader.User { return authheader.User{ID: platform.NewID(), Role: authheader.RoleUser} }
	read := func(t *testing.T, u authheader.User) map[string]any {
		t.Helper()
		return data(client{t: t, url: srv.URL}.call(u, "GET", path, nil, 200))
	}
	rows := func(t *testing.T, u authheader.User) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pl_user_settings WHERE user_id = $1`, u.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	/* with is base with the given fields replaced. */
	with := func(base, change map[string]any) map[string]any {
		out := maps.Clone(base)
		maps.Copy(out, change)
		return out
	}
	defaults := map[string]any{"showHolidaysYn": "Y", "showAnniversariesYn": "Y", "showPeriodYn": "Y",
		"defaultCycleLength": nil, "historyCycleCount": nil, "notificationTime": "09:00:00"}
	full := map[string]any{"showHolidaysYn": "N", "showAnniversariesYn": "N", "showPeriodYn": "N",
		"defaultCycleLength": 30.0, "historyCycleCount": 4.0, "notificationTime": "07:30:00"}

	for _, tc := range []struct {
		name       string
		body, want map[string]any
	}{
		{"holidays", map[string]any{"showHolidaysYn": "Y"}, map[string]any{"showHolidaysYn": "Y"}},
		{"anniversaries", map[string]any{"showAnniversariesYn": "Y"}, map[string]any{"showAnniversariesYn": "Y"}},
		{"period", map[string]any{"showPeriodYn": "Y"}, map[string]any{"showPeriodYn": "Y"}},
		{"cycle length", map[string]any{"defaultCycleLength": 45}, map[string]any{"defaultCycleLength": 45.0}},
		{"cycle length null", map[string]any{"defaultCycleLength": nil}, map[string]any{"defaultCycleLength": nil}},
		{"history count", map[string]any{"historyCycleCount": 12}, map[string]any{"historyCycleCount": 12.0}},
		{"history count null", map[string]any{"historyCycleCount": nil}, map[string]any{"historyCycleCount": nil}},
		{"time", map[string]any{"notificationTime": "21:10"}, map[string]any{"notificationTime": "21:10:00"}},
		{"time null", map[string]any{"notificationTime": nil}, map[string]any{"notificationTime": "09:00:00"}},
		{"time blank", map[string]any{"notificationTime": ""}, map[string]any{"notificationTime": "09:00:00"}},
		{"two fields and an unknown one", map[string]any{"showPeriodYn": "Y", "defaultCycleLength": nil, "extra": 1},
			map[string]any{"showPeriodYn": "Y", "defaultCycleLength": nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := client{t: t, url: srv.URL}
			u := newUser()
			c.call(u, "PUT", path, full, 200)
			want := with(full, tc.want)
			if got := data(c.call(u, "PATCH", path, tc.body, 200)); !maps.Equal(got, want) {
				t.Errorf("answer %v, want %v", got, want)
			}
			if got := read(t, u); !maps.Equal(got, want) {
				t.Errorf("read back %v, want %v", got, want)
			}
			first := newUser()
			want = with(defaults, tc.want)
			if got := data(c.call(first, "PATCH", path, tc.body, 200)); !maps.Equal(got, want) {
				t.Errorf("first save %v, want %v", got, want)
			}
			if got := read(t, first); !maps.Equal(got, want) || rows(t, first) != 1 {
				t.Errorf("first save read back %v, want %v in one row", got, want)
			}
		})
	}

	t.Run("bad values save nothing", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		u, none := newUser(), newUser()
		c.call(u, "PUT", path, full, 200)
		for _, tc := range []struct {
			field string
			value any
			code  string
		}{
			{"showHolidaysYn", nil, "COMMON400"},
			{"showHolidaysYn", "n", "COMMON400"},
			{"showAnniversariesYn", nil, "COMMON400"},
			{"showAnniversariesYn", "", "COMMON400"},
			{"showPeriodYn", nil, "COMMON400"},
			{"showPeriodYn", true, "COMMON400"},
			{"defaultCycleLength", 14, "PLAN041"},
			{"defaultCycleLength", 61, "PLAN041"},
			{"defaultCycleLength", "30", "COMMON400"},
			{"historyCycleCount", 1, "PLAN042"},
			{"historyCycleCount", 25, "PLAN042"},
			{"notificationTime", "25:00", "COMMON400"},
		} {
			/* A good field next to the bad one is not saved either. */
			good := map[string]any{"showHolidaysYn": "Y"}
			if tc.field == "showHolidaysYn" {
				good = map[string]any{"showPeriodYn": "Y"}
			}
			body := with(good, map[string]any{tc.field: tc.value})
			c.code(u, "PATCH", path, body, 400, tc.code)
			c.code(none, "PATCH", path, body, 400, tc.code)
		}
		c.code(u, "PATCH", path, nil, 400, "COMMON400")
		if got := read(t, u); !maps.Equal(got, full) {
			t.Errorf("after bad values %v, want %v", got, full)
		}
		if n := rows(t, none); n != 0 {
			t.Errorf("bad values made %d rows", n)
		}
		c.code(authheader.User{}, "PATCH", path, map[string]any{"showPeriodYn": "N"}, 401, "COMMON401")
	})

	t.Run("nothing to change", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		u, none := newUser(), newUser()
		c.call(u, "PUT", path, full, 200)
		for _, body := range []map[string]any{{}, {"dueDateNotificationYn": "N"}} {
			if got := data(c.call(u, "PATCH", path, body, 200)); !maps.Equal(got, full) {
				t.Errorf("%v answered %v, want %v", body, got, full)
			}
			if got := data(c.call(none, "PATCH", path, body, 200)); !maps.Equal(got, defaults) {
				t.Errorf("%v without a row answered %v, want the defaults", body, got)
			}
		}
		if n := rows(t, none); n != 0 {
			t.Errorf("an empty change made %d rows", n)
		}
	})

	t.Run("the edges of the ranges are accepted", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		u := newUser()
		got := data(c.call(u, "PATCH", path, map[string]any{"defaultCycleLength": 60, "historyCycleCount": 2}, 200))
		want := with(defaults, map[string]any{"defaultCycleLength": 60.0, "historyCycleCount": 2.0})
		if !maps.Equal(got, want) || !maps.Equal(read(t, u), want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("PATCH writes modify_dt only when it changes a field", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		u := newUser()
		c.call(u, "PUT", path, full, 200)
		old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		if _, err := pool.Exec(ctx, `UPDATE pl_user_settings SET modify_dt = $2 WHERE user_id = $1`, u.ID, old); err != nil {
			t.Fatal(err)
		}
		modified := func() time.Time {
			var at time.Time
			if err := pool.QueryRow(ctx, `SELECT modify_dt FROM pl_user_settings WHERE user_id = $1`, u.ID).Scan(&at); err != nil {
				t.Fatal(err)
			}
			return at
		}
		c.call(u, "PATCH", path, map[string]any{}, 200)
		if at := modified(); !at.Equal(old) {
			t.Errorf("an empty change moved modify_dt to %v", at)
		}
		c.call(u, "PATCH", path, map[string]any{"showPeriodYn": "Y"}, 200)
		if at := modified(); !at.After(old) {
			t.Errorf("a change left modify_dt at %v", at)
		}
	})

	t.Run("PUT refuses a wrong time", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		u := newUser()
		c.call(u, "PUT", path, full, 200)
		c.code(u, "PUT", path, with(full, map[string]any{"notificationTime": "25:00"}), 400, "COMMON400")
		if got := read(t, u); !maps.Equal(got, full) {
			t.Errorf("after a wrong time %v, want %v", got, full)
		}
	})

	patch := func(body string) request { return request{"PATCH", path, "application/json", body} }
	pair := []request{patch(`{"showHolidaysYn":"N"}`), patch(`{"defaultCycleLength":33}`)}
	changed := map[string]any{"showHolidaysYn": "N", "defaultCycleLength": 33.0}

	/*
	 * Both requests wait on a lock another transaction holds on the user's row, so both have
	 * started before either can save. One that had read the row first would write the old value of
	 * the other's field. With a row the lock is on it; without one it is an insert rolled back.
	 */
	errRollback := errors.New("roll back")
	for _, tc := range []struct {
		name, lock string
		hasRow     bool
		end        error
	}{
		{"both wait for the row", `SELECT id FROM pl_user_settings WHERE user_id = $1 FOR UPDATE`, true, nil},
		{"both wait for a first row that is rolled back", `INSERT INTO pl_user_settings (id, user_id, show_holidays_yn, show_anniversaries_yn, show_period_yn)
			VALUES ($1, $1, 'Y', 'Y', 'Y')`, false, errRollback},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := client{t: t, url: srv.URL}
			u := newUser()
			if tc.hasRow {
				c.call(u, "PUT", path, map[string]any{}, 200)
			}
			statuses := make(chan int, len(pair))
			err := platform.InTx(ctx, pool, func(tx platform.DB) error {
				if _, err := tx.Exec(ctx, tc.lock, u.ID); err != nil {
					return err
				}
				for _, q := range pair {
					go func() { statuses <- c.send(u, q) }()
				}
				waitFor(t, func() bool {
					var waiting int
					_ = pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting)
					return waiting == len(pair)
				}, "both saves wait for the row")
				return tc.end
			})
			if !errors.Is(err, tc.end) {
				t.Fatal(err)
			}
			for range pair {
				if status := <-statuses; status != 200 {
					t.Errorf("save = %d, want 200", status)
				}
			}
			if got, want := read(t, u), with(defaults, changed); !maps.Equal(got, want) || rows(t, u) != 1 {
				t.Errorf("after both %v, want %v in one row", got, want)
			}
		})
	}

	t.Run("all together, many times", func(t *testing.T) {
		c := client{t: t, url: srv.URL}
		kept := newUser()
		for round := range 25 {
			yn, length := "N", 20+round
			if round%2 == 1 {
				yn = "Y"
			}
			requests := []request{patch(fmt.Sprintf(`{"showPeriodYn":%q}`, yn)), patch(fmt.Sprintf(`{"defaultCycleLength":%d}`, length)),
				patch(fmt.Sprintf(`{"notificationTime":"10:%02d"}`, round))}
			want := with(defaults, map[string]any{"showPeriodYn": yn, "defaultCycleLength": float64(length), "notificationTime": fmt.Sprintf("10:%02d:00", round)})
			/* The same user again and again, and one saving for the first time. */
			for _, u := range []authheader.User{kept, newUser()} {
				for i, status := range c.overlap(u, requests, 0) {
					if status != 200 {
						t.Errorf("round %d: %s = %d", round, requests[i].body, status)
					}
				}
				if got := read(t, u); !maps.Equal(got, want) || rows(t, u) != 1 {
					t.Errorf("round %d: %v, want %v in one row", round, got, want)
				}
			}
		}
	})
}

// TestIntegrationGifticons covers the gifticon box: only members reach it, the orders and the
// paging of its lists, marking as used and back, editing, the images' headers, the limit of unused
// ones, and removing rows and files one by one, with the calendar and by the withdrawal cleanup.
func TestIntegrationGifticons(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_gifticons")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	services := Build(pool, platform.Config{StorageLocalDir: dir})
	srv := httptest.NewServer(Router(services, guard))
	defer srv.Close()
	c := client{t: t, url: srv.URL}

	owner := authheader.User{ID: "01itgfow000000000000000000", Role: authheader.RoleUser}
	member := authheader.User{ID: "01itgfmb000000000000000000", Role: authheader.RoleUser}
	outsider := authheader.User{ID: "01itgfot000000000000000000", Role: authheader.RoleUser}
	for _, u := range []authheader.User{owner, member, outsider} {
		c.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
	}
	const calendars = "/api/v1/plan/calendars"
	newCalendar := func(u authheader.User) (id, invite string) {
		cal := data(c.call(u, "POST", calendars, map[string]any{"calendarName": "보관함"}, 200))
		return cal["id"].(string), cal["inviteCode"].(string)
	}
	calID, invite := newCalendar(owner)
	c.call(member, "POST", calendars+"/join", map[string]any{"inviteCode": invite}, 200)
	c.call(member, "PUT", calendars+"/"+calID+"/nickname", map[string]any{"nickname": "둘째"}, 200)
	base := calendars + "/" + calID + "/gifticons"
	theirID, _ := newCalendar(outsider)
	theirs := calendars + "/" + theirID + "/gifticons"

	/* add sends the file first and the text parts after it, the order that must not matter. */
	add := func(u authheader.User, path, title, expireDate string, image []byte, want int) map[string]any {
		t.Helper()
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "photo")
		_, _ = fw.Write(image)
		_ = mw.WriteField("title", title)
		_ = mw.WriteField("expireDate", expireDate)
		_ = mw.Close()
		return c.form(u, "POST", path, mw.FormDataContentType(), &body, want)
	}
	files := func(calendarID string) int {
		t.Helper()
		n := 0
		root := filepath.Join(dir, "plan", "gifticons", calendarID)
		if err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err == nil && !d.IsDir() {
				n++
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	png := testImage("png", 800, 600)
	small := testImage("png", 4, 4)

	/* Uploads: the first with everything, others with only an expiry or nothing. */
	first := data(add(member, base, "  지어낸 커피  ", "2027-03-01", png, 200))
	if first["title"] != "지어낸 커피" || first["expireDate"] != "2027-03-01" || first["uploaderName"] != "둘째" || first["usedYn"] != "N" ||
		first["usedByName"] != nil || first["usedDt"] != nil || first["createDt"] == nil || first["width"] != float64(800) ||
		first["height"] != float64(600) || first["imageVersion"] != float64(1) {
		t.Fatalf("uploaded %v", first)
	}
	never := data(add(owner, base, " ", "", small, 200))
	if never["title"] != nil || never["expireDate"] != nil || never["uploaderName"] != "멤버 0000" {
		t.Fatalf("without details %v", never)
	}
	soon := []string{data(add(owner, base, "", "2026-12-31", small, 200))["id"].(string), data(add(owner, base, "", "2026-12-31", small, 200))["id"].(string)}
	slices.Sort(soon)
	firstID, neverID := first["id"].(string), never["id"].(string)

	for name, bad := range map[string]struct {
		title, expireDate string
		image             []byte
		status            int
		code              string
	}{
		"long title":   {strings.Repeat("가", 101), "", small, 400, "PLAN052"},
		"NUL in title": {"a\x00b", "", small, 400, "COMMON400"},
		"broken text":  {"\xff", "", small, 400, "COMMON400"},
		"bad date":     {"", "2026-13-01", small, 400, "COMMON400"},
		"empty file":   {"", "", nil, 400, "PLAN046"},
		"gif":          {"", "", []byte("GIF89a\x01\x00\x01\x00"), 400, "PLAN048"},
	} {
		if got := add(owner, base, bad.title, bad.expireDate, bad.image, bad.status); got["code"] != bad.code {
			t.Fatalf("%s: %v", name, got)
		}
	}
	if n := files(calID); n != 8 {
		t.Fatalf("stored files %d, want an original and a thumbnail of four", n)
	}

	/* Lists, whatever the page size. */
	walk := func(used string, limit int) string {
		t.Helper()
		var got []string
		cursor := ""
		for range 10 {
			page := data(c.call(member, "GET", fmt.Sprintf("%s?used=%s&limit=%d&cursor=%s", base, used, limit, cursor), nil, 200))
			for _, g := range page["gifticons"].([]any) {
				got = append(got, g.(map[string]any)["id"].(string))
			}
			next, more := page["nextCursor"].(string)
			if !more {
				break
			}
			cursor = next
		}
		return strings.Join(got, ",")
	}
	expect := func(used string, want ...string) {
		t.Helper()
		for _, limit := range []int{1, 2, 3, 4, 120} {
			if got := walk(used, limit); got != strings.Join(want, ",") {
				t.Fatalf("used=%s limit %d: %s, want %v", used, limit, got, want)
			}
		}
	}
	expect("N", soon[0], soon[1], firstID, neverID)
	expect("Y")
	if got := data(c.call(owner, "GET", base, nil, 200))["gifticons"].([]any); len(got) != 4 {
		t.Fatalf("the default list is the unused ones: %v", got)
	}

	/* Marking as used: whoever was first stays on record; marking again changes nothing. */
	used := data(c.call(member, "PUT", base+"/"+firstID+"/used", nil, 200))
	if used["usedYn"] != "Y" || used["usedByName"] != "둘째" || used["usedDt"] == nil {
		t.Fatalf("used %v", used)
	}
	if again := data(c.call(owner, "PUT", base+"/"+firstID+"/used", nil, 200)); again["usedByName"] != "둘째" || again["usedDt"] != used["usedDt"] {
		t.Fatalf("used again %v, first %v", again, used)
	}
	c.call(owner, "PUT", base+"/"+soon[0]+"/used", nil, 200)
	expect("N", soon[1], neverID)
	expect("Y", soon[0], firstID)
	expect("all", soon[1], neverID, soon[0], firstID)
	for range 2 {
		if back := data(c.call(owner, "DELETE", base+"/"+firstID+"/used", nil, 200)); back["usedYn"] != "N" || back["usedByName"] != nil || back["usedDt"] != nil {
			t.Fatalf("taken back %v", back)
		}
	}
	expect("all", soon[1], firstID, neverID, soon[0])
	usedCursor := data(c.call(owner, "GET", base+"?used=all&limit=3", nil, 200))["nextCursor"].(string)
	c.code(owner, "GET", base+"?used=Y&cursor="+usedCursor, nil, 400, "COMMON400")
	for _, q := range []string{"used=x", "limit=0", "limit=121", "limit=x", "cursor=x"} {
		c.code(owner, "GET", base+"?"+q, nil, 400, "COMMON400")
	}

	/* Editing replaces both fields. */
	edited := data(c.call(owner, "PUT", base+"/"+firstID, map[string]any{"title": "지어낸 케이크", "expireDate": "2026-12-30"}, 200))
	if edited["title"] != "지어낸 케이크" || edited["expireDate"] != "2026-12-30" || edited["uploaderName"] != "둘째" {
		t.Fatalf("edited %v", edited)
	}
	expect("N", firstID, soon[1], neverID)
	c.code(owner, "PUT", base+"/"+firstID, map[string]any{"title": strings.Repeat("가", 101)}, 400, "PLAN052")
	c.code(owner, "PUT", base+"/"+firstID, map[string]any{"expireDate": "내일"}, 400, "COMMON400")
	c.code(owner, "PUT", base+"/"+firstID, map[string]any{"title": "a\x00b"}, 400, "COMMON400")
	if cleared := data(c.call(member, "PUT", base+"/"+firstID, map[string]any{"title": nil}, 200)); cleared["title"] != nil || cleared["expireDate"] != nil {
		t.Fatalf("cleared %v", cleared)
	}

	/* Images: members only, never cached. */
	for kind, contentType := range map[string]string{"original": "image/png", "thumbnail": "image/jpeg"} {
		path := base + "/" + firstID + "/" + kind
		resp, body := c.raw(member, path)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != contentType || resp.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%s: %d %v", kind, resp.StatusCode, resp.Header)
		}
		if kind == "original" && !bytes.Equal(body, png) {
			t.Fatal("the original is not what was uploaded")
		}
		if resp, _ := c.raw(outsider, path); resp.StatusCode != 403 {
			t.Fatalf("outsider got the %s: %d", kind, resp.StatusCode)
		}
		if resp, _ := c.raw(authheader.User{}, path); resp.StatusCode != 401 {
			t.Fatalf("%s without a login: %d", kind, resp.StatusCode)
		}
	}

	/* An outsider reaches nothing, neither here nor through a calendar of their own. */
	if got := add(outsider, base, "", "", small, 403); got["code"] != "PLAN002" {
		t.Fatalf("outsider upload %v", got)
	}
	c.code(outsider, "GET", base, nil, 403, "PLAN002")
	for _, q := range [][2]string{{"PUT", ""}, {"DELETE", ""}, {"PUT", "/used"}, {"DELETE", "/used"}} {
		c.code(outsider, q[0], base+"/"+firstID+q[1], map[string]any{}, 403, "PLAN002")
		c.code(outsider, q[0], theirs+"/"+firstID+q[1], map[string]any{}, 404, "PLAN051")
		for _, id := range []string{"nope", "%00", "%FF", strings.Repeat("0", 300)} {
			c.code(owner, q[0], base+"/"+id+q[1], map[string]any{}, 404, "PLAN051")
		}
	}
	c.code(outsider, "GET", theirs+"/"+firstID+"/original", nil, 404, "PLAN051")

	/* Deleting one removes its files. */
	c.call(owner, "DELETE", base+"/"+firstID, nil, 200)
	c.code(owner, "DELETE", base+"/"+firstID, nil, 404, "PLAN051")
	if n := files(calID); n != 6 {
		t.Fatalf("stored files after deleting one: %d", n)
	}

	/* The box holds 500 unused ones: a new one and one taken back are refused, using one makes room. */
	if _, err := pool.Exec(ctx, `INSERT INTO pl_gifticons (id, calendar_id, uploader_id, content_type, byte_size, width, height, image_version, create_dt)
		SELECT 'full' || lpad(n::text, 22, '0'), $1::varchar, $2::varchar, 'image/png', 1, 1, 1, 1, now()
		FROM generate_series(1, 500 - (SELECT count(*) FROM pl_gifticons WHERE calendar_id = $1::varchar AND used_yn = 'N')::int) n`, calID, owner.ID); err != nil {
		t.Fatal(err)
	}
	if got := add(owner, base, "", "", small, 409); got["code"] != "PLAN053" {
		t.Fatalf("over the limit %v", got)
	}
	c.code(owner, "DELETE", base+"/"+soon[0]+"/used", nil, 409, "PLAN053")
	if n := files(calID); n != 6 {
		t.Fatalf("stored files after a refused upload: %d", n)
	}
	c.call(owner, "PUT", base+"/"+neverID+"/used", nil, 200)
	add(owner, base, "", "", small, 200)

	/* Deleting the calendar removes its gifticons and files. */
	c.call(owner, "DELETE", calendars+"/"+calID, nil, 200)
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pl_gifticons WHERE calendar_id = $1`, calID).Scan(&left); err != nil || left != 0 || files(calID) != 0 {
		t.Fatalf("after deleting the calendar: %d rows, %d files, %v", left, files(calID), err)
	}

	/* Withdrawal: a lone calendar goes with its files; a shared one keeps the gifticons. */
	solo, _ := newCalendar(owner)
	add(owner, calendars+"/"+solo+"/gifticons", "", "", small, 200)
	shared, sharedInvite := newCalendar(owner)
	c.call(member, "POST", calendars+"/join", map[string]any{"inviteCode": sharedInvite}, 200)
	add(owner, calendars+"/"+shared+"/gifticons", "", "", small, 200)
	if err := services.Cleanup.RemoveUser(ctx, owner.ID); err != nil {
		t.Fatal(err)
	}
	if n := files(solo); n != 0 {
		t.Fatalf("files of the lone calendar left: %d", n)
	}
	if still := data(c.call(member, "GET", calendars+"/"+shared+"/gifticons", nil, 200))["gifticons"].([]any); len(still) != 1 || files(shared) != 2 {
		t.Fatalf("shared gifticons after withdrawal %v, %d files", still, files(shared))
	}

	/* The migration goes down to nothing of it and up again. */
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName(VersionTable))
	if err != nil {
		t.Fatal(err)
	}
	table := func() (exists bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT to_regclass('pl_gifticons') IS NOT NULL`).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		return exists
	}
	if _, err := provider.DownTo(ctx, 6); err != nil || table() {
		t.Fatalf("down: table left %v, %v", table(), err)
	}
	if err := Prepare(ctx, pool); err != nil || !table() {
		t.Fatalf("up again: table %v, %v", table(), err)
	}
}

// TestIntegrationPushWaitsForCommit is PushNotificationListenerTest: a notification stored in
// a transaction that rolls back is never pushed; a committed one is.
func TestIntegrationPushWaitsForCommit(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_push")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	services := Build(pool, platform.Config{})
	pushes := &pushed{}
	services.Notification.SetPusher(pushes)
	note := reminder.Note{UserID: "01itpush000000000000000000", Title: "t", Body: "b"}

	err := services.Notification.Notify(ctx, note)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return pushes.count(note.UserID) == 1 }, "pushed after commit")

	failed := fmt.Errorf("roll back")
	err = platform.InTx(ctx, pool, func(tx platform.DB) error {
		var pending notification.Pending
		if err := services.Notification.Insert(ctx, tx, note, &pending); err != nil {
			return err
		}
		return failed
	})
	if err != failed {
		t.Fatalf("err %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if pushes.count(note.UserID) != 1 {
		t.Fatal("a rolled-back notification must not push")
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM pl_notifications WHERE user_id = $1`, note.UserID).Scan(&n)
	if n != 1 {
		t.Fatalf("stored notifications %d", n)
	}
}

// TestIntegrationAdoptFlyway builds a database the way the Java service left it (Flyway at V4,
// no goose table) and checks that Prepare records V1..V4, runs only the Go-era files after them
// and keeps data.
func TestIntegrationAdoptFlyway(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_flyway")
	flywayEra := migrationsUpTo(t, migrations.LastFlyway)
	if err := pgdb.Migrate(ctx, pool, flywayEra, VersionTable); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`DROP TABLE ` + VersionTable,
		`CREATE TABLE flyway_schema_history (installed_rank int PRIMARY KEY, version varchar(50), success boolean NOT NULL)`,
		`INSERT INTO flyway_schema_history VALUES (1, '1', true), (2, '2', true), (3, '3', true), (4, '4', true)`,
		`INSERT INTO pl_calendars (id, calendar_name, color, owner_id, invite_code, use_yn) VALUES ('01keep0000000000000000000a', '남아야 함', '#000', '01u', 'KEEPKEEP', 'Y')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	rows, _ := pool.Query(ctx, `SELECT version_id FROM `+VersionTable+` WHERE version_id > 0 ORDER BY id`)
	versions, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(versions) != 9 || versions[3] != 4 || versions[4] != 5 || versions[8] != 9 {
		t.Fatalf("goose versions = %v, %v", versions, err)
	}
	var kept bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pl_calendars WHERE id = '01keep0000000000000000000a')`).Scan(&kept); err != nil || !kept {
		t.Fatalf("data kept = %v, %v", kept, err)
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatalf("second Prepare: %v", err)
	}
}

/* migrationsUpTo is the migration files 1..last, a database as it was before the later ones. */
func migrationsUpTo(t *testing.T, last int) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	for v := 1; v <= last; v++ {
		names, _ := fs.Glob(migrations.FS, fmt.Sprintf("%05d_*.sql", v))
		if len(names) != 1 {
			t.Fatalf("migration %d: files %v", v, names)
		}
		body, err := fs.ReadFile(migrations.FS, names[0])
		if err != nil {
			t.Fatal(err)
		}
		out[names[0]] = &fstest.MapFile{Data: body}
	}
	return out
}

func waitFor(t *testing.T, ok func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func freshDatabase(t *testing.T, ctx context.Context, adminURL, name string) *pgxpool.Pool {
	t.Helper()
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	for _, q := range []string{"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name} {
		if _, err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	pc, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	pc.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// TestIntegrationTodoRemovalMigration runs 00006 up, down and up again, on an empty database and
// on one that holds the data it deletes. Up drops the to-do tables, the event status, the
// due-date switch and the "due soon" notifications and leaves everything else; down brings the
// shapes back, without the data.
func TestIntegrationTodoRemovalMigration(t *testing.T) {
	ctx := context.Background()
	const before = 5
	for _, tc := range []struct {
		name     string
		withData bool
	}{{"myworld_plan_it_todo_empty", false}, {"myworld_plan_it_todo_data", true}} {
		pool := freshDatabase(t, ctx, adminURL(t), tc.name)
		count := func(q string, args ...any) int {
			t.Helper()
			var n int
			if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
				t.Fatalf("%s: %s: %v", tc.name, q, err)
			}
			return n
		}
		/* tables + columns + indexes + constraints of the removed shape that exist right now */
		shape := func() int {
			return count(`SELECT (SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema()
					AND table_name IN ('pl_event_todos', 'pl_todo_notification_logs'))
				+ (SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema()
					AND (table_name::text, column_name::text) IN (('pl_events', 'status'), ('pl_user_settings', 'due_date_notification_yn')))
				+ (SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema()
					AND indexname IN ('idx_pl_event_todos_event_id_sort_order', 'idx_pl_event_todos_due_date'))
				+ (SELECT count(*) FROM pg_constraint WHERE conname IN ('pl_event_todos_pkey', 'pl_todo_notification_logs_pkey',
					'uq_pl_todo_notification_logs_todo_user_date'))`)
		}
		const fullShape = 2 + 2 + 2 + 3
		kept := func(when string) {
			t.Helper()
			if !tc.withData {
				return
			}
			if n := count(`SELECT (SELECT count(*) FROM pl_calendars) + (SELECT count(*) FROM pl_events WHERE title = '지어낸 일정')
				+ (SELECT count(*) FROM pl_event_comments) + (SELECT count(*) FROM pl_user_settings WHERE show_holidays_yn = 'N')
				+ (SELECT count(*) FROM pl_notifications WHERE title = '내일 일정') + (SELECT count(*) FROM pl_event_notification_logs)`); n != 6 {
				t.Fatalf("%s: %s: rows that must stay = %d, want 6", tc.name, when, n)
			}
			if n := count(`SELECT count(*) FROM pl_notifications WHERE title = '마감 임박'`); n != 0 {
				t.Fatalf("%s: %s: due-soon notifications left: %d", tc.name, when, n)
			}
		}

		if err := pgdb.Migrate(ctx, pool, migrationsUpTo(t, before), VersionTable); err != nil {
			t.Fatal(err)
		}
		if n := shape(); n != fullShape {
			t.Fatalf("%s: shape before = %d", tc.name, n)
		}
		if tc.withData {
			for _, q := range []string{
				`INSERT INTO pl_calendars (id, calendar_name, color, owner_id, invite_code, use_yn) VALUES ('01mgcal0000000000000000000', '지어낸 캘린더', '#000', '01mgusr0000000000000000000', 'MIGRTEST', 'Y')`,
				`INSERT INTO pl_events (id, calendar_id, title, start_dt, end_dt, all_day_yn, status) VALUES ('01mgevt0000000000000000000', '01mgcal0000000000000000000', '지어낸 일정', '2026-12-26 10:00:00', '2026-12-26 11:00:00', 'N', 'IN_PROGRESS')`,
				`INSERT INTO pl_event_comments (id, event_id, content) VALUES ('01mgcmt0000000000000000000', '01mgevt0000000000000000000', '지어낸 댓글')`,
				`INSERT INTO pl_event_todos (id, event_id, content, done_yn, due_date, sort_order) VALUES ('01mgtod0000000000000000000', '01mgevt0000000000000000000', '지어낸 할 일', 'N', '2026-12-26', 0)`,
				`INSERT INTO pl_todo_notification_logs (id, todo_id, user_id, notified_date) VALUES ('01mgtlg0000000000000000000', '01mgtod0000000000000000000', '01mgusr0000000000000000000', '2026-12-25')`,
				`INSERT INTO pl_event_notification_logs (id, event_id, user_id, notified_date) VALUES ('01mgelg0000000000000000000', '01mgevt0000000000000000000', '01mgusr0000000000000000000', '2026-12-25')`,
				`INSERT INTO pl_user_settings (id, user_id, show_holidays_yn, show_anniversaries_yn, show_period_yn, due_date_notification_yn) VALUES ('01mgset0000000000000000000', '01mgusr0000000000000000000', 'N', 'Y', 'Y', 'N')`,
				`INSERT INTO pl_notifications (id, user_id, title, body, event_id, read_yn) VALUES ('01mgnt10000000000000000000', '01mgusr0000000000000000000', '마감 임박', '내일 마감: 지어낸 할 일', '01mgevt0000000000000000000', 'N')`,
				`INSERT INTO pl_notifications (id, user_id, title, body, event_id, read_yn) VALUES ('01mgnt20000000000000000000', '01mgusr0000000000000000000', '내일 일정', '내일 일정: 지어낸 일정', '01mgevt0000000000000000000', 'N')`,
			} {
				if _, err := pool.Exec(ctx, q); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}
		}

		/* up */
		if err := Prepare(ctx, pool); err != nil {
			t.Fatalf("%s: up: %v", tc.name, err)
		}
		if n := shape(); n != 0 {
			t.Fatalf("%s: shape after up = %d", tc.name, n)
		}
		kept("after up")

		/* down: the shapes are back, the data is not */
		db := stdlib.OpenDBFromPool(pool)
		provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName(VersionTable))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := provider.DownTo(ctx, before); err != nil {
			t.Fatalf("%s: down: %v", tc.name, err)
		}
		_ = db.Close()
		if n := shape(); n != fullShape {
			t.Fatalf("%s: shape after down = %d", tc.name, n)
		}
		kept("after down")
		if n := count(`SELECT (SELECT count(*) FROM pl_event_todos) + (SELECT count(*) FROM pl_todo_notification_logs)
			+ (SELECT count(*) FROM pl_events WHERE status <> 'TODO') + (SELECT count(*) FROM pl_user_settings WHERE due_date_notification_yn IS NOT NULL)`); n != 0 {
			t.Fatalf("%s: down must not bring data back: %d", tc.name, n)
		}
		/* the restored tables take rows of the old shape */
		for _, q := range []string{
			`INSERT INTO pl_event_todos (id, event_id, content, done_yn, due_date, sort_order) VALUES ('01mgtod0000000000000000001', '01mgevt0000000000000000000', '지어낸 할 일', 'N', '2026-12-26', 0)`,
			`INSERT INTO pl_todo_notification_logs (id, todo_id, user_id, notified_date) VALUES ('01mgtlg0000000000000000001', '01mgtod0000000000000000001', '01mgusr0000000000000000000', '2026-12-25')`,
		} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatalf("%s: %s: %v", tc.name, q, err)
			}
		}

		/* up again */
		if err := Prepare(ctx, pool); err != nil {
			t.Fatalf("%s: second up: %v", tc.name, err)
		}
		if n := shape(); n != 0 {
			t.Fatalf("%s: shape after the second up = %d", tc.name, n)
		}
		kept("after the second up")
		files, _ := fs.Glob(migrations.FS, "*.sql")
		if n := count(`SELECT max(version_id) FROM ` + VersionTable); n != len(files) {
			t.Fatalf("%s: version %d", tc.name, n)
		}
		if tc.withData {
			/* the service reads and edits the migrated event */
			services := Build(pool, platform.Config{StorageLocalDir: t.TempDir()})
			e, err := services.Event.Get(ctx, "01mgevt0000000000000000000", "01mgusr0000000000000000000")
			if err == nil {
				t.Fatalf("%s: a non-member read the event %v", tc.name, e)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO pl_calendar_members (id, calendar_id, user_id, member_role) VALUES ('01mgmem0000000000000000000', '01mgcal0000000000000000000', '01mgusr0000000000000000000', 'OWNER')`); err != nil {
				t.Fatal(err)
			}
			if e, err = services.Event.Get(ctx, "01mgevt0000000000000000000", "01mgusr0000000000000000000"); err != nil || e.Title != "지어낸 일정" {
				t.Fatalf("%s: migrated event %v, %v", tc.name, e, err)
			}
			title := "고친 일정"
			if e, err = services.Event.Update(ctx, "01mgevt0000000000000000000", event.UpdateRequest{Title: &title}, "01mgusr0000000000000000000"); err != nil || e.Title != title {
				t.Fatalf("%s: editing the migrated event %v, %v", tc.name, e, err)
			}
			if err := services.Event.Delete(ctx, "01mgevt0000000000000000000", "01mgusr0000000000000000000"); err != nil {
				t.Fatalf("%s: deleting the migrated event: %v", tc.name, err)
			}
			if n := count(`SELECT (SELECT count(*) FROM pl_events) + (SELECT count(*) FROM pl_event_comments)`); n != 0 {
				t.Fatalf("%s: rows left after deleting the event: %d", tc.name, n)
			}
		}
	}
}

/* fakeS3 is S3-compatible storage in memory. onPut runs once a key is stored; false fails the call and takes the key away. */
type fakeS3 struct {
	mu    sync.Mutex
	files map[string][]byte
	onPut func(r *http.Request, key string) bool
}

func (f *fakeS3) set(onPut func(*http.Request, string) bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onPut = onPut
}

func (f *fakeS3) keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(maps.Keys(f.files))
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/photos"), "/")
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == http.MethodPut:
		f.files[key] = body
		if onPut := f.onPut; onPut != nil {
			f.mu.Unlock()
			ok := onPut(r, key)
			f.mu.Lock()
			if !ok {
				delete(f.files, key)
				w.WriteHeader(http.StatusInternalServerError)
			}
		}
	case r.Method == http.MethodDelete:
		delete(f.files, key)
		w.WriteHeader(http.StatusNoContent)
	case key == "":
		_, _ = io.WriteString(w, "<ListBucketResult>")
		for k := range f.files {
			if strings.HasPrefix(k, r.URL.Query().Get("prefix")) {
				_, _ = io.WriteString(w, "<Contents><Key>"+k+"</Key></Contents>")
			}
		}
		_, _ = io.WriteString(w, "</ListBucketResult>")
	default:
		data, ok := f.files[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = w.Write(data)
	}
}

// TestIntegrationUnfinishedUploads covers uploads that do not end well: no new file stays, a failed
// replace keeps the photo that was there, and day photos and gifticons share the upload slots.
func TestIntegrationUnfinishedUploads(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_unfinished")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeS3{files: map[string][]byte{}}
	storage := httptest.NewServer(store)
	defer storage.Close()
	router := Router(Build(pool, platform.Config{StorageEndpoint: storage.URL, StorageRegion: "local", StorageBucket: "photos"}), guard)
	var running sync.WaitGroup
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		running.Add(1)
		defer running.Done()
		router.ServeHTTP(w, r)
	}))
	defer srv.Close()
	c := client{t: t, url: srv.URL}
	owner := authheader.User{ID: "01itunow000000000000000000", Role: authheader.RoleUser}
	c.call(owner, "POST", "/api/v1/plan/membership/join", nil, 200)
	calID := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "사진"}, 200))["id"].(string)
	base := "/api/v1/plan/calendars/" + calID
	day := base + "/days/2026-12-14/photos"
	oldImage := testImage("png", 20, 10)
	photo := data(c.upload(owner, "POST", day, oldImage, 200))
	photoPath := base + "/photos/" + photo["id"].(string)
	before := store.keys()
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE FUNCTION it_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'made up failure'; END $$`)
	contentType, body := photoForm(testImage("jpeg", 30, 40))

	/* cutOff ends the client's request once the storage has the original and before it answers. */
	cutOff := func(method, path string) {
		t.Helper()
		reqCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		var stored atomic.Bool
		store.set(func(r *http.Request, _ string) bool {
			stored.Store(true)
			cancel()
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
				t.Error("the storage call outlived its request")
			}
			return true
		})
		defer store.set(nil)
		req, _ := http.NewRequestWithContext(reqCtx, method, c.url+path, strings.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		req.Header.Set(authheader.HeaderUserID, owner.ID)
		req.Header.Set(authheader.HeaderUserRole, owner.Role)
		if res, err := http.DefaultClient.Do(req); err == nil {
			_ = res.Body.Close()
			t.Fatalf("%s %s answered %d", method, path, res.StatusCode)
		}
		running.Wait()
		if !stored.Load() {
			t.Fatalf("%s %s ended before the storage call", method, path)
		}
	}
	send := func(method, path string) { c.form(owner, method, path, contentType, strings.NewReader(body), 500) }

	for _, u := range []struct{ name, method, path, table string }{
		{"upload", "POST", day, "pl_day_photo_logs"},
		{"replace", "PUT", photoPath, "pl_day_photo_logs"},
		{"gifticon", "POST", base + "/gifticons", "pl_gifticons"},
	} {
		check := func(when string) {
			t.Helper()
			if got := store.keys(); !slices.Equal(got, before) {
				t.Errorf("%s, %s: files %v, want %v", u.name, when, got, before)
			}
			photos := list(c.call(owner, "GET", day, nil, 200))
			if len(photos) != 1 || photos[0].(map[string]any)["imageUrl"] != photo["imageUrl"] {
				t.Errorf("%s, %s: photos %v", u.name, when, photos)
			}
			if resp, got := c.raw(owner, photo["imageUrl"].(string)); resp.StatusCode != 200 || !bytes.Equal(got, oldImage) {
				t.Errorf("%s, %s: the photo that was there: %d", u.name, when, resp.StatusCode)
			}
		}
		cutOff(u.method, u.path)
		check("cut off after the original")

		store.set(func(_ *http.Request, key string) bool { return !strings.HasSuffix(key, "/thumbnail") })
		send(u.method, u.path)
		store.set(nil)
		check("thumbnail not stored")

		exec(`CREATE TRIGGER it_fail BEFORE INSERT ON ` + u.table + ` FOR EACH ROW EXECUTE FUNCTION it_fail()`)
		send(u.method, u.path)
		exec(`DROP TRIGGER it_fail ON ` + u.table)
		check("row not written")
	}

	/* A failed commit: a replace looks at the row again; a new photo's files stay, since the row may be there. */
	exec(`CREATE CONSTRAINT TRIGGER it_fail AFTER INSERT ON pl_day_photo_logs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION it_fail()`)
	send("PUT", photoPath)
	if got := store.keys(); !slices.Equal(got, before) {
		t.Errorf("replace, commit failed: files %v, want %v", got, before)
	}
	send("POST", day)
	if got := store.keys(); len(got) != len(before)+2 {
		t.Errorf("upload, commit failed: files %v", got)
	}
	exec(`DROP TRIGGER it_fail ON pl_day_photo_logs`)

	replaced := data(c.form(owner, "PUT", photoPath, contentType, strings.NewReader(body), 200))
	if resp, _ := c.raw(owner, replaced["imageUrl"].(string)); resp.StatusCode != 200 || replaced["imageUrl"] != photoPath+"/original?v=2" {
		t.Errorf("replace after the failures: %d %v", resp.StatusCode, replaced)
	}

	/* The connection of one replace dies while it stores its files, and another replace of the photo
	   finishes meanwhile under the same version: the first must not remove the files of the second. */
	other := testImage("png", 50, 60)
	store.set(func(_ *http.Request, key string) bool {
		if strings.HasSuffix(key, "/thumbnail") {
			store.set(nil)
			exec(`SELECT pg_terminate_backend(pid) FROM pg_locks WHERE locktype = 'advisory' AND pid <> pg_backend_pid()
				AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`)
			c.upload(owner, "PUT", photoPath, other, 200)
		}
		return true
	})
	send("PUT", photoPath)
	if resp, got := c.raw(owner, photoPath+"/original?v=3"); resp.StatusCode != 200 || !bytes.Equal(got, other) {
		t.Errorf("after two replaces at once: %d, %d bytes", resp.StatusCode, len(got))
	}

	/* One user's three slots, taken by all three kinds of upload with unfinished bodies. */
	var rest []*io.PipeWriter
	for _, u := range [][2]string{{"POST", day}, {"PUT", photoPath}, {"POST", base + "/gifticons"}} {
		pr, pw := io.Pipe()
		rest = append(rest, pw)
		req, _ := http.NewRequest(u[0], c.url+u[1], pr)
		req.Header.Set("Content-Type", contentType)
		req.Header.Set(authheader.HeaderUserID, owner.ID)
		req.Header.Set(authheader.HeaderUserRole, owner.Role)
		go func() {
			if res, err := http.DefaultClient.Do(req); err == nil {
				_ = res.Body.Close()
			}
		}()
	}
	/* A form without a file is PLAN046 while a slot is free. */
	try := func(method, path string) (int, string) {
		req, _ := http.NewRequest(method, c.url+path, strings.NewReader("--x--\r\n"))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
		req.Header.Set(authheader.HeaderUserID, owner.ID)
		req.Header.Set(authheader.HeaderUserRole, owner.Role)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		if res.StatusCode == 503 && (res.Header.Get("Retry-After") != "3" || !bytes.Contains(raw, []byte("PLAN055"))) {
			t.Fatalf("no slot free: %v %s", res.Header, raw)
		}
		return res.StatusCode, string(raw)
	}
	waitFor(t, func() bool { s, _ := try("POST", day); return s == 503 }, "three slots taken")
	for _, u := range [][2]string{{"PUT", photoPath}, {"POST", base + "/gifticons"}} {
		if s, raw := try(u[0], u[1]); s != 503 {
			t.Errorf("%s %s with no slot free: %d %s", u[0], u[1], s, raw)
		}
	}
	c.call(owner, "GET", day, nil, 200)
	for _, pw := range rest {
		_ = pw.CloseWithError(io.ErrClosedPipe)
	}
	waitFor(t, func() bool { s, _ := try("POST", day); return s == 400 }, "a slot free again")
}

/* lostAnswer handles the request to its end but breaks the connection instead of answering. */
type lostAnswer struct{ http.ResponseWriter }

func (l lostAnswer) Unwrap() http.ResponseWriter { return l.ResponseWriter }
func (l lostAnswer) WriteHeader(int)             { panic(http.ErrAbortHandler) }
func (l lostAnswer) Write(p []byte) (int, error) { panic(http.ErrAbortHandler) }

// TestIntegrationUploadKey sends the same upload more than once, as a client that got no answer
// does: day photos and gifticons are stored once per calendar, user and uploadKey, with one set of
// files, and every one of the requests gets the stored one as its answer.
func TestIntegrationUploadKey(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_upload_key")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeS3{files: map[string][]byte{}}
	storage := httptest.NewServer(store)
	defer storage.Close()
	services := Build(pool, platform.Config{StorageEndpoint: storage.URL, StorageRegion: "local", StorageBucket: "photos"})
	router := Router(services, guard)
	var loseAnswer atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if loseAnswer.Load() {
			w = lostAnswer{w}
		}
		router.ServeHTTP(w, r)
	}))
	defer srv.Close()

	owner := authheader.User{ID: "01itukow000000000000000000", Role: authheader.RoleUser}
	member := authheader.User{ID: "01itukmb000000000000000000", Role: authheader.RoleUser}
	outsider := authheader.User{ID: "01itukot000000000000000000", Role: authheader.RoleUser}
	const calendars = "/api/v1/plan/calendars"
	setup := client{t: t, url: srv.URL}
	for _, u := range []authheader.User{owner, member, outsider} {
		setup.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
	}

	image := testImage("png", 20, 10)
	/* form is an upload whose key comes after the file; without a key when key is nil. */
	form := func(key *string) (contentType, body string) {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		fw, _ := mw.CreateFormFile("file", "photo")
		_, _ = fw.Write(image)
		if key != nil {
			_ = mw.WriteField("uploadKey", *key)
		}
		_ = mw.Close()
		return mw.FormDataContentType(), b.String()
	}
	send := func(t *testing.T, u authheader.User, path string, key *string, want int) map[string]any {
		t.Helper()
		contentType, body := form(key)
		return client{t: t, url: srv.URL}.form(u, "POST", path, contentType, strings.NewReader(body), want)
	}
	count := func(t *testing.T, q string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	newCalendar := func(t *testing.T) string {
		c := client{t: t, url: srv.URL}
		cal := data(c.call(owner, "POST", calendars, map[string]any{"calendarName": "다시 보냄"}, 200))
		c.call(member, "POST", calendars+"/join", map[string]any{"inviteCode": cal["inviteCode"]}, 200)
		return cal["id"].(string)
	}
	key := func(s string) *string { return &s }

	for _, kind := range []struct {
		name, path, table, remove, files string
		logs                             bool
		save                             func(calID string, data []byte, key *string) (string, error)
	}{
		{"photo", "/days/2026-12-14/photos", "pl_day_photos", "/photos/", "plan/day-photos/", true,
			func(calID string, data []byte, key *string) (string, error) {
				out, err := services.DayPhoto.Upload(ctx, calID, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), data, key, owner.ID)
				return out.ID, err
			}},
		{"gifticon", "/gifticons", "pl_gifticons", "/gifticons/", "plan/gifticons/", false,
			func(calID string, data []byte, key *string) (string, error) {
				out, err := services.Gifticon.Upload(ctx, calID, gifticon.Details{}, data, key, owner.ID)
				return out.ID, err
			}},
	} {
		/* stored checks the calendar's rows, UPLOAD history and files: n uploads, each with an original and a thumbnail. */
		stored := func(t *testing.T, calID string, n int) {
			t.Helper()
			if got := count(t, `SELECT count(*) FROM `+kind.table+` WHERE calendar_id = $1`, calID); got != n {
				t.Errorf("%d rows, want %d", got, n)
			}
			if kind.logs {
				if got := count(t, `SELECT count(*) FROM pl_day_photo_logs WHERE calendar_id = $1 AND action_code = 'UPLOAD'`, calID); got != n {
					t.Errorf("%d history rows, want %d", got, n)
				}
			}
			files := 0
			for _, k := range store.keys() {
				if strings.HasPrefix(k, kind.files+calID+"/") {
					files++
				}
			}
			if files != 2*n {
				t.Errorf("%d files, want %d", files, 2*n)
			}
		}

		t.Run(kind.name+" sent again after a lost answer", func(t *testing.T) {
			calID := newCalendar(t)
			path := calendars + "/" + calID + kind.path
			contentType, body := form(key("lost-1"))
			loseAnswer.Store(true)
			status := setup.send(owner, request{"POST", path, contentType, body})
			loseAnswer.Store(false)
			if status != 0 {
				t.Fatalf("answered %d", status)
			}
			stored(t, calID, 1)
			again := data(send(t, owner, path, key("lost-1"), 200))
			if again["id"] == "" || again["id"] == nil || has(again, "uploadKey") {
				t.Errorf("answer %v", again)
			}
			if third := data(send(t, owner, path, key("lost-1"), 200)); fmt.Sprint(third) != fmt.Sprint(again) {
				t.Errorf("answers differ: %v / %v", again, third)
			}
			stored(t, calID, 1)
		})

		t.Run(kind.name+" ten at once", func(t *testing.T) {
			const n = 10
			calID := newCalendar(t)
			if kind.name == "gifticon" {
				/* One place is left in the box, so the nine others must not be refused as PLAN053. */
				fillBox(t, ctx, pool, calID, owner.ID, gifticon.MaxUnused-1)
			}
			/* Nobody goes on before all ten have an original stored: all have passed the first look. */
			var arrived atomic.Int32
			all := make(chan struct{})
			store.set(func(_ *http.Request, k string) bool {
				if strings.HasSuffix(k, "/original") && arrived.Add(1) == n {
					close(all)
				}
				select {
				case <-all:
					return true
				case <-time.After(20 * time.Second):
					return false
				}
			})
			defer store.set(nil)
			/* Past the handler: over HTTP one user has three upload slots. */
			ids, errs := make([]string, n), make([]error, n)
			var wg sync.WaitGroup
			for i := range n {
				wg.Go(func() { ids[i], errs[i] = kind.save(calID, image, key("ten")) })
			}
			wg.Wait()
			for i := range n {
				if errs[i] != nil || ids[i] == "" || ids[i] != ids[0] {
					t.Errorf("upload %d: %q, %v (first %q)", i, ids[i], errs[i], ids[0])
				}
			}
			if kind.name == "gifticon" {
				if _, err := pool.Exec(ctx, `DELETE FROM pl_gifticons WHERE calendar_id = $1 AND id LIKE 'full%'`, calID); err != nil {
					t.Fatal(err)
				}
			}
			stored(t, calID, 1)
			if resp, got := setup.raw(owner, calendars+"/"+calID+kind.remove+ids[0]+"/original"); resp.StatusCode != 200 || !bytes.Equal(got, image) {
				t.Errorf("the stored image: %d, %d bytes", resp.StatusCode, len(got))
			}
		})

		t.Run(kind.name+" of another user or calendar", func(t *testing.T) {
			calID, other := newCalendar(t), newCalendar(t)
			first := data(send(t, owner, calendars+"/"+calID+kind.path, key("same"), 200))["id"]
			second := data(send(t, member, calendars+"/"+calID+kind.path, key("same"), 200))["id"]
			third := data(send(t, owner, calendars+"/"+other+kind.path, key("same"), 200))["id"]
			if first == second || first == third {
				t.Errorf("ids %v %v %v", first, second, third)
			}
			if got := send(t, outsider, calendars+"/"+calID+kind.path, key("same"), 403); got["code"] != "PLAN002" {
				t.Errorf("outsider: %v", got)
			}
			stored(t, calID, 2)
			stored(t, other, 1)
		})

		t.Run(kind.name+" deleted, then sent again", func(t *testing.T) {
			calID := newCalendar(t)
			path := calendars + "/" + calID + kind.path
			first := data(send(t, owner, path, key("back"), 200))["id"].(string)
			client{t: t, url: srv.URL}.call(owner, "DELETE", calendars+"/"+calID+kind.remove+first, nil, 200)
			if again := data(send(t, owner, path, key("back"), 200))["id"]; again == first {
				t.Errorf("the deleted one came back: %v", again)
			}
			if got := count(t, `SELECT count(*) FROM `+kind.table+` WHERE calendar_id = $1`, calID); got != 1 {
				t.Errorf("%d rows", got)
			}
		})

		t.Run(kind.name+" without a key, and with bad ones", func(t *testing.T) {
			calID := newCalendar(t)
			path := calendars + "/" + calID + kind.path
			if a, b := data(send(t, owner, path, nil, 200))["id"], data(send(t, owner, path, nil, 200))["id"]; a == b {
				t.Errorf("two uploads without a key are one: %v", a)
			}
			for _, bad := range []string{"", "a b", "a_b", "키", "a\x00", strings.Repeat("k", 65)} {
				if got := send(t, owner, path, &bad, 400); got["code"] != "COMMON400" {
					t.Errorf("%q: %v", bad, got)
				}
			}
			stored(t, calID, 2)
			send(t, owner, path, key(strings.Repeat("k", 64)), 200)
			stored(t, calID, 3)
		})

		t.Run(kind.name+" stored after a failed try", func(t *testing.T) {
			calID := newCalendar(t)
			path := calendars + "/" + calID + kind.path
			store.set(func(_ *http.Request, k string) bool { return !strings.HasSuffix(k, "/thumbnail") })
			send(t, owner, path, key("second-try"), 500)
			store.set(nil)
			stored(t, calID, 0)
			send(t, owner, path, key("second-try"), 200)
			stored(t, calID, 1)
		})
	}

	/* Two dates have two day locks, so only the index stands between the two uploads. */
	t.Run("photo on two dates at once", func(t *testing.T) {
		calID := newCalendar(t)
		type answer struct {
			out dayphoto.PhotoResponse
			err error
		}
		answers := make(chan answer, 2)
		err := platform.InTx(ctx, pool, func(tx platform.DB) error {
			/* The first upload stops at its history row, its photo written but not committed. */
			if _, err := tx.Exec(ctx, `LOCK TABLE pl_day_photo_logs IN SHARE MODE`); err != nil {
				return err
			}
			waiting := func(event string) func() bool {
				return func() bool {
					var ok bool
					_ = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database()
						AND wait_event_type = 'Lock' AND wait_event = $1)`, event).Scan(&ok)
					return ok
				}
			}
			for i, event := range []string{"relation", "transactionid"} {
				go func() {
					out, err := services.DayPhoto.Upload(ctx, calID, time.Date(2026, 12, 14+i, 0, 0, 0, 0, time.UTC), image, key("two-dates"), owner.ID)
					answers <- answer{out, err}
				}()
				waitFor(t, waiting(event), "upload "+fmt.Sprint(i+1)+" waits")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		a, b := <-answers, <-answers
		if a.err != nil || b.err != nil || a.out.ID != b.out.ID || jtime.FormatDate(time.Time(b.out.Date)) != "2026-12-14" {
			t.Errorf("answers %+v / %+v", a, b)
		}
		rows := count(t, `SELECT count(*) FROM pl_day_photos WHERE calendar_id = $1`, calID)
		history := count(t, `SELECT count(*) FROM pl_day_photo_logs WHERE calendar_id = $1`, calID)
		files := slices.DeleteFunc(store.keys(), func(k string) bool { return !strings.HasPrefix(k, "plan/day-photos/"+calID+"/") })
		if rows != 1 || history != 1 || len(files) != 2 || !strings.Contains(files[0], "/"+a.out.ID+"/") {
			t.Errorf("%d rows, %d history rows, files %v", rows, history, files)
		}
	})

	t.Run("gifticon that took the last place", func(t *testing.T) {
		calID := newCalendar(t)
		path := calendars + "/" + calID + "/gifticons"
		fillBox(t, ctx, pool, calID, owner.ID, gifticon.MaxUnused-1)
		last := data(send(t, owner, path, key("last"), 200))["id"]
		if again := data(send(t, owner, path, key("last"), 200))["id"]; again != last {
			t.Errorf("sent again: %v, want %v", again, last)
		}
		if got := send(t, owner, path, key("one-more"), 409); got["code"] != "PLAN053" {
			t.Errorf("one more: %v", got)
		}
	})
}

/* fillBox adds n unused gifticons without files to the calendar. */
func fillBox(t *testing.T, ctx context.Context, pool *pgxpool.Pool, calID, userID string, n int) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO pl_gifticons (id, calendar_id, uploader_id, content_type, byte_size, width, height, image_version, create_dt)
		SELECT 'full' || right($1::varchar, 18) || lpad(n::text, 4, '0'), $1::varchar, $2::varchar, 'image/png', 1, 1, 1, 1, now()
		FROM generate_series(1, $3::int) n`, calID, userID, n); err != nil {
		t.Fatal(err)
	}
}

// TestIntegrationUploadKeyMigration runs 00008 up, down and up again over rows that were there
// before: they stay, with no key, and any number of them without one is allowed.
func TestIntegrationUploadKeyMigration(t *testing.T) {
	ctx := context.Background()
	const before = 7
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_upload_key_mig")
	if err := pgdb.Migrate(ctx, pool, migrationsUpTo(t, before), VersionTable); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO pl_calendars (id, calendar_name, color, owner_id, invite_code, use_yn) VALUES ('01ukcal0000000000000000000', '지어낸 캘린더', '#000', '01ukusr0000000000000000000', 'UKMIGTST', 'Y')`,
		`INSERT INTO pl_day_photos (id, calendar_id, photo_date, uploader_id, content_type, byte_size, width, height, image_version, cover_yn, create_dt)
			SELECT '01ukpho' || n, '01ukcal0000000000000000000', '2026-12-14', '01ukusr0000000000000000000', 'image/png', 1, 1, 1, 1, 'N', now() FROM generate_series(1, 2) n`,
		`INSERT INTO pl_gifticons (id, calendar_id, uploader_id, content_type, byte_size, width, height, image_version, create_dt)
			SELECT '01ukgif' || n, '01ukcal0000000000000000000', '01ukusr0000000000000000000', 'image/png', 1, 1, 1, 1, now() FROM generate_series(1, 2) n`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	/* check counts the new columns and indexes, and the rows that must stay. */
	check := func(when string, shape int) {
		t.Helper()
		var columns, indexes, rows int
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name IN ('pl_day_photos', 'pl_gifticons')
				AND column_name = 'upload_key' AND is_nullable = 'YES'),
			(SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname IN
				('uq_pl_day_photos_calendar_id_uploader_id_upload_key', 'uq_pl_gifticons_calendar_id_uploader_id_upload_key')),
			(SELECT count(*) FROM pl_day_photos) + (SELECT count(*) FROM pl_gifticons)`).Scan(&columns, &indexes, &rows); err != nil {
			t.Fatal(err)
		}
		if columns != shape || indexes != shape || rows != 4 {
			t.Fatalf("%s: %d columns, %d indexes, %d rows", when, columns, indexes, rows)
		}
	}
	up := func(when string) {
		t.Helper()
		if err := Prepare(ctx, pool); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		check(when, 2)
		var keys int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(upload_key) FROM pl_day_photos) + (SELECT count(upload_key) FROM pl_gifticons)`).Scan(&keys); err != nil || keys != 0 {
			t.Fatalf("%s: %d old rows have a key, %v", when, keys, err)
		}
	}
	check("before", 0)
	up("up")
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName(VersionTable))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE pl_day_photos SET upload_key = 'k-' || id`); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, before); err != nil {
		t.Fatal(err)
	}
	check("down", 0)
	up("up again")
}
