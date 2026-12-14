package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"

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
func list(m map[string]any) []any          { return m["data"].([]any) }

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
	if ev["virtual"] != false || ev["status"] != "TODO" || ev["creator"] != owner.ID || ev["allDayYn"] != "N" ||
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
	c.code(owner, "PUT", "/api/v1/plan/events/"+evID, map[string]any{"status": "LATER"}, 400, "PLAN014")
	moved := data(c.call(owner, "PUT", "/api/v1/plan/events/"+evID, map[string]any{"status": "IN_PROGRESS", "assigneeUserIds": []string{}}, 200))
	if moved["status"] != "IN_PROGRESS" || len(moved["assignees"].([]any)) != 0 || moved["title"] != "장보기" {
		t.Fatalf("moved %v", moved)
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
	if virtual[0]["id"] != firstOcc || virtual[0]["startDt"] != iso(tomorrow.Add(7*time.Hour)) || virtual[0]["status"] != "TODO" ||
		virtual[0]["assignees"].([]any)[0].(map[string]any)["nickname"] != "둘째" {
		t.Fatalf("first occurrence %v", virtual[0])
	}
	for i := 1; i < len(all); i++ {
		if all[i-1]["startDt"].(string) > all[i]["startDt"].(string) {
			t.Fatalf("not ordered by start: %v", all)
		}
	}

	/* EventServiceTest: outsiders are refused before anything is stored; a virtual occurrence
	   with no row yet has no comments and to-dos, and reading them stores nothing. */
	c.code(outsider, "PUT", "/api/v1/plan/events/"+firstOcc, map[string]any{"title": "x"}, 403, "PLAN002")
	c.code(outsider, "GET", "/api/v1/plan/events/"+firstOcc+"/comments", nil, 403, "PLAN002")
	if got := list(c.call(member, "GET", "/api/v1/plan/events/"+firstOcc+"/comments", nil, 200)); len(got) != 0 {
		t.Fatalf("comments of a virtual occurrence %v", got)
	}
	if got := list(c.call(member, "GET", "/api/v1/plan/events/"+firstOcc+"/todos", nil, 200)); len(got) != 0 {
		t.Fatalf("todos of a virtual occurrence %v", got)
	}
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

	/* To-dos on the second occurrence store it too. */
	secondOcc := ruleID + "~" + jtime.FormatDate(tomorrow.AddDate(0, 0, 7))
	td := data(c.call(owner, "POST", "/api/v1/plan/events/"+secondOcc+"/todos", map[string]any{"content": "물", "dueDate": jtime.FormatDate(tomorrow)}, 200))
	if td["sortOrder"] != float64(0) || td["doneYn"] != "N" || td["dueDate"] != jtime.FormatDate(tomorrow) {
		t.Fatalf("todo %v", td)
	}
	todoEvent := td["eventId"].(string)
	c.call(owner, "POST", "/api/v1/plan/events/"+todoEvent+"/todos", map[string]any{"content": "수건"}, 200)
	done := data(c.call(member, "PUT", "/api/v1/plan/events/"+todoEvent+"/todos/"+td["id"].(string), map[string]any{"doneYn": "Y"}, 200))
	if done["doneYn"] != "Y" || done["content"] != "물" {
		t.Fatalf("done %v", done)
	}
	if todos := list(c.call(member, "GET", "/api/v1/plan/events/"+todoEvent+"/todos", nil, 200)); len(todos) != 2 ||
		todos[1].(map[string]any)["sortOrder"] != float64(1) {
		t.Fatalf("todos %v", todos)
	}
	c.code(owner, "PUT", "/api/v1/plan/events/"+todoEvent+"/todos/nope", map[string]any{"doneYn": "Y"}, 404, "PLAN024")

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
	if def["notificationTime"] != "09:00:00" || def["dueDateNotificationYn"] != "Y" || def["defaultCycleLength"] != nil {
		t.Fatalf("defaults %v", def)
	}
	bad := c.code(owner, "PUT", "/api/v1/plan/settings", map[string]any{"defaultCycleLength": 70}, 400, "PLAN041")
	if bad["detail"] != "주기 길이는 15~60일 사이로 입력해주세요." {
		t.Fatalf("detail %v", bad["detail"])
	}
	saved := data(c.call(member, "PUT", "/api/v1/plan/settings", map[string]any{"showHolidaysYn": "N", "notificationTime": "07:30", "historyCycleCount": 3}, 200))
	if saved["showHolidaysYn"] != "N" || saved["showPeriodYn"] != "Y" || saved["notificationTime"] != "07:30:00" || saved["historyCycleCount"] != float64(3) {
		t.Fatalf("saved %v", saved)
	}
	if got := data(c.call(member, "GET", "/api/v1/plan/settings", nil, 200)); got["notificationTime"] != "07:30:00" {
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
	sub := map[string]any{"endpoint": "https://push.example.com/abc", "p256dh": "BCVx", "auth": "BTBZ"}
	c.call(owner, "POST", "/api/v1/plan/push/subscribe", sub, 200)
	c.call(owner, "POST", "/api/v1/plan/push/subscribe", sub, 200)
	if subs := list(c.call(owner, "GET", "/api/v1/plan/push/subscriptions", nil, 200)); len(subs) != 1 || subs[0].(map[string]any)["p256dhLen"] != float64(4) {
		t.Fatalf("subscriptions %v", subs)
	}

	/* Reminders: a to-do due tomorrow reaches its event's assignee inside their window, once. */
	if _, err := pool.Exec(ctx, `INSERT INTO pl_event_assignees (id, event_id, user_id) VALUES ('01itasg0000000000000000000', $1, $2)`, todoEvent, member.ID); err != nil {
		t.Fatal(err)
	}
	kstNow := time.Now().In(reminder.KST)
	dueDay := jtime.Day(kstNow.Year(), kstNow.Month(), kstNow.Day()).AddDate(0, 0, 1)
	if _, err := pool.Exec(ctx, `UPDATE pl_event_todos SET due_date = $2, done_yn = 'N' WHERE id = $1`, td["id"], dueDay); err != nil {
		t.Fatal(err)
	}
	at730 := func() time.Time {
		return time.Date(kstNow.Year(), kstNow.Month(), kstNow.Day(), 7, 32, 0, 0, reminder.KST)
	}
	sched := reminder.New(services.Notification.Reminders(), at730)
	for i, want := range []int{1, 0} {
		sent, err := sched.DueDates(ctx)
		if err != nil || sent != want {
			t.Fatalf("round %d: sent %d err %v", i, sent, err)
		}
	}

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
	c.call(member, "DELETE", "/api/v1/plan/membership/withdraw", nil, 200)
	c.call(member, "DELETE", "/api/v1/plan/membership/withdraw", nil, 404)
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
	req, _ := http.NewRequest(method, c.url+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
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
	flywayEra := fstest.MapFS{}
	for v := 1; v <= migrations.LastFlyway; v++ {
		names, _ := fs.Glob(migrations.FS, fmt.Sprintf("%05d_*.sql", v))
		body, err := fs.ReadFile(migrations.FS, names[0])
		if err != nil {
			t.Fatal(err)
		}
		flywayEra[names[0]] = &fstest.MapFile{Data: body}
	}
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
	if err != nil || len(versions) != 5 || versions[3] != 4 || versions[4] != 5 {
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
