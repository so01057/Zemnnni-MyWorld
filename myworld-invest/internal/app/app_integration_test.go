package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/migrations"
)

/*
The integration tests run against a real Postgres. They need INVEST_IT_ADMIN_URL, an admin

	connection to a throwaway server. Without it they are skipped, so plain `go test` stays fast
	and offline.
*/
func adminURL(t *testing.T) string {
	u := os.Getenv("INVEST_IT_ADMIN_URL")
	if u == "" {
		t.Skip("INVEST_IT_ADMIN_URL not set")
	}
	return u
}

/* testKey is a test-only key, the one the Java fixtures were made with. */
const testKey = "myworld-local-encryption-key-32b"

// tossApp is the plain app value the test registers. Not a real broker credential.
const tossApp = "TOSSAPPKEY1234"

func TestIntegrationAPI(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it")
	paths, err := Prepare(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatalf("second Prepare must change nothing: %v", err)
	}
	if _, err := paths.Path("TOSS", "BALANCE"); err != nil {
		t.Fatalf("seeded paths: %v", err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.New(testKey)
	if err != nil {
		t.Fatal(err)
	}
	/* outside services point at a server that refuses everything: the flows under test never
	   need a broker answer */
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }))
	defer dead.Close()
	cfg := platform.Config{URLs: platform.URLs{Toss: dead.URL, KIS: dead.URL, Kiwoom: dead.URL, Yahoo: dead.URL, Naver: dead.URL,
		KIND: dead.URL, Nasdaq: dead.URL, KakaoAuth: dead.URL, KakaoAPI: dead.URL}}
	srv := httptest.NewServer(Router(ctx, guard, Build(pool, cfg, cipher, paths)))
	defer srv.Close()

	user := authheader.User{ID: "01ITUSER000000000000000000", Role: authheader.RoleUser}
	other := authheader.User{ID: "01ITOTHER00000000000000000", Role: authheader.RoleUser}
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
	call(anon, "GET", "/api/v1/invest/broker-keys", nil, 401)
	call(user, "POST", "/api/v1/invest/membership/join", nil, 200)
	call(other, "POST", "/api/v1/invest/membership/join", nil, 200)

	/* broker keys: register, the stored secret decrypts with the shared key, masked on read */
	key := call(user, "POST", "/api/v1/invest/broker-keys", map[string]any{
		"brokerCode": "TOSS", "appKey": tossApp, "appSecret": "토스 시크릿", "accountNo": "7", "nickname": "메인"}, 200)["data"].(map[string]any)
	keyID := key["id"].(string)
	if key["appKeyMasked"] != "TOSS****" || key["useYn"] != "Y" || key["brokerCode"] != "TOSS" {
		t.Fatalf("registered key = %v", key)
	}
	var storedKey, storedSecret string
	if err := pool.QueryRow(ctx, `SELECT app_key, app_secret FROM inv_user_broker_key WHERE id = $1`, keyID).Scan(&storedKey, &storedSecret); err != nil {
		t.Fatal(err)
	}
	if plain, err := cipher.Decrypt(storedSecret); err != nil || plain != "토스 시크릿" || storedKey == tossApp {
		t.Fatalf("stored secret %q -> %q, %v (key stored as %q)", storedSecret, plain, err, storedKey)
	}
	call(user, "POST", "/api/v1/invest/broker-keys", map[string]any{"brokerCode": "NOPE", "appKey": "a", "appSecret": "b"}, 400)
	call(other, "PATCH", "/api/v1/invest/broker-keys/"+keyID+"/nickname", map[string]any{"nickname": "x"}, 403)
	call(user, "PATCH", "/api/v1/invest/broker-keys/"+keyID+"/nickname", map[string]any{"nickname": "서브"}, 200)
	if list := call(user, "GET", "/api/v1/invest/broker-keys", nil, 200)["data"].([]any); len(list) != 1 || list[0].(map[string]any)["nickname"] != "서브" {
		t.Fatalf("keys = %v", list)
	}
	/* the broker answers 503, so the dashboard is the empty one, not an error */
	call(user, "GET", "/api/v1/invest/dashboard", nil, 200)

	/* notification settings and their watch list */
	setting := call(user, "POST", "/api/v1/invest/notification/settings", map[string]any{
		"notifyTime": "8:30", "active": true, "emailEnabled": true, "emailAddress": "it@example.com"}, 200)["data"].(map[string]any)
	sid := setting["id"].(string)
	if setting["label"] != "브리핑" || setting["notifyTime"] != "08:30" || setting["kakaoConnected"] != false {
		t.Fatalf("setting = %v", setting)
	}
	call(user, "POST", "/api/v1/invest/notification/settings", map[string]any{"notifyTime": "25:00"}, 400)
	call(other, "PUT", "/api/v1/invest/notification/settings/"+sid, map[string]any{"notifyTime": "09:00"}, 403)
	watch := call(user, "POST", "/api/v1/invest/notification/settings/"+sid+"/watchlist", map[string]any{
		"stockCode": "005930", "stockName": "삼성전자", "country": "KR", "include": true}, 200)["data"].(map[string]any)
	call(user, "POST", "/api/v1/invest/notification/settings/"+sid+"/watchlist", map[string]any{
		"stockCode": "005930", "stockName": "삼성전자", "country": "KR", "include": false}, 200)
	if list := call(user, "GET", "/api/v1/invest/notification/settings/"+sid+"/watchlist", nil, 200)["data"].([]any); len(list) != 1 ||
		list[0].(map[string]any)["include"] != false {
		t.Fatalf("watch list after upsert = %v", list)
	}
	call(other, "DELETE", "/api/v1/invest/notification/settings/"+sid+"/watchlist/"+watch["id"].(string), nil, 403)
	if code := call(user, "DELETE", "/api/v1/invest/notification/settings/"+sid+"/watchlist/nope", nil, 404)["code"]; code != "INV007" {
		t.Fatalf("missing watch code %v", code)
	}

	/* withdrawal removes everything the user left, twice is harmless, the other user stays */
	for i := 0; i < 2; i++ {
		if err := RemoveUser(ctx, pool, user.ID); err != nil {
			t.Fatal(err)
		}
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM inv_user_broker_key WHERE user_id = $1) +
		(SELECT count(*) FROM inv_notification_setting WHERE user_id = $1) +
		(SELECT count(*) FROM inv_watch_stock WHERE setting_id = $2) +
		(SELECT count(*) FROM inv_service_member WHERE user_id = $1)`, user.ID, sid).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d rows left after withdrawal", left)
	}
	call(other, "GET", "/api/v1/invest/broker-keys", nil, 200)
}

/*
TestIntegrationAdoptFlyway builds a database the way the Java service left it (Flyway at V5,

	no goose table, the old one-key-per-broker constraint) and checks that Prepare records V1..V5
	without rerunning them, drops the constraint and keeps the data.
*/
func TestIntegrationAdoptFlyway(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it_flyway")
	if err := pgdb.Migrate(ctx, pool, migrations.FS, VersionTable); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`DROP TABLE ` + VersionTable,
		`CREATE TABLE flyway_schema_history (installed_rank int PRIMARY KEY, version varchar(50), success boolean NOT NULL)`,
		`INSERT INTO flyway_schema_history VALUES (1, '1', true), (2, '2', true), (3, '3', true), (4, '4', true), (5, '5', true)`,
		`ALTER TABLE inv_user_broker_key ADD CONSTRAINT uq_inv_user_broker_key_user_broker UNIQUE (user_id, broker_code)`,
		`INSERT INTO inv_user_broker_key (id, user_id, broker_code, app_key, app_secret, use_yn, create_dt)
		 VALUES ('01KEEP0000000000000000000', '01U', 'TOSS', 'k', 's', 'Y', now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	rows, _ := pool.Query(ctx, `SELECT version_id FROM `+VersionTable+` WHERE version_id > 0 ORDER BY id`)
	versions, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(versions) != migrations.LastFlyway {
		t.Fatalf("goose versions = %v, %v", versions, err)
	}
	var constraintLeft, kept bool
	if err := pool.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uq_inv_user_broker_key_user_broker'),
		EXISTS (SELECT 1 FROM inv_user_broker_key WHERE id = '01KEEP0000000000000000000')`).Scan(&constraintLeft, &kept); err != nil {
		t.Fatal(err)
	}
	if constraintLeft || !kept {
		t.Fatalf("constraint left=%v, data kept=%v", constraintLeft, kept)
	}
	if _, err := Prepare(ctx, pool); err != nil {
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
