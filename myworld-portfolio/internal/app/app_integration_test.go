package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"

	"github.com/so01057/Zemnnni-MyWorld/myworld-portfolio/internal/portfolio"
	"github.com/so01057/Zemnnni-MyWorld/myworld-portfolio/migrations"
)

// The integration tests run against a real Postgres. They need PORTFOLIO_IT_ADMIN_URL, an admin
// connection to a throwaway server (verify.sh e2e points it at the local stack's Postgres).
// Without it they are skipped, so plain `go test` stays fast and offline.
func adminURL(t *testing.T) string {
	u := os.Getenv("PORTFOLIO_IT_ADMIN_URL")
	if u == "" {
		t.Skip("PORTFOLIO_IT_ADMIN_URL not set")
	}
	return u
}

func TestIntegrationAPI(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_portfolio_it")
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
	srv := httptest.NewServer(Router(pool, guard))
	defer srv.Close()

	user := authheader.User{ID: "01ITUSER000000000000000000", Role: authheader.RoleUser}
	admin := authheader.User{ID: "01ITADMIN00000000000000000", Role: authheader.RoleAdmin}
	anon := authheader.User{}
	call := func(u authheader.User, method, path string, body any, want int) map[string]any {
		t.Helper()
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, srv.URL+path, rd)
		req.Header.Set("Content-Type", "application/json")
		if u.ID != "" {
			req.Header.Set(authheader.HeaderUserID, u.ID)
			req.Header.Set(authheader.HeaderUserRole, u.Role)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, raw)
		}
		out := map[string]any{}
		_ = json.Unmarshal(raw, &out)
		return out
	}

	call(anon, "GET", "/health", nil, 200)
	stacks := call(anon, "GET", "/api/v1/tech-stacks?keyword=a", nil, 200)["data"].([]any)
	if len(stacks) == 0 || len(stacks) > 50 {
		t.Fatalf("tech stack search returned %d rows", len(stacks))
	}
	if all := call(anon, "GET", "/api/v1/tech-stacks", nil, 200)["data"].([]any); len(all) != 51 {
		t.Fatalf("seeded tech stacks = %d, want 51", len(all))
	}
	call(anon, "GET", "/api/v1/codes/LINK_TYPE", nil, 200)

	call(anon, "GET", "/api/v1/portfolios", nil, 401)
	if code := call(user, "GET", "/api/v1/portfolios", nil, 403)["code"]; code != "COMMON109" {
		t.Fatalf("before joining: code %v", code)
	}
	if got := call(user, "GET", "/api/v1/membership/status", nil, 200)["data"]; got != false {
		t.Fatalf("status before join = %v", got)
	}
	call(user, "POST", "/api/v1/membership/join", nil, 200)
	if code := call(user, "POST", "/api/v1/membership/join", nil, 409)["code"]; code != "COMMON105" {
		t.Fatalf("second join code %v", code)
	}

	created := call(user, "POST", "/api/v1/portfolios", map[string]any{
		"portfolioName": "통합 테스트", "techStack": "Go",
		"links": []map[string]any{{"linkType": "GITHUB", "linkUrl": "https://github.com/x"}, {"linkUrl": " "}},
	}, 200)["data"].(map[string]any)
	id := created["id"].(string)
	if links := created["links"].([]any); len(links) != 1 {
		t.Fatalf("links = %v", links)
	}
	list := call(user, "GET", "/api/v1/portfolios", nil, 200)["data"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["formattedCreateDt"] == "" {
		t.Fatalf("list = %v", list)
	}
	call(user, "PUT", "/api/v1/portfolios/"+id, map[string]any{"portfolioName": "바꾼 이름"}, 200)
	call(user, "PATCH", "/api/v1/portfolios/"+id+"/toggle-status", nil, 200)
	got := call(user, "GET", "/api/v1/portfolios/"+id, nil, 200)["data"].(map[string]any)
	if got["portfolioName"] != "바꾼 이름" || got["useYn"] != "N" || len(got["links"].([]any)) != 1 {
		t.Fatalf("after update = %v", got)
	}
	call(user, "PUT", "/api/v1/portfolios/"+id, map[string]any{"subtitle": strings.Repeat("가", 201)}, 400)
	call(user, "GET", "/api/v1/portfolios/no-such-id", nil, 404)

	/* A blank optional field is cleared to NULL, null keeps the value, a blank name is refused. */
	optional := []string{"subtitle", "description", "techStack", "startDt", "endDt", "projectRole"}
	filled, blanks, nulls := map[string]any{}, map[string]any{}, map[string]any{}
	for _, f := range optional {
		filled[f], blanks[f], nulls[f] = "2026-01-02", "", nil
	}
	expectAll := func(step string, want any) {
		t.Helper()
		one := call(user, "GET", "/api/v1/portfolios/"+id, nil, 200)["data"].(map[string]any)
		listed := call(user, "GET", "/api/v1/portfolios", nil, 200)["data"].([]any)[0].(map[string]any)
		for _, f := range optional {
			if one[f] != want || listed[f] != want {
				t.Fatalf("%s: %s = %v (get), %v (list), want %v", step, f, one[f], listed[f], want)
			}
		}
	}
	call(user, "PUT", "/api/v1/portfolios/"+id, filled, 200)
	call(user, "PUT", "/api/v1/portfolios/"+id, nulls, 200)
	expectAll("after null", "2026-01-02")
	call(user, "PUT", "/api/v1/portfolios/"+id, blanks, 200)
	expectAll("after blank", nil)
	var nullRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pf_portfolios WHERE id = $1 AND num_nulls(subtitle, description,
		tech_stack, start_dt, end_dt, project_role) = 6`, id).Scan(&nullRows); err != nil || nullRows != 1 {
		t.Fatalf("cleared columns must be NULL: %d %v", nullRows, err)
	}
	if code := call(user, "PUT", "/api/v1/portfolios/"+id, map[string]any{"portfolioName": " "}, 400)["code"]; code != "COMMON400" {
		t.Fatalf("blank name on update: code %v", code)
	}

	/* Admin API: users are refused before any policy, grades in use cannot be deleted. */
	if code := call(user, "GET", "/api/v1/portfolio/admin/grades", nil, 403)["code"]; code != "COMMON106" {
		t.Fatalf("user on admin path: %v", code)
	}
	call(admin, "POST", "/api/v1/portfolio/admin/grades", map[string]any{"gradeCode": "VIP", "gradeName": "VIP", "priority": 10}, 200)
	call(admin, "POST", "/api/v1/portfolio/admin/grades", map[string]any{"gradeCode": "VIP", "gradeName": "VIP", "priority": 10}, 409)
	grades := call(admin, "GET", "/api/v1/portfolio/admin/grades", nil, 200)["data"].([]any)
	if len(grades) != 2 || grades[0].(map[string]any)["gradeCode"] != "MEMBER" {
		t.Fatalf("grades = %v", grades)
	}
	policy := call(admin, "POST", "/api/v1/portfolio/admin/access-policies", map[string]any{
		"pathPattern": "/api/v1/portfolios/**", "httpMethod": "GET", "accessLevel": "SERVICE_GRADE", "requiredGrade": "VIP", "sortOrder": 1,
	}, 200)["data"].(map[string]any)
	if code := call(user, "GET", "/api/v1/portfolios", nil, 403)["code"]; code != "COMMON108" {
		t.Fatalf("VIP policy on a MEMBER: %v", code)
	}
	if code := call(admin, "DELETE", "/api/v1/portfolio/admin/grades/VIP", nil, 409)["code"]; code != "COMMON110" {
		t.Fatalf("delete used grade: %v", code)
	}
	call(admin, "POST", "/api/v1/portfolio/admin/access-policies", map[string]any{
		"pathPattern": "/x/**", "accessLevel": "SERVICE_GRADE", "requiredGrade": "NOPE"}, 400)
	call(admin, "DELETE", "/api/v1/portfolio/admin/access-policies/"+policy["policyId"].(string), nil, 200)
	call(admin, "DELETE", "/api/v1/portfolio/admin/grades/VIP", nil, 200)
	call(user, "GET", "/api/v1/portfolios", nil, 200)

	/* A withdrawn user's data goes, and running the cleanup again is harmless. */
	svc := portfolio.NewService(portfolio.NewRepository(pool))
	for i := 0; i < 2; i++ {
		if err := svc.RemoveUser(ctx, user.ID); err != nil {
			t.Fatal(err)
		}
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM pf_portfolios WHERE user_id = $1)
		+ (SELECT count(*) FROM pf_service_member WHERE user_id = $1)`, user.ID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("rows left after withdrawal: %d %v", left, err)
	}

	call(user, "POST", "/api/v1/membership/join", nil, 200)
	call(user, "DELETE", "/api/v1/membership/withdraw", nil, 200)
	call(user, "DELETE", "/api/v1/membership/withdraw", nil, 404)
}

