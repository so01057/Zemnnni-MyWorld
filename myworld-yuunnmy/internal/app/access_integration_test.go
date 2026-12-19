package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
)

type itRequest struct {
	RequestID string  `json:"requestId"`
	UserID    string  `json:"userId"`
	Note      *string `json:"note"`
	Status    string  `json:"status"`
	DecidedBy *string `json:"decidedBy"`
}

type userCall = func(user, role, method, path string, body any, want int) string

/* admit has user ask for access and admin approve it, which makes user a member. */
func admit(t *testing.T, call userCall, admin, user, role string) itRequest {
	t.Helper()
	var asked struct {
		Data itRequest `json:"data"`
	}
	decode(t, call(user, role, http.MethodPost, "/access/requests", map[string]string{"note": "지어낸 소개 " + user}, http.StatusOK), &asked)
	var approved struct {
		Data itRequest `json:"data"`
	}
	decode(t, call(admin, "ADMIN", http.MethodPost, "/access/admin/requests/"+asked.Data.RequestID+"/approve", nil, http.StatusOK), &approved)
	if approved.Data.Status != "APPROVED" || approved.Data.UserID != user {
		t.Fatalf("approve %s = %+v", user, approved.Data)
	}
	return approved.Data
}

/*
accessFlow runs the request and approval rules against Postgres: ask, ask again, reject, ask after
the rejection, join refused before approval, approval making the member and opening the review API,
revoke closing it again, admin-only routes, and the policy rows 00004 added.
*/
func accessFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	srv := httptest.NewServer(New(ctx, pool, platform.Config{Storage: platform.StorageConfig{LocalDir: t.TempDir()}}).Handler)
	defer srv.Close()
	call := userCaller(t, srv.URL)
	const user, admin = "01JITACCESSUSER00000000000", "01JITACCESSADMIN0000000000"

	call("", "", http.MethodPost, "/access/requests", map[string]string{"note": "x"}, http.StatusUnauthorized)
	if !strings.Contains(call(user, "USER", http.MethodGet, "/access/requests/me", nil, http.StatusOK), `"status":"NONE"`) {
		t.Fatal("no request yet must answer NONE")
	}
	if !strings.Contains(call(user, "USER", http.MethodPost, "/access/requests", map[string]string{"note": strings.Repeat("가", 101)},
		http.StatusBadRequest), "ACCESS001") {
		t.Fatal("a 101-character note must answer ACCESS001")
	}
	var first, again struct {
		Data itRequest `json:"data"`
	}
	decode(t, call(user, "USER", http.MethodPost, "/access/requests", map[string]string{"note": "<b>지어낸</b> 사람"}, http.StatusOK), &first)
	decode(t, call(user, "USER", http.MethodPost, "/access/requests", map[string]string{"note": "고친 소개"}, http.StatusOK), &again)
	if first.Data.Status != "PENDING" || again.Data.RequestID != first.Data.RequestID || *again.Data.Note != "고친 소개" {
		t.Fatalf("ask = %+v, again = %+v", first.Data, again.Data)
	}
	id := first.Data.RequestID

	/* Only admins see and decide requests. */
	for _, p := range []struct{ method, path string }{
		{http.MethodGet, "/access/admin/requests"}, {http.MethodPost, "/access/admin/requests/" + id + "/approve"},
		{http.MethodPost, "/access/admin/requests/" + id + "/reject"}, {http.MethodGet, "/access/admin/members"},
		{http.MethodPost, "/access/admin/members/" + user + "/revoke"},
	} {
		call(user, "USER", p.method, p.path, nil, http.StatusForbidden)
	}
	if list := call(admin, "ADMIN", http.MethodGet, "/access/admin/requests", nil, http.StatusOK); !strings.Contains(list, id) ||
		!strings.Contains(list, "고친 소개") {
		t.Fatalf("pending list = %s", list)
	}
	call(admin, "ADMIN", http.MethodGet, "/access/admin/requests?status=WHATEVER", nil, http.StatusBadRequest)

	call(admin, "ADMIN", http.MethodPost, "/access/admin/requests/"+id+"/reject", nil, http.StatusOK)
	call(admin, "ADMIN", http.MethodPost, "/access/admin/requests/"+id+"/reject", nil, http.StatusConflict)
	call(admin, "ADMIN", http.MethodPost, "/access/admin/requests/01JNOSUCHREQUEST0000000000/approve", nil, http.StatusNotFound)
	if !strings.Contains(call(user, "USER", http.MethodGet, "/access/requests/me", nil, http.StatusOK), `"status":"REJECTED"`) {
		t.Fatal("me after reject must be REJECTED")
	}

	/* Before approval: join is refused, the review API too. */
	call(user, "USER", http.MethodPost, "/membership/join", nil, http.StatusForbidden)
	call(user, "USER", http.MethodPost, "/review/reviews", map[string]string{"storeName": "x"}, http.StatusForbidden)

	approved := admit(t, call, admin, user, "USER")
	if *approved.DecidedBy != admin {
		t.Fatalf("approved = %+v", approved)
	}
	me := call(user, "USER", http.MethodGet, "/access/requests/me", nil, http.StatusOK)
	if !strings.Contains(me, `"status":"APPROVED"`) || !strings.Contains(me, `"member":true`) {
		t.Fatalf("me after approval = %s", me)
	}
	call(user, "USER", http.MethodPost, "/access/requests", map[string]string{"note": "또"}, http.StatusConflict)
	call(user, "USER", http.MethodPost, "/review/reviews", map[string]any{"storeName": "지어낸 가게", "points": []string{"가상"},
		"menus": itMenus, "conceptId": itSeedConcept}, http.StatusCreated)
	if members := call(admin, "ADMIN", http.MethodGet, "/access/admin/members", nil, http.StatusOK); !strings.Contains(members, user) ||
		!strings.Contains(members, `"approvedAt":"`) {
		t.Fatalf("members = %s", members)
	}
	/* Already a member: a join by hand answers the guard's 409, and withdraw and status still work. */
	call(user, "USER", http.MethodPost, "/membership/join", nil, http.StatusConflict)
	call(user, "USER", http.MethodGet, "/membership/status", nil, http.StatusOK)

	call(admin, "ADMIN", http.MethodPost, "/access/admin/members/"+user+"/revoke", nil, http.StatusOK)
	call(admin, "ADMIN", http.MethodPost, "/access/admin/members/"+user+"/revoke", nil, http.StatusNotFound)
	call(user, "USER", http.MethodPost, "/review/reviews", map[string]string{"storeName": "x"}, http.StatusForbidden)
	call(user, "USER", http.MethodPost, "/membership/join", nil, http.StatusForbidden)
	if members := call(admin, "ADMIN", http.MethodGet, "/access/admin/members", nil, http.StatusOK); strings.Contains(members, user) {
		t.Fatalf("a revoked user is still listed: %s", members)
	}
	if !strings.Contains(call(admin, "ADMIN", http.MethodGet, "/access/admin/requests?status=REVOKED", nil, http.StatusOK), user) {
		t.Fatal("the revoked request must be listed as REVOKED")
	}
	call(admin, "ADMIN", http.MethodPost, "/access/admin/requests/"+id+"/approve", nil, http.StatusConflict)

	/* The policy rows 00004 added. */
	var level string
	if err := pool.QueryRow(ctx, `SELECT access_level FROM yu_access_policy WHERE path_pattern = '/api/v1/yuunnmy/access/admin/**'`).Scan(&level); err != nil ||
		level != "ADMIN" {
		t.Fatalf("admin policy row = %q, %v", level, err)
	}
	if err := pool.QueryRow(ctx, `SELECT access_level FROM yu_access_policy WHERE path_pattern = '/api/v1/yuunnmy/access/**'`).Scan(&level); err != nil ||
		level != "AUTHENTICATED" {
		t.Fatalf("access policy row = %q, %v", level, err)
	}
}