// TestIntegrationAdoptFlyway builds a database the way the Java service left it (Flyway at V5,
// no goose table) and checks that Prepare records V1..V5, runs only 00006, and leaves data alone.
func TestIntegrationAdoptFlyway(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_portfolio_it_flyway")
	if err := pgdb.Migrate(ctx, pool, migrations.FS, VersionTable); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`DROP TABLE ` + VersionTable,
		`CREATE TABLE pf_sync_history (id varchar(26) PRIMARY KEY)`,
		`CREATE TABLE flyway_schema_history (installed_rank int PRIMARY KEY, version varchar(50), success boolean NOT NULL)`,
		`INSERT INTO flyway_schema_history VALUES (1, '1', true), (2, '2', true), (3, '3', true), (4, '4', true), (5, '5', true), (6, '6', false)`,
		`INSERT INTO pf_portfolios (id, user_id, portfolio_name, use_yn) VALUES ('01KEEP0000000000000000000', '01U', '남아야 함', 'Y')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var versions []int64
	rows, _ := pool.Query(ctx, `SELECT version_id FROM `+VersionTable+` WHERE version_id > 0 ORDER BY id`)
	versions, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(versions) != 6 || versions[5] != 6 {
		t.Fatalf("goose versions = %v, %v", versions, err)
	}
	var syncLeft, kept bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('pf_sync_history') IS NOT NULL,
		EXISTS (SELECT 1 FROM pf_portfolios WHERE id = '01KEEP0000000000000000000')`).Scan(&syncLeft, &kept); err != nil {
		t.Fatal(err)
	}
	if syncLeft || !kept {
		t.Fatalf("00006 must drop pf_sync_history (left=%v) and keep data (kept=%v)", syncLeft, kept)
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatalf("second Prepare: %v", err)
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
