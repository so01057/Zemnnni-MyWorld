package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dividend"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/holding"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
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

// itKakaoClientID is the Kakao client id the fake Kakao server accepts. Not a real app.
const itKakaoClientID = "it-kakao-client"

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
	if _, err := paths.Path("TOSS", "HOLDINGS"); err != nil {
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
	kakao := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/token" {
			w.WriteHeader(404)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"kakao-access","refresh_token":"kakao-refresh","expires_in":21599,"scope":"talk_message"}`))
	}))
	defer kakao.Close()
	/* a made-up Naver that knows the price of one made-up stock; every other quote fails */
	naver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/realtime" || r.URL.Query().Get("query") != "SERVICE_ITEM:"+itStockKR {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write([]byte(`{"result":{"areas":[{"datas":[{"nv":1500,"sv":1400}]}]}}`))
	}))
	defer naver.Close()
	cfg := platform.Config{URLs: platform.URLs{Toss: dead.URL, Yahoo: dead.URL, Naver: naver.URL,
		KIND: dead.URL, Nasdaq: dead.URL, KakaoAuth: kakao.URL, KakaoAPI: dead.URL},
		Kakao: platform.Kakao{AppKey: itKakaoClientID, RedirectURI: "http://localhost/cb", FrontendURL: "http://localhost/notify"}}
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
		"brokerCode": "TOSS", "appKey": tossApp, "appSecret": "made-up", "accountNo": "7", "nickname": "메인"}, 200)["data"].(map[string]any)
	keyID := key["id"].(string)
	/* Java masked the stored (encrypted) app key, so the mask shows four Base64 characters, not
	   the plain key's start. Go keeps that. */
	if masked, _ := key["appKeyMasked"].(string); len(masked) != 8 || !strings.HasSuffix(masked, "****") || masked == "TOSS****" ||
		key["useYn"] != "Y" || key["brokerCode"] != "TOSS" {
		t.Fatalf("registered key = %v", key)
	}
	var storedKey, storedSecret string
	if err := pool.QueryRow(ctx, `SELECT app_key, app_secret FROM inv_user_broker_key WHERE id = $1`, keyID).Scan(&storedKey, &storedSecret); err != nil {
		t.Fatal(err)
	}
	if plain, err := cipher.Decrypt(storedSecret); err != nil || plain != "made-up" || storedKey == tossApp {
		t.Fatalf("stored secret %q -> %q, %v (key stored as %q)", storedSecret, plain, err, storedKey)
	}
	call(user, "POST", "/api/v1/invest/broker-keys", map[string]any{"brokerCode": "NOPE", "appKey": "a", "appSecret": "b"}, 400)
	/* only Toss keys are taken; the refusal points at hand-written holdings */
	for _, code := range []string{"KIS", "KIWOOM", "kiwoom"} {
		refused := call(user, "POST", "/api/v1/invest/broker-keys", map[string]any{"brokerCode": code, "appKey": "a", "appSecret": "b"}, 400)
		if detail, _ := refused["detail"].(string); refused["code"] != "INV015" || !strings.Contains(detail, "토스증권 키만") {
			t.Fatalf("register %s = %v", code, refused)
		}
	}
	/* the accounts of a key come from the broker, which answers 503 here */
	if down := call(user, "GET", "/api/v1/invest/broker-keys/"+keyID+"/accounts", nil, 502); down["code"] != "INV017" {
		t.Fatalf("accounts with the broker down = %v", down)
	}
	call(other, "GET", "/api/v1/invest/broker-keys/"+keyID+"/accounts", nil, 403)
	call(other, "PATCH", "/api/v1/invest/broker-keys/"+keyID+"/nickname", map[string]any{"nickname": "x"}, 403)
	call(user, "PATCH", "/api/v1/invest/broker-keys/"+keyID+"/nickname", map[string]any{"nickname": "서브"}, 200)
	if list := call(user, "GET", "/api/v1/invest/broker-keys", nil, 200)["data"].([]any); len(list) != 1 || list[0].(map[string]any)["nickname"] != "서브" {
		t.Fatalf("keys = %v", list)
	}
	/* the broker answers 503: the call still succeeds, the account is listed as API_FAILED with
	   the broker-down text, and it does not count as a zero account */
	down := call(user, "GET", "/api/v1/invest/dashboard", nil, 200)["data"].(map[string]any)
	downFailed, _ := down["failedBrokers"].([]any)
	if assets, _ := down["brokerAssets"].([]any); len(assets) != 0 || len(downFailed) != 1 {
		t.Fatalf("dashboard with the broker down = %v", down)
	}
	if f := downFailed[0].(map[string]any); f["keyId"] != keyID || f["reason"] != "API_FAILED" ||
		f["message"] != broker.UserMessage(&broker.APIError{Kind: broker.FailUnavailable}) {
		t.Fatalf("broker-down entry = %v", f)
	}

	/* a key written with another INVEST_ENCRYPTION_KEY is left out and listed; the key that
	   decrypts still counts, and the call does not fail */
	oldCipher, err := crypto.New("another-encryption-key-for-it-32")
	if err != nil {
		t.Fatal(err)
	}
	staleApp, _ := oldCipher.Encrypt("STALEAPP")
	staleSecret, _ := oldCipher.Encrypt("STALESECRET")
	staleID := "01STALEUSER000000000000000"
	for id, owner := range map[string]string{staleID: user.ID, "01STALEOTHER00000000000000": other.ID} {
		if _, err := pool.Exec(ctx, `INSERT INTO inv_user_broker_key (id, user_id, broker_code, app_key, app_secret, nickname, use_yn, create_dt)
			VALUES ($1, $2, 'TOSS', $3, $4, '옛 키', 'Y', now())`, id, owner, staleApp, staleSecret); err != nil {
			t.Fatal(err)
		}
	}
	dash := call(user, "GET", "/api/v1/invest/dashboard", nil, 200)["data"].(map[string]any)
	failedBrokers, _ := dash["failedBrokers"].([]any)
	var stale map[string]any
	for _, f := range failedBrokers {
		m := f.(map[string]any)
		if m["keyId"] == keyID && m["reason"] == "DECRYPT_FAILED" {
			t.Fatalf("the key that decrypts is listed as failed: %v", failedBrokers)
		}
		if m["keyId"] == staleID {
			stale = m
		}
	}
	if dash["hasKeys"] != true || stale == nil || stale["reason"] != "DECRYPT_FAILED" || stale["brokerCode"] != "TOSS" ||
		stale["accountNickname"] != "옛 키" || stale["message"] == "" {
		t.Fatalf("dashboard with a stale key = %v", dash)
	}
	if events := streamRound(t, srv.URL, user, 1); !strings.HasPrefix(events, "event:dashboard\n") || !strings.Contains(events, staleID) {
		t.Fatalf("stream with a stale key = %q", events)
	}
	oldBrokerKeys(t, ctx, pool, srv.URL, call, user)

	/* every key failing: an empty dashboard with the failure over REST, and over SSE the
	   dashboard followed by an error event */
	dash = call(other, "GET", "/api/v1/invest/dashboard", nil, 200)["data"].(map[string]any)
	if fb, _ := dash["failedBrokers"].([]any); dash["hasKeys"] != true || len(fb) != 1 || dash["totalEvaluation"] != float64(0) {
		t.Fatalf("dashboard with only a stale key = %v", dash)
	}
	events := streamRound(t, srv.URL, other, 2)
	if !strings.HasPrefix(events, "event:dashboard\n") || !strings.Contains(events, "event:error\ndata:{\"code\":\"ALL_BROKERS_FAILED\"") {
		t.Fatalf("stream with only a stale key = %q", events)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM inv_user_broker_key WHERE id LIKE '01STALE%'`); err != nil {
		t.Fatal(err)
	}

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
	settings := call(user, "GET", "/api/v1/invest/notification/settings", nil, 200)["data"].([]any)
	if len(settings) != 1 {
		t.Fatalf("settings = %v", settings)
	}
	if list := settings[0].(map[string]any)["stocks"].([]any); len(list) != 1 ||
		list[0].(map[string]any)["id"] != watch["id"] || list[0].(map[string]any)["include"] != false {
		t.Fatalf("stocks of the setting after upsert = %v", list)
	}
	call(user, "GET", "/api/v1/invest/notification/settings/"+sid+"/watchlist", nil, 405)
	call(other, "DELETE", "/api/v1/invest/notification/settings/"+sid+"/watchlist/"+watch["id"].(string), nil, 403)
	if code := call(user, "DELETE", "/api/v1/invest/notification/settings/"+sid+"/watchlist/nope", nil, 404)["code"]; code != "INV007" {
		t.Fatalf("missing watch code %v", code)
	}
	second := call(user, "POST", "/api/v1/invest/notification/settings/"+sid+"/watchlist", map[string]any{
		"stockCode": "000660", "stockName": "SK하이닉스", "country": "KR", "include": true}, 200)["data"].(map[string]any)
	call(user, "DELETE", "/api/v1/invest/notification/settings/"+sid+"/watchlist/"+second["id"].(string), nil, 200)
	settings = call(user, "GET", "/api/v1/invest/notification/settings", nil, 200)["data"].([]any)
	if list := settings[0].(map[string]any)["stocks"].([]any); len(list) != 1 || list[0].(map[string]any)["id"] != watch["id"] {
		t.Fatalf("stocks of the setting after delete = %v", list)
	}
	/* the answer of a change carries the setting's stocks too */
	changed := call(user, "PUT", "/api/v1/invest/notification/settings/"+sid, map[string]any{
		"notifyTime": "8:30", "active": true, "emailEnabled": true, "emailAddress": "it@example.com"}, 200)["data"].(map[string]any)
	if list := changed["stocks"].([]any); len(list) != 1 || list[0].(map[string]any)["id"] != watch["id"] ||
		list[0].(map[string]any)["stockCode"] != "005930" || list[0].(map[string]any)["include"] != false {
		t.Fatalf("stocks in the answer of a change = %v", list)
	}

	// Kakao connect through inv_kakao_oauth_state: the state is stored, taken once by the
	// callback, and an expired one is refused. The browser comes back from Kakao without a token,
	// so the callback sits outside the access policies and the state alone names the user.
	call(anon, "GET", "/api/v1/invest/notification/kakao/auth-url", nil, 401)
	call(anon, "POST", "/api/v1/invest/notification/kakao/disconnect", nil, 401)
	call(anon, "GET", "/api/v1/invest/notification/settings", nil, 401)
	authURL := call(user, "GET", "/api/v1/invest/notification/kakao/auth-url", nil, 200)["data"].(map[string]any)["url"].(string)
	state := authURL[strings.LastIndex(authURL, "state=")+len("state="):]
	var stateUser string
	var ttl float64
	if err := pool.QueryRow(ctx, `SELECT user_id, EXTRACT(EPOCH FROM expires_at - create_dt)::float8 FROM inv_kakao_oauth_state WHERE state = $1`,
		state).Scan(&stateUser, &ttl); err != nil || stateUser != user.ID || ttl != 300 {
		t.Fatalf("stored state user=%q ttl=%v err=%v", stateUser, ttl, err)
	}
	callbackAs := func(u authheader.User, query string, want int) string {
		t.Helper()
		req, _ := http.NewRequest("GET", srv.URL+"/api/v1/invest/notification/kakao/callback"+query, nil)
		if u.ID != "" {
			req.Header.Set(authheader.HeaderUserID, u.ID)
			req.Header.Set(authheader.HeaderUserRole, u.Role)
		}
		noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := noFollow.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("callback %s status %d, want %d", query, resp.StatusCode, want)
		}
		return resp.Header.Get("Location")
	}
	callback := func(state string) string { t.Helper(); return callbackAs(anon, "?code=c1&state="+state, 302) }
	callbackAs(anon, "?state="+state, 400)
	if loc := callback("not-a-state"); loc != "http://localhost/notify?kakao=error" {
		t.Fatalf("unknown state -> %s", loc)
	}
	if loc := callbackAs(anon, "?code=c1", 302); loc != "http://localhost/notify?kakao=error" {
		t.Fatalf("missing state -> %s", loc)
	}
	var connected int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM inv_user_kakao_auth`).Scan(&connected); err != nil || connected != 0 {
		t.Fatalf("bad states connected %d users, err=%v", connected, err)
	}
	/* a user header on the callback changes nothing: the state's user gets the tokens */
	if loc := callbackAs(other, "?code=c1&state="+state, 302); loc != "http://localhost/notify?kakao=connected" {
		t.Fatalf("first callback -> %s", loc)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM inv_user_kakao_auth WHERE user_id = $1`, other.ID).Scan(&connected); err != nil || connected != 0 {
		t.Fatalf("header user got the tokens: %d, err=%v", connected, err)
	}
	if loc := callback(state); loc != "http://localhost/notify?kakao=error" {
		t.Fatalf("reused state -> %s", loc)
	}
	var access string
	if err := pool.QueryRow(ctx, `SELECT kakao_access_token FROM inv_user_kakao_auth WHERE user_id = $1`, user.ID).Scan(&access); err != nil {
		t.Fatal(err)
	}
	if plain, err := cipher.Decrypt(access); err != nil || plain != "kakao-access" {
		t.Fatalf("stored access token -> %q, %v", plain, err)
	}
	if s := call(user, "GET", "/api/v1/invest/notification/settings", nil, 200)["data"].([]any); s[0].(map[string]any)["kakaoConnected"] != true {
		t.Fatalf("settings after connect = %v", s)
	}
	expired := call(user, "GET", "/api/v1/invest/notification/kakao/auth-url", nil, 200)["data"].(map[string]any)["url"].(string)
	expired = expired[strings.LastIndex(expired, "state=")+len("state="):]
	if _, err := pool.Exec(ctx, `UPDATE inv_kakao_oauth_state SET expires_at = expires_at - interval '10 minutes' WHERE state = $1`, expired); err != nil {
		t.Fatal(err)
	}
	if loc := callback(expired); loc != "http://localhost/notify?kakao=error" {
		t.Fatalf("expired state -> %s", loc)
	}

	manualHoldings(t, ctx, pool, srv.URL, call, user, other)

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
		(SELECT count(*) FROM inv_user_kakao_auth WHERE user_id = $1) +
		(SELECT count(*) FROM inv_service_member WHERE user_id = $1) +
		(SELECT count(*) FROM inv_manual_holding WHERE user_id = $1) +
		(SELECT count(*) FROM inv_dividend_receipt WHERE user_id = $1) +
		(SELECT count(*) FROM inv_dividend_sync WHERE user_id = $1)`, user.ID, sid).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d rows left after withdrawal", left)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM inv_manual_holding WHERE user_id = $1`, other.ID).Scan(&left); err != nil || left != 1 {
		t.Fatalf("the other user's hand-written holdings after the withdrawal: %d %v", left, err)
	}
	call(other, "GET", "/api/v1/invest/broker-keys", nil, 200)
}

// itStockKR and itStockUS are made-up stocks the test puts in the stock master.
const (
	itStockKR = "000001"
	itStockUS = "ITUS"
)

/*
manualHoldings writes, changes and deletes hand-written holdings through the API and checks the
dashboard that comes out. keyless (made here) has no broker key; failing gets a key that does
not decrypt for one round; owner is the user the withdrawal after this removes.
*/
func manualHoldings(t *testing.T, ctx context.Context, pool *pgxpool.Pool, base string,
	call func(authheader.User, string, string, any, int) map[string]any, owner, failing authheader.User) {
	t.Helper()
	const path = "/api/v1/invest/manual-holdings"
	if _, err := pool.Exec(ctx, `INSERT INTO inv_stock_master (stock_code, name_kr, name_en, market, country, stock_type, use_yn) VALUES
		($1, '가짜전자', '', 'KOSPI', 'KR', 'STOCK', 'Y'), ($2, '', 'Made Up Inc', 'NASDAQ', 'US', 'STOCK', 'Y')`, itStockKR, itStockUS); err != nil {
		t.Fatal(err)
	}
	keyless := authheader.User{ID: "01ITMANUAL0000000000000000", Role: authheader.RoleUser}
	call(keyless, "POST", "/api/v1/invest/membership/join", nil, 200)
	call(authheader.User{}, "GET", path, nil, 401)
	if list := call(keyless, "GET", path, nil, 200)["data"].([]any); len(list) != 0 {
		t.Fatalf("list before any row = %v", list)
	}

	row := func(label, code string, quantity, avg any) map[string]any {
		return map[string]any{"accountLabel": label, "stockCode": code, "quantity": quantity, "avgPrice": avg}
	}
	kr := call(keyless, "POST", path, row("키움", itStockKR, 10, "1000.50"), 200)["data"].(map[string]any)
	id := kr["id"].(string)
	if len(id) != 26 || kr["stockName"] != "가짜전자" || kr["market"] != "KOSPI" || kr["currency"] != "KRW" ||
		kr["quantity"] != float64(10) || kr["avgPrice"] != 1000.5 || kr["memo"] != nil {
		t.Fatalf("created = %v", kr)
	}
	us := call(keyless, "POST", path, map[string]any{"accountLabel": "해외", "stockCode": itStockUS, "quantity": 3, "avgPrice": 100,
		"memo": "메모"}, 200)["data"].(map[string]any)
	if us["stockName"] != "Made Up Inc" || us["currency"] != "USD" || us["memo"] != "메모" {
		t.Fatalf("created = %v", us)
	}
	if dup := call(keyless, "POST", path, row("키움", itStockKR, 1, 1), 409); dup["code"] != "INV013" {
		t.Fatalf("duplicate = %v", dup)
	}
	bad := call(keyless, "POST", path, row("", itStockKR, 0, 0), 400)
	if errs, _ := bad["errors"].(map[string]any); len(errs) != 3 || errs["accountLabel"] == nil || errs["quantity"] == nil || errs["avgPrice"] == nil {
		t.Fatalf("field errors = %v", bad)
	}
	unknown := call(keyless, "POST", path, row("키움", "999999", 1, 1), 400)
	if errs, _ := unknown["errors"].(map[string]any); errs["stockCode"] == nil {
		t.Fatalf("unknown stock = %v", unknown)
	}

	/* someone else's row and a missing one are the same 404, and neither changes anything */
	if denied := call(failing, "PUT", path+"/"+id, row("키움", itStockKR, 99, 1), 404); denied["code"] != "INV011" {
		t.Fatalf("put by another user = %v", denied)
	}
	if denied := call(failing, "DELETE", path+"/"+id, nil, 404); denied["code"] != "INV011" {
		t.Fatalf("delete by another user = %v", denied)
	}
	/* NUL and other control characters are a 400, not a database error; a memo keeps line breaks */
	if nul := call(keyless, "POST", path, row("키\x00움", itStockKR, 1, 1), 400); nul["errors"].(map[string]any)["accountLabel"] == nil {
		t.Fatalf("NUL in a label = %v", nul)
	}
	call(keyless, "PUT", path+"/"+id+"%00", row("키움", itStockKR, 1, 1), 400)
	call(keyless, "DELETE", path+"/%00", nil, 400)
	lines := call(keyless, "POST", path, map[string]any{"accountLabel": "메모", "stockCode": itStockKR, "quantity": 1, "avgPrice": 1,
		"memo": "첫 줄\n둘째 줄"}, 200)["data"].(map[string]any)
	if lines["memo"] != "첫 줄\n둘째 줄" {
		t.Fatalf("memo with a line break = %v", lines)
	}
	call(keyless, "DELETE", path+"/"+lines["id"].(string), nil, 200)
	if missing := call(keyless, "PUT", path+"/01ITNOSUCHROW0000000000000", row("키움", itStockKR, 1, 1), 404); missing["code"] != "INV011" {
		t.Fatalf("put of a missing row = %v", missing)
	}
	call(keyless, "DELETE", path+"/01ITNOSUCHROW0000000000000", nil, 404)
	if list := call(failing, "GET", path, nil, 200)["data"].([]any); len(list) != 0 {
		t.Fatalf("another user's list = %v", list)
	}

	changed := call(keyless, "PUT", path+"/"+id, row("키움", itStockKR, 20, 1000), 200)["data"].(map[string]any)
	if changed["id"] != id || changed["quantity"] != float64(20) || changed["avgPrice"] != float64(1000) {
		t.Fatalf("updated = %v", changed)
	}
	var quantity, price, useYn, creator, modifier string
	if err := pool.QueryRow(ctx, `SELECT quantity::text, avg_price::text, use_yn, creator, modifier FROM inv_manual_holding
		WHERE id = $1 AND user_id = $2 AND modify_dt >= create_dt`, id, keyless.ID).Scan(&quantity, &price, &useYn, &creator, &modifier); err != nil {
		t.Fatal(err)
	}
	if quantity != "20.00000000" || price != "1000.00000000" || useYn != "Y" || creator != keyless.ID || modifier != keyless.ID {
		t.Fatalf("stored row = %s %s %s %s %s", quantity, price, useYn, creator, modifier)
	}
	if list := call(keyless, "GET", path, nil, 200)["data"].([]any); len(list) != 2 || list[0].(map[string]any)["id"] != id {
		t.Fatalf("list = %v", list)
	}

	/* no broker key: a normal dashboard of 20 × 1500, the foreign row shown without a price
	   and flagged because nothing gave an exchange rate */
	dash := call(keyless, "GET", "/api/v1/invest/dashboard", nil, 200)["data"].(map[string]any)
	if dash["hasKeys"] != false || dash["hasManual"] != true || dash["manualFxMissing"] != true ||
		dash["totalEvaluation"] != float64(30000) || dash["totalPurchase"] != float64(20000) || dash["totalProfit"] != float64(10000) ||
		dash["totalProfitRate"] != float64(50) || dash["domesticEvaluationKrw"] != float64(30000) ||
		len(dash["failedBrokers"].([]any)) != 0 {
		t.Fatalf("dashboard of hand-written holdings = %v", dash)
	}
	positions, assets := dash["positions"].([]any), dash["brokerAssets"].([]any)
	if len(positions) != 2 || len(assets) != 2 {
		t.Fatalf("positions = %v assets = %v", positions, assets)
	}
	top, last := positions[0].(map[string]any), positions[1].(map[string]any)
	if top["stockCode"] != itStockKR || top["brokerCode"] != "MANUAL" || top["accountNickname"] != "키움" || top["keyId"] != "MANUAL:키움" ||
		top["currentPrice"] != float64(1500) || top["evaluationAmountKrw"] != float64(30000) || top["weight"] != float64(100) ||
		top["stockName"] != "가짜전자" {
		t.Fatalf("top position = %v", top)
	}
	if last["stockCode"] != itStockUS || last["currency"] != "USD" || last["currentPrice"] != nil || last["evaluationAmountKrw"] != nil ||
		last["quantity"] != float64(3) {
		t.Fatalf("foreign position = %v", last)
	}
	if events := streamRound(t, base, keyless, 1); !strings.HasPrefix(events, "event:dashboard\n") || strings.Contains(events, "event:error") {
		t.Fatalf("stream of hand-written holdings = %q", events)
	}

	/* every broker key failing no longer sends ALL_BROKERS_FAILED once a holding is written;
	   the failure list stays */
	const brokenKey = "01ITBROKENKEY0000000000000"
	if _, err := pool.Exec(ctx, `INSERT INTO inv_user_broker_key (id, user_id, broker_code, app_key, app_secret, nickname, use_yn, create_dt)
		VALUES ($1, $2, 'TOSS', 'not a cipher text', 'not a cipher text', '옛 키', 'Y', now())`, brokenKey, failing.ID); err != nil {
		t.Fatal(err)
	}
	if events := streamRound(t, base, failing, 2); !strings.Contains(events, "ALL_BROKERS_FAILED") {
		t.Fatalf("stream with only a failing key = %q", events)
	}
	call(failing, "POST", path, row("손으로", itStockKR, 1, 1400), 200)
	events := streamRound(t, base, failing, 1)
	if !strings.HasPrefix(events, "event:dashboard\n") || strings.Contains(events, "ALL_BROKERS_FAILED") ||
		!strings.Contains(events, `"reason":"DECRYPT_FAILED"`) || !strings.Contains(events, `"brokerCode":"MANUAL"`) {
		t.Fatalf("stream with a failing key and a holding = %q", events)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM inv_user_broker_key WHERE id = $1`, brokenKey); err != nil {
		t.Fatal(err)
	}

	/* delete keeps the row with use_yn N, and the same label and stock can be written again */
	call(keyless, "DELETE", path+"/"+id, nil, 200)
	call(keyless, "DELETE", path+"/"+id, nil, 404)
	call(keyless, "PUT", path+"/"+id, row("키움", itStockKR, 1, 1), 404)
	if err := pool.QueryRow(ctx, `SELECT use_yn FROM inv_manual_holding WHERE id = $1`, id).Scan(&useYn); err != nil || useYn != "N" {
		t.Fatalf("deleted row use_yn = %q %v", useYn, err)
	}
	again := call(keyless, "POST", path, row("키움", itStockKR, 7, 900), 200)["data"].(map[string]any)
	if again["id"] == id {
		t.Fatalf("re-created row reused the id: %v", again)
	}
	if list := call(keyless, "GET", path, nil, 200)["data"].([]any); len(list) != 2 {
		t.Fatalf("list after delete and re-create = %v", list)
	}
	/* a row in use and a deleted one for the user the withdrawal removes */
	gone := call(owner, "POST", path, row("키움", itStockKR, 1, 1), 200)["data"].(map[string]any)
	call(owner, "DELETE", path+"/"+gone["id"].(string), nil, 200)
	call(owner, "POST", path, row("키움", itStockKR, 2, 2), 200)
}

/*
oldBrokerKeys checks keys of brokers that are no longer taken (registered before only Toss was).
owner has a Toss key too; oldOnly (made here) has nothing else.
*/
func oldBrokerKeys(t *testing.T, ctx context.Context, pool *pgxpool.Pool, base string,
	call func(authheader.User, string, string, any, int) map[string]any, owner authheader.User) {
	t.Helper()
	const keys = "/api/v1/invest/broker-keys/"
	const oldID, onlyID = "01ITOLDKIWOOM0000000000000", "01ITOLDKIS0000000000000000"
	oldOnly := authheader.User{ID: "01ITOLDONLY000000000000000", Role: authheader.RoleUser}
	call(oldOnly, "POST", "/api/v1/invest/membership/join", nil, 200)
	/* the stored values are not cipher texts: nothing may need to decrypt them */
	for id, x := range map[string][2]string{oldID: {owner.ID, "KIWOOM"}, onlyID: {oldOnly.ID, "KIS"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO inv_user_broker_key (id, user_id, broker_code, app_key, app_secret, nickname, use_yn, create_dt)
			VALUES ($1, $2, $3, 'not a cipher text', 'not a cipher text', '옛 증권사', 'Y', now())`, id, x[0], x[1]); err != nil {
			t.Fatal(err)
		}
	}
	unsupported := func(dash map[string]any, id string) bool {
		for _, f := range dash["failedBrokers"].([]any) {
			m := f.(map[string]any)
			if msg, _ := m["message"].(string); m["keyId"] == id && m["reason"] == "UNSUPPORTED_BROKER" && strings.Contains(msg, "직접 입력") {
				return true
			}
		}
		return false
	}

	dash := call(owner, "GET", "/api/v1/invest/dashboard", nil, 200)["data"].(map[string]any)
	if !unsupported(dash, oldID) {
		t.Fatalf("dashboard with an old key = %v", dash)
	}
	if refused := call(owner, "PUT", keys+oldID, map[string]any{"appKey": "a", "appSecret": "b"}, 400); refused["code"] != "INV015" {
		t.Fatalf("update of an old key = %v", refused)
	}
	if refused := call(owner, "GET", keys+oldID+"/accounts", nil, 400); refused["code"] != "INV015" {
		t.Fatalf("accounts of an old key = %v", refused)
	}
	renamed := call(owner, "PATCH", keys+oldID+"/nickname", map[string]any{"nickname": "옛 키움"}, 200)["data"].(map[string]any)
	if renamed["nickname"] != "옛 키움" || renamed["supported"] != false || renamed["brokerCode"] != "KIWOOM" {
		t.Fatalf("renamed old key = %v", renamed)
	}
	call(owner, "DELETE", keys+oldID, nil, 200)
	if dash = call(owner, "GET", "/api/v1/invest/dashboard", nil, 200)["data"].(map[string]any); unsupported(dash, oldID) {
		t.Fatalf("dashboard after deleting the old key = %v", dash)
	}

	/* old keys only: an empty dashboard that lists the key, and no ALL_BROKERS_FAILED */
	dash = call(oldOnly, "GET", "/api/v1/invest/dashboard", nil, 200)["data"].(map[string]any)
	if fb, _ := dash["failedBrokers"].([]any); dash["hasKeys"] != true || len(fb) != 1 || !unsupported(dash, onlyID) ||
		dash["totalEvaluation"] != float64(0) || len(dash["brokerAssets"].([]any)) != 0 {
		t.Fatalf("dashboard with only an old key = %v", dash)
	}
	if events := streamRound(t, base, oldOnly, 1); !strings.HasPrefix(events, "event:dashboard\n") || strings.Contains(events, "event:error") ||
		!strings.Contains(events, `"reason":"UNSUPPORTED_BROKER"`) {
		t.Fatalf("stream with only an old key = %q", events)
	}
}

/*
TestIntegrationStockSearch looks for a made-up stock with a share class (ITQ.B) typed in every way.
ITLIKE has "itq-b" in its name: it matches as typed, so it stays before what only the stored form
finds.
*/
func TestIntegrationStockSearch(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it_search")
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inv_stock_master (stock_code, name_kr, name_en, country, use_yn) VALUES
		('ITQ.A', '가', 'Made Up Class A', 'US', 'Y'), ('ITQ.B', '나', 'Made Up Class B', 'US', 'Y'),
		('ITLIKE', '다', 'Made Up itq-b Fund', 'US', 'Y')`); err != nil {
		t.Fatal(err)
	}
	search := stock.NewSyncer(stock.NewRepository(pool), "", "")
	for q, want := range map[string]string{"itq": "ITQ.A ITQ.B ITLIKE", "ITQ.B": "ITQ.B", "itq.b": "ITQ.B", "itq/b": "ITQ.B",
		" itq-b ": "ITLIKE ITQ.B", "itq-zz": ""} {
		list, err := search.Search(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, x := range list {
			got = append(got, x.StockCode)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("search %q = %v, want %q", q, got, want)
		}
	}
}

/*
TestIntegrationManualHoldingStore runs the store of the hand-written holdings against Postgres:
rows written at once stay within the limit (the user's advisory lock), a row of another user is
neither updated nor deleted, and only the most recently deleted rows are kept.
*/
func TestIntegrationManualHoldingStore(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it_holding_store")
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inv_stock_master (stock_code, use_yn) VALUES ($1, 'Y')`, itStockKR); err != nil {
		t.Fatal(err)
	}
	const owner, stranger = "01ITSTOREOWNER000000000000", "01ITSTORESTRANGER000000000"
	repo := holding.NewRepository(pool)
	row := func(userID, label string) holding.Row {
		creator := userID
		return holding.Row{ID: ids.NewULID(), UserID: userID, AccountLabel: label, StockCode: itStockKR, Quantity: jv.FromInt(1),
			AvgPrice: jv.FromInt(1), UseYn: ids.Yes, CreateDt: time.Now().UTC().Truncate(time.Microsecond), Creator: &creator}
	}
	count := func(userID, useYn string) (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM inv_manual_holding WHERE user_id = $1 AND use_yn = $2`, userID, useYn).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	const limit = 10
	for i := range limit - 3 {
		if wrote, err := repo.Insert(ctx, row(owner, "앞"+strconv.Itoa(i)), limit); err != nil || !wrote {
			t.Fatalf("row %d: %v %v", i, wrote, err)
		}
	}
	var wg sync.WaitGroup
	var wrote, refused atomic.Int32
	for i := range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := repo.Insert(ctx, row(owner, "동시"+strconv.Itoa(i)), limit)
			switch {
			case err != nil:
				t.Errorf("insert %d: %v", i, err)
			case ok:
				wrote.Add(1)
			default:
				refused.Add(1)
			}
		}()
	}
	wg.Wait()
	if wrote.Load() != 3 || refused.Load() != 21 || count(owner, "Y") != limit {
		t.Fatalf("wrote %d, refused %d, %d rows in use; the limit is %d", wrote.Load(), refused.Load(), count(owner, "Y"), limit)
	}
	/* another user is not held to this user's rows */
	if ok, err := repo.Insert(ctx, row(stranger, "남"), limit); err != nil || !ok {
		t.Fatalf("another user's row: %v %v", ok, err)
	}

	mine, err := repo.Active(ctx, owner)
	if err != nil || len(mine) != limit {
		t.Fatalf("active = %d %v", len(mine), err)
	}
	target := mine[0]
	if found, err := repo.Find(ctx, stranger, target.ID); err != nil || found != nil {
		t.Fatalf("find by another user = %+v %v", found, err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	changed := target
	changed.UserID, changed.Quantity, changed.ModifyDt = stranger, jv.FromInt(99), &now
	if ok, err := repo.Update(ctx, changed); err != nil || ok {
		t.Fatalf("update by another user = %v %v", ok, err)
	}
	if ok, err := repo.Retire(ctx, stranger, target.ID, now, 2); err != nil || ok {
		t.Fatalf("delete by another user = %v %v", ok, err)
	}
	if kept, err := repo.Find(ctx, owner, target.ID); err != nil || kept == nil || kept.Quantity.String() != "1" || kept.ModifyDt != nil {
		t.Fatalf("the row after another user's calls = %+v %v", kept, err)
	}

	/* deleting keeps the two most recently deleted rows of the user and nobody else's */
	if ok, err := repo.Retire(ctx, stranger, "", now, 2); err != nil || ok {
		t.Fatalf("delete of no row = %v %v", ok, err)
	}
	for i, r := range mine[:5] {
		if ok, err := repo.Retire(ctx, owner, r.ID, now.Add(time.Duration(i)*time.Second), 2); err != nil || !ok {
			t.Fatalf("delete %d: %v %v", i, ok, err)
		}
	}
	if ok, err := repo.Retire(ctx, owner, mine[0].ID, now, 2); err != nil || ok {
		t.Fatalf("second delete = %v %v", ok, err)
	}
	if count(owner, "N") != 2 || count(owner, "Y") != limit-5 || count(stranger, "Y") != 1 {
		t.Fatalf("after deletes: %d deleted, %d in use, stranger %d", count(owner, "N"), count(owner, "Y"), count(stranger, "Y"))
	}
	var newest int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM inv_manual_holding WHERE use_yn = 'N' AND id = ANY($1)`,
		[]string{mine[3].ID, mine[4].ID}).Scan(&newest); err != nil || newest != 2 {
		t.Fatalf("the kept deleted rows are not the newest: %d %v", newest, err)
	}
}

/*
TestIntegrationManualHoldingDown runs the Down of 00007 and then its Up again: only
inv_manual_holding goes and comes back, and the tables that were there stay.
*/
func TestIntegrationManualHoldingDown(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it_manual")
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	raw, err := migrations.FS.ReadFile("00007_manual_holding.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "-- +goose Down")
	if !ok {
		t.Fatal("00007 has no Down")
	}
	tables := func() (n int, manual bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE tablename = 'inv_manual_holding') = 1
			FROM pg_tables WHERE schemaname = 'public'`).Scan(&n, &manual); err != nil {
			t.Fatal(err)
		}
		return n, manual
	}
	run := func(sql string) {
		t.Helper()
		for _, stmt := range strings.Split(sql, ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if _, err := pool.Exec(ctx, stmt); err != nil {
				t.Fatalf("%s: %v", stmt, err)
			}
		}
	}
	before, there := tables()
	if !there {
		t.Fatal("Prepare did not create inv_manual_holding")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inv_stock_master (stock_code, use_yn) VALUES ($1, 'Y')`, itStockKR); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO inv_manual_holding (id, user_id, account_label, stock_code, quantity, avg_price, use_yn, create_dt)
		VALUES ($1, '01ITUSER000000000000000000', '키움', $2, $3, $4, $5, now())`
	if _, err := pool.Exec(ctx, insert, "01ITROW0000000000000000001", itStockKR, 1, 1, "Y"); err != nil {
		t.Fatal(err)
	}
	/* what the table itself refuses: the same label and stock twice in use, a quantity or price
	   of zero, a stock the master does not have. A deleted twin is fine. */
	for name, args := range map[string][]any{
		"duplicate":     {"01ITROW0000000000000000002", itStockKR, 1, 1, "Y"},
		"zero quantity": {"01ITROW0000000000000000003", itStockKR, 0, 1, "N"},
		"zero price":    {"01ITROW0000000000000000004", itStockKR, 1, 0, "N"},
		"unknown stock": {"01ITROW0000000000000000005", "NOSUCH", 1, 1, "Y"},
	} {
		if _, err := pool.Exec(ctx, insert, args...); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	if _, err := pool.Exec(ctx, insert, "01ITROW0000000000000000006", itStockKR, 1, 1, "N"); err != nil {
		t.Fatalf("a deleted twin: %v", err)
	}

	run(down)
	if n, there := tables(); there || n != before-1 {
		t.Fatalf("after Down: %d tables (was %d), inv_manual_holding there = %v", n, before, there)
	}
	var masters int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM inv_stock_master`).Scan(&masters); err != nil || masters != 1 {
		t.Fatalf("the stock master after Down: %d %v", masters, err)
	}
	run(strings.TrimPrefix(up, "-- +goose Up"))
	if n, there := tables(); !there || n != before {
		t.Fatalf("after Up again: %d tables (was %d), inv_manual_holding there = %v", n, before, there)
	}
	if _, err := pool.Exec(ctx, insert, "01ITROW0000000000000000001", itStockKR, 1, 1, "Y"); err != nil {
		t.Fatalf("insert after Up again: %v", err)
	}
}

/*
TestIntegrationManualHoldingFractionalQuantity runs 00008 on a real table: a quarter of a share
is stored and read back as it was written, the table still refuses zero, the Down stops while a
row holds a fraction and changes nothing, and with whole numbers only it goes back to bigint and
up again without losing a value.
*/
func TestIntegrationManualHoldingFractionalQuantity(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it_fraction")
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inv_stock_master (stock_code, use_yn) VALUES ($1, 'Y')`, itStockKR); err != nil {
		t.Fatal(err)
	}
	column := func() (typ string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT data_type FROM information_schema.columns
			WHERE table_name = 'inv_manual_holding' AND column_name = 'quantity'`).Scan(&typ); err != nil {
			t.Fatal(err)
		}
		return typ
	}
	if got := column(); got != "numeric" {
		t.Fatalf("quantity is %s after Prepare, want numeric", got)
	}

	const owner = "01ITFRACTIONOWNER000000000"
	repo := holding.NewRepository(pool)
	quarter, err := jv.Parse("0.25")
	if err != nil {
		t.Fatal(err)
	}
	creator := owner
	row := holding.Row{ID: ids.NewULID(), UserID: owner, AccountLabel: "소수", StockCode: itStockKR, Quantity: quarter,
		AvgPrice: jv.FromInt(1000), UseYn: ids.Yes, CreateDt: time.Now().UTC().Truncate(time.Microsecond), Creator: &creator}
	if wrote, err := repo.Insert(ctx, row, 10); err != nil || !wrote {
		t.Fatalf("insert of a quarter share: %v %v", wrote, err)
	}
	stored := func() (text string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT quantity::text FROM inv_manual_holding WHERE id = $1`, row.ID).Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	if got, err := repo.Find(ctx, owner, row.ID); err != nil || got == nil || got.Quantity.String() != "0.25" || stored() != "0.25000000" {
		t.Fatalf("read back: %+v %v, stored %s", got, err, stored())
	}
	if _, err := pool.Exec(ctx, `UPDATE inv_manual_holding SET quantity = 0 WHERE id = $1`, row.ID); err == nil {
		t.Fatal("the table took a quantity of zero")
	}

	raw, err := migrations.FS.ReadFile("00008_manual_holding_fractional_quantity.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "-- +goose Down")
	if !ok {
		t.Fatal("00008 has no Down")
	}
	_, rest, _ := strings.Cut(down, "-- +goose StatementBegin")
	guard, alter, ok := strings.Cut(rest, "-- +goose StatementEnd")
	if !ok {
		t.Fatal("the Down of 00008 has no statement marks")
	}
	/* goose runs a migration in one transaction: a Down that stops leaves the table as it was */
	runDown := func() error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, guard); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, alter)
			return err
		})
	}
	if err := runDown(); err == nil || column() != "numeric" || stored() != "0.25000000" {
		t.Fatalf("Down with a fraction in the table: %v, column %s, stored %s", err, column(), stored())
	}

	three := row
	three.Quantity = jv.FromInt(3)
	if ok, err := repo.Update(ctx, three); err != nil || !ok {
		t.Fatalf("update to three shares: %v %v", ok, err)
	}
	if err := runDown(); err != nil || column() != "bigint" || stored() != "3" {
		t.Fatalf("Down with whole numbers: %v, column %s, stored %s", err, column(), stored())
	}
	if _, err := pool.Exec(ctx, strings.TrimPrefix(up, "-- +goose Up")); err != nil {
		t.Fatalf("Up again: %v", err)
	}
	if got, err := repo.Find(ctx, owner, row.ID); err != nil || got == nil || got.Quantity.String() != "3" || column() != "numeric" ||
		stored() != "3.00000000" {
		t.Fatalf("after Up again: %+v %v, column %s, stored %s", got, err, column(), stored())
	}
}

/* streamRound opens the dashboard stream as u and returns its first n events, without comment lines. */
func streamRound(t *testing.T, base string, u authheader.User, n int) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", base+"/api/v1/invest/dashboard/stream?interval=300", nil)
	req.Header.Set(authheader.HeaderUserID, u.ID)
	req.Header.Set(authheader.HeaderUserRole, u.Role)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream status %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	var got bytes.Buffer
	events := func() string { return strings.ReplaceAll(got.String(), ":\n\n", "") }
	buf := make([]byte, 4096)
	for strings.Count(events(), "\n\n") < n {
		k, err := resp.Body.Read(buf)
		got.Write(buf[:k])
		if err != nil {
			t.Fatalf("stream ended after %q: %v", got.String(), err)
		}
	}
	return events()
}

/*
TestIntegrationAdoptFlyway builds a database the way the Java service left it (Flyway at V5,

	no goose table, the old one-key-per-broker constraint) and checks that Prepare records V1..V5
	without rerunning them, runs 00006 over a state table that is already there and 00007 to
	00011 after it, drops the constraint and keeps the data.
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
		// production may already have the state table, made by hand with looser types
		`DROP TABLE inv_kakao_oauth_state`,
		`CREATE TABLE inv_kakao_oauth_state (state varchar(100) PRIMARY KEY, user_id varchar(26) NOT NULL, expires_at timestamp NOT NULL, create_dt timestamp NOT NULL)`,
		`INSERT INTO inv_kakao_oauth_state VALUES ('keepstate', '01U', now() + interval '1 day', now())`,
		// the Java service never had the hand-written holdings; 00007 makes them
		`DROP TABLE inv_manual_holding`,
		// nor the dividends of 00009, which 00010 adds columns to
		`DROP TABLE inv_dividend_receipt`,
		`DROP TABLE inv_dividend_sync`,
		// the paths the Java service seeded for brokers that are no longer called; 00011 deletes them
		`INSERT INTO inv_broker_api_config (config_id, broker_code, api_type, http_method, path, use_yn, create_dt) VALUES
		 ('01ITOLDPATHKIS000000000000', 'KIS', 'TOKEN', 'POST', '/made-up', 'Y', now()),
		 ('01ITOLDPATHKIWOOM000000000', 'KIWOOM', 'TOKEN', 'POST', '/made-up', 'Y', now()),
		 ('01ITOLDPATHTOSS00000000000', 'TOSS', 'MADE_UP', 'GET', '/made-up', 'Y', now())`,
		`INSERT INTO inv_user_broker_key (id, user_id, broker_code, app_key, app_secret, use_yn, create_dt)
		 VALUES ('01KEEPKIWOOM00000000000000', '01U', 'KIWOOM', 'k', 's', 'Y', now())`,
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
	if err != nil || len(versions) != migrations.LastFlyway+6 || versions[len(versions)-1] != 11 {
		t.Fatalf("goose versions = %v, %v", versions, err)
	}
	var constraintLeft, kept bool
	if err := pool.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uq_inv_user_broker_key_user_broker'),
		EXISTS (SELECT 1 FROM inv_user_broker_key WHERE id = '01KEEP0000000000000000000')
		AND EXISTS (SELECT 1 FROM inv_kakao_oauth_state WHERE state = 'keepstate')`).Scan(&constraintLeft, &kept); err != nil {
		t.Fatal(err)
	}
	if constraintLeft || !kept {
		t.Fatalf("constraint left=%v, data kept=%v", constraintLeft, kept)
	}
	var unused, toss, oldKeys int
	if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE broker_code <> 'TOSS'), count(*) FILTER (WHERE broker_code = 'TOSS'),
		(SELECT count(*) FROM inv_user_broker_key WHERE id = '01KEEPKIWOOM00000000000000') FROM inv_broker_api_config`).Scan(&unused, &toss, &oldKeys); err != nil ||
		unused != 0 || toss != len(broker.DefaultConfigs)+1 || oldKeys != 1 {
		t.Fatalf("after 00011: %d paths of other brokers, %d of Toss, %d old keys, %v", unused, toss, oldKeys, err)
	}
	var quantityType string
	if err := pool.QueryRow(ctx, `SELECT format_type(atttypid, atttypmod) FROM pg_attribute
		WHERE attrelid = 'inv_manual_holding'::regclass AND attname = 'quantity'`).Scan(&quantityType); err != nil || quantityType != "numeric(24,8)" {
		t.Fatalf("00007 and 00008 after the Flyway versions: quantity is %q, %v", quantityType, err)
	}
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatalf("second Prepare: %v", err)
	}
}

/*
itToss is a made-up Toss over HTTP: a token per app key, one account each, and the dividend lines
of each app key, two on a page. Nothing in it is a real key, account or dividend.
*/
type itToss struct {
	mu    sync.Mutex
	lines map[string][]string
	/* pages counts the transactions calls */
	pages atomic.Int32
}

func (s *itToss) set(appKey string, lines ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines[appKey] = lines
}

func (s *itToss) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	who := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer token-of-")
	switch r.URL.Path {
	case "/oauth2/token":
		_ = r.ParseForm()
		_, _ = w.Write([]byte(`{"access_token":"token-of-` + r.Form.Get("client_id") + `","expires_in":3600}`))
	case "/api/v1/accounts":
		_, _ = w.Write([]byte(`{"result":[{"accountSeq":1,"accountType":"BROKERAGE","accountNo":"made-up-` + who + `"}]}`))
	case "/api/v1/exchange-rate":
		_, _ = w.Write([]byte(`{"result":{"rate":"1400"}}`))
	case "/api/v1/transactions":
		s.pages.Add(1)
		q := r.URL.Query()
		var lines []string
		for _, l := range s.lines[who] {
			var line struct{ SettlementDate string }
			_ = json.Unmarshal([]byte(l), &line)
			if line.SettlementDate >= q.Get("from") && (q.Get("to") == "" || line.SettlementDate <= q.Get("to")) {
				lines = append(lines, l)
			}
		}
		at, _ := strconv.Atoi(q.Get("cursor"))
		end, next, more := min(at+2, len(lines)), "null", "false"
		if end < len(lines) {
			next, more = `"`+strconv.Itoa(end)+`"`, "true"
		}
		_, _ = w.Write([]byte(`{"result":{"transactions":[` + strings.Join(lines[min(at, end):end], ",") + `],"nextCursor":` + next + `,"hasNext":` + more + `}}`))
	default:
		w.WriteHeader(503)
	}
}

func itDividend(code, day, currency, gross, tax, net string, cancelled bool) string {
	return `{"transactionType":"DIVIDEND","currency":"` + currency + `","symbol":"` + code + `","isinCode":null,"quantity":null,"filledPrice":null,
		"amount":"` + gross + `","commission":"0","tax":"` + tax + `","netAmount":"` + net + `","exchangeRate":null,"settlementDate":"` + day + `",
		"settled":true,"transactionTime":"` + day + `T09:00:00+09:00","isCancellation":` + strconv.FormatBool(cancelled) + `}`
}

/*
TestIntegrationDividends collects dividends from a made-up Toss into Postgres through the API:
reading them again, from the start too and with the key registered anew, adds nothing twice; a
cancelled one stops counting, and so does one Toss amended or no longer lists; nobody sees another user's; a deleted key leaves what was received,
a withdrawal nothing.
*/
func TestIntegrationDividends(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it_dividend")
	paths, err := Prepare(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.New(testKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inv_stock_master (stock_code, name_kr, use_yn) VALUES ($1, '가짜전자', 'Y')`, itStockKR); err != nil {
		t.Fatal(err)
	}
	toss := &itToss{lines: map[string][]string{}}
	fake := httptest.NewServer(toss)
	defer fake.Close()
	services := Build(pool, platform.Config{URLs: platform.URLs{Toss: fake.URL, Yahoo: fake.URL, Naver: fake.URL,
		KIND: fake.URL, Nasdaq: fake.URL, KakaoAuth: fake.URL, KakaoAPI: fake.URL}}, cipher, paths)
	srv := httptest.NewServer(Router(ctx, guard, services))
	defer srv.Close()

	const ann, ben = "01ITDIVIDENDANN00000000000", "01ITDIVIDENDBEN00000000000"
	call := func(userID, method, path string, body any, want int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, srv.URL+"/api/v1/invest"+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if userID != "" {
			req.Header.Set(authheader.HeaderUserID, userID)
			req.Header.Set(authheader.HeaderUserRole, authheader.RoleUser)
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
		var out struct{ Data map[string]any }
		_ = json.Unmarshal(raw, &out)
		return out.Data
	}
	register := func(userID, appKey string) string {
		t.Helper()
		return call(userID, "POST", "/broker-keys", map[string]any{"brokerCode": "TOSS", "appKey": appKey, "appSecret": "made-up"}, 200)["id"].(string)
	}
	list := func(userID, query string) []map[string]any {
		t.Helper()
		data := call(userID, "GET", "/dividends"+query, nil, 200)
		if data["collectFailed"] != false || data["collecting"] != false {
			t.Fatalf("collection = %v", data)
		}
		out := []map[string]any{}
		for _, d := range data["dividends"].([]any) {
			out = append(out, d.(map[string]any))
		}
		return out
	}
	rows := func(userID string) (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM inv_dividend_receipt WHERE user_id = $1`, userID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	/* old makes the last collection hours old, so the next screen collects again */
	old := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE inv_dividend_sync SET collected_dt = collected_dt - interval '3 hours'`); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE inv_user_broker_key SET create_dt = create_dt - interval '1 day', modify_dt = NULL`); err != nil {
			t.Fatal(err)
		}
	}

	call("", "GET", "/dividends", nil, 401)
	call("", "GET", "/dividends/summary", nil, 401)
	for _, id := range []string{ann, ben} {
		call(id, "POST", "/membership/join", nil, 200)
	}
	if got := list(ann, ""); len(got) != 0 || toss.pages.Load() != 0 {
		t.Fatalf("without a key: %v, %d calls", got, toss.pages.Load())
	}

	year := time.Now().In(time.FixedZone("KST", 9*3600)).Year()
	last := strconv.Itoa(year - 1)
	recent := itDividend(itStockUS, last+"-06-15", "USD", "2.5", "0.37", "2.13", false)
	twin := itDividend(itStockKR, last+"-04-20", "KRW", "1000", "154", "846", false)
	oldest := itDividend(itStockKR, "2020-04-20", "KRW", "500.5", "77", "423.5", false)
	toss.set("ann-app", recent, twin, twin, oldest)
	toss.set("ben-app", itDividend(itStockKR, last+"-04-20", "KRW", "7", "1", "6", false))
	annKey := register(ann, "ann-app")
	register(ben, "ben-app")

	got := list(ann, "")
	if len(got) != 4 || got[0]["stockCode"] != itStockUS || got[0]["payDate"] != last+"-06-15" || got[1]["stockName"] != "가짜전자" ||
		got[0]["netAmount"] != 2.13 || got[3]["grossAmount"] != 500.5 || got[0]["keyId"] != annKey {
		t.Fatalf("ann's dividends = %v", got)
	}
	if one := list(ann, "?stockCode="+itStockUS); len(one) != 1 {
		t.Fatalf("one stock = %v", one)
	}
	if bens := list(ben, ""); len(bens) != 1 || bens[0]["netAmount"] != 6.0 {
		t.Fatalf("ben's dividends = %v", bens)
	}
	/* 1692 won and 2.13 dollars at 1400 */
	net := func() any {
		t.Helper()
		return call(ann, "GET", "/dividends/summary?year="+last, nil, 200)["total"].(map[string]any)["netKrw"]
	}
	if v := net(); v != float64(1692+2982) {
		t.Fatalf("net of %s = %v", last, v)
	}
	sum := call(ann, "GET", "/dividends/summary?year="+last, nil, 200)
	months, stocks := sum["months"].([]any), sum["stocks"].([]any)
	if len(months) != 12 || months[3].(map[string]any)["netKrw"] != 1692.0 || len(stocks) != 2 || sum["usdKrwRate"] != 1400.0 || sum["fxBasis"] != "CURRENT" {
		t.Fatalf("summary = %v", sum)
	}
	if this := call(ann, "GET", "/dividends/summary", nil, 200); this["year"] != float64(year) || this["collectedAt"] == nil {
		t.Fatalf("this year = %v", this)
	}

	/* a second key that no collection has read yet: nobody may take the older time for all of it */
	repo := dividend.NewRepository(pool)
	if at, err := repo.CollectedAt(ctx, ann); err != nil || at == nil {
		t.Fatalf("collected at %v, %v", at, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inv_user_broker_key (id, user_id, broker_code, app_key, app_secret, use_yn, create_dt)
		VALUES ('01ITNEVERREAD0000000000000', $1, 'TOSS', 'x', 'x', 'Y', now())`, ann); err != nil {
		t.Fatal(err)
	}
	if at, err := repo.CollectedAt(ctx, ann); err != nil || at != nil {
		t.Fatalf("collected at %v with a key never read, %v", at, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM inv_user_broker_key WHERE id = '01ITNEVERREAD0000000000000'`); err != nil {
		t.Fatal(err)
	}

	/* the same history again: from a week before the last time, and from the very start */
	asked := toss.pages.Load()
	old()
	if got = list(ann, ""); len(got) != 4 || rows(ann) != 4 || toss.pages.Load() == asked {
		t.Fatalf("second collection: %d listed, %d rows, %d calls", len(got), rows(ann), toss.pages.Load()-asked)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM inv_dividend_sync`); err != nil {
		t.Fatal(err)
	}
	if got = list(ann, ""); len(got) != 4 || rows(ann) != 4 {
		t.Fatalf("collection from the start: %d listed, %d rows", len(got), rows(ann))
	}

	/* Toss drops one of the twins and shows its cancellation, dated today */
	today := time.Now().In(time.FixedZone("KST", 9*3600)).Format(time.DateOnly)
	toss.set("ann-app", itDividend(itStockKR, today, "KRW", "1000", "154", "846", true), recent, twin, oldest)
	for range 2 {
		old()
		cancelled := 0
		for _, d := range list(ann, "") {
			if d["cancelled"] == true {
				cancelled++
			}
		}
		if cancelled != 2 || rows(ann) != 5 || net() != float64(846+2982) {
			t.Fatalf("after a cancellation: %d cancelled, %d rows, net %v", cancelled, rows(ann), net())
		}
	}

	/* Toss amends a line, takes that back, leaves one out for a moment, and then for good. The lines are
	older than a week, so each time the account is read from the start, as on a Sunday. Two servers read
	at once, each with two keys of the one account */
	twoKey := register(ann, "two-app")
	other := Build(pool, platform.Config{URLs: platform.URLs{Toss: fake.URL, Yahoo: fake.URL, Naver: fake.URL,
		KIND: fake.URL, Nasdaq: fake.URL, KakaoAuth: fake.URL, KakaoAPI: fake.URL}}, cipher, paths)
	cancellation := itDividend(itStockKR, today, "KRW", "1000", "154", "846", true)
	amended := itDividend(itStockUS, last+"-06-15", "USD", "2.5", "0.5", "2", false)
	for _, step := range []struct {
		name   string
		lines  []string
		listed int
		net    float64
		/* later: twenty hours have gone by since a line was first missing */
		later bool
	}{
		{"amended", []string{cancellation, amended, twin, oldest}, 5, 846 + 2800, false},
		{"amended back", []string{cancellation, recent, twin, oldest}, 5, 846 + 2982, false},
		{"missing", []string{cancellation, recent, oldest}, 5, 846 + 2982, false},
		{"missing again the same day", []string{cancellation, recent, oldest}, 5, 846 + 2982, false},
		{"back", []string{cancellation, recent, twin, oldest}, 5, 846 + 2982, true},
		{"missing anew", []string{cancellation, recent, oldest}, 5, 846 + 2982, true},
		{"missing twenty hours later", []string{cancellation, recent, oldest}, 4, 2982, true},
		{"back after it was gone", []string{cancellation, recent, twin, oldest}, 5, 846 + 2982, false},
	} {
		toss.set("ann-app", step.lines...)
		toss.set("two-app", step.lines...)
		old()
		if step.later {
			if _, err := pool.Exec(ctx, `UPDATE inv_dividend_receipt SET missed_dt = missed_dt - interval '20 hours'`); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := pool.Exec(ctx, `UPDATE inv_dividend_sync SET whole_dt = NULL`); err != nil {
			t.Fatal(err)
		}
		asked = toss.pages.Load()
		var wg sync.WaitGroup
		for _, s := range []*Services{services, other} {
			wg.Go(func() { s.Dividends.CollectAll(ctx) })
		}
		wg.Wait()
		if toss.pages.Load() == asked {
			t.Fatalf("%s: nothing was read", step.name)
		}
		if got = list(ann, ""); len(got) != step.listed || net() != step.net || rows(ann) != 6 {
			t.Fatalf("%s: %d listed, net %v, %d rows", step.name, len(got), net(), rows(ann))
		}
	}

	call(ann, "DELETE", "/broker-keys/"+twoKey, nil, 200)

	/* a deleted key leaves what was received; registered again it adds nothing twice */
	call(ann, "DELETE", "/broker-keys/"+annKey, nil, 200)
	if got = list(ann, ""); len(got) != 5 {
		t.Fatalf("after the key was deleted: %v", got)
	}
	register(ann, "ann-app")
	if got = list(ann, ""); len(got) != 5 || rows(ann) != 6 {
		t.Fatalf("registered again: %d listed, %d rows", len(got), rows(ann))
	}

	/* pages of the list on real rows: more than fifty, three on each day */
	if _, err := pool.Exec(ctx, `INSERT INTO inv_dividend_receipt (id, user_id, broker_code, broker_key_id, account_ref, toss_tx_key, stock_code, pay_date,
			currency, gross_amount, tax_amount, net_amount, cancel_yn, create_dt)
		SELECT 'ITPAGE' || lpad(i::text, 20, '0'), $1, 'TOSS', 'k', 'r', 'page-' || i, 'PAGED', date '2010-01-01' + i / 3, 'KRW', 1, NULL, 1, 'N', now()
		FROM generate_series(1, 120) i`, ben); err != nil {
		t.Fatal(err)
	}
	seen, cursor := map[string]bool{}, ""
	for pages := 1; ; pages++ {
		data := call(ben, "GET", "/dividends?stockCode=PAGED&cursor="+cursor, nil, 200)
		for _, d := range data["dividends"].([]any) {
			seen[d.(map[string]any)["id"].(string)] = true
		}
		if data["hasNext"] != true {
			if pages != 3 || len(seen) != 120 {
				t.Fatalf("%d pages, %d rows", pages, len(seen))
			}
			break
		}
		cursor = data["nextCursor"].(string)
	}

	/* the daily run finds a user whose collection is old */
	old()
	asked = toss.pages.Load()
	services.Dividends.CollectAll(ctx)
	if toss.pages.Load() == asked || rows(ann) != 6 || rows(ben) != 121 {
		t.Fatalf("daily run: %d calls, %d and %d rows", toss.pages.Load()-asked, rows(ann), rows(ben))
	}

	/* withdrawal, twice; a collection that ends after it stores nothing */
	var keyID string
	if err := pool.QueryRow(ctx, `SELECT id FROM inv_user_broker_key WHERE user_id = $1 AND use_yn = 'Y'`, ann).Scan(&keyID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := RemoveUser(ctx, pool, ann); err != nil {
			t.Fatal(err)
		}
	}
	amount := jv.FromInt(1)
	late := dividend.Batch{KeyID: keyID, UserID: ann, AccountRef: "ref", CollectedAt: time.Now().UTC(), Complete: true,
		Rows: []dividend.Receipt{{BrokerCode: "TOSS", TxKey: "late-1", StockCode: itStockKR, PayDate: time.Now().UTC(), Currency: "KRW", Net: &amount}}}
	if _, err := repo.Save(ctx, late); err == nil {
		t.Fatal("a collection was stored for a user who left")
	}
	var syncs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM inv_dividend_sync WHERE user_id = $1`, ann).Scan(&syncs); err != nil || syncs != 0 || rows(ann) != 0 {
		t.Fatalf("after the withdrawal: %d rows, %d syncs, %v", rows(ann), syncs, err)
	}
	if rows(ben) != 121 {
		t.Fatalf("ben has %d rows after ann left", rows(ben))
	}
}

/*
TestIntegrationDividendMigration runs the Down of 00009 and its Up again through goose's own
statement rules (no function bodies in it, so a split at ";" is the same): only its two tables
and one column go and come back, and a hand-written holding stays.
*/
func TestIntegrationDividendMigration(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it_dividend_down")
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	raw, err := migrations.FS.ReadFile("00009_dividend.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "-- +goose Down")
	if !ok {
		t.Fatal("00009 has no Down")
	}
	shape := func() (tables, dividendTables, column int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE tablename IN ('inv_dividend_receipt', 'inv_dividend_sync')),
			(SELECT count(*) FROM information_schema.columns WHERE table_name = 'inv_manual_holding' AND column_name = 'dividend_per_share')
			FROM pg_tables WHERE schemaname = 'public'`).Scan(&tables, &dividendTables, &column); err != nil {
			t.Fatal(err)
		}
		return tables, dividendTables, column
	}
	before, two, one := shape()
	if two != 2 || one != 1 {
		t.Fatalf("Prepare made %d tables and %d columns", two, one)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inv_stock_master (stock_code, use_yn) VALUES ($1, 'Y')`, itStockKR); err != nil {
		t.Fatal(err)
	}
	const owner = "01ITDIVIDENDOWNER000000000"
	repo := holding.NewRepository(pool)
	creator, perShare := owner, jv.FromInt(361)
	row := holding.Row{ID: ids.NewULID(), UserID: owner, AccountLabel: "배당", StockCode: itStockKR, Quantity: jv.FromInt(3), AvgPrice: jv.FromInt(1000),
		DividendPerShare: &perShare, UseYn: ids.Yes, CreateDt: time.Now().UTC().Truncate(time.Microsecond), Creator: &creator}
	if wrote, err := repo.Insert(ctx, row, 10); err != nil || !wrote {
		t.Fatalf("insert: %v %v", wrote, err)
	}
	if got, err := repo.Find(ctx, owner, row.ID); err != nil || got == nil || got.DividendPerShare == nil || got.DividendPerShare.Trimmed().PlainString() != "361" {
		t.Fatalf("read back: %+v %v", got, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE inv_manual_holding SET dividend_per_share = -1 WHERE id = $1`, row.ID); err == nil {
		t.Fatal("the table took a negative dividend")
	}
	run := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	run(down)
	if n, two, one := shape(); n != before-2 || two != 0 || one != 0 {
		t.Fatalf("after Down: %d tables (was %d), %d of 00009, %d columns", n, before, two, one)
	}
	var held int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM inv_manual_holding WHERE id = $1`, row.ID).Scan(&held); err != nil || held != 1 {
		t.Fatalf("the holding after Down: %d %v", held, err)
	}
	run(strings.TrimPrefix(up, "-- +goose Up"))
	if n, two, one := shape(); n != before || two != 2 || one != 1 {
		t.Fatalf("after Up again: %d tables (was %d), %d of 00009, %d columns", n, before, two, one)
	}
	if got, err := repo.Find(ctx, owner, row.ID); err != nil || got == nil || got.DividendPerShare != nil {
		t.Fatalf("after Up again: %+v %v", got, err)
	}
}

/*
TestIntegrationDividendListedMigration runs the Down of 00010 and its Up again: a dividend and a
collection stored before it stay, count, and have the account read from the start next.
*/
func TestIntegrationDividendListedMigration(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it_dividend_listed")
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	raw, err := migrations.FS.ReadFile("00010_dividend_listed.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "-- +goose Down")
	if !ok {
		t.Fatal("00010 has no Down")
	}
	run := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	columns := func() (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_name IN ('inv_dividend_receipt', 'inv_dividend_sync')
			AND column_name IN ('seen_dt', 'missed_dt', 'gone_yn', 'whole_dt')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := columns(); n != 4 {
		t.Fatalf("Prepare made %d of the 4 columns", n)
	}
	run(down)
	if n := columns(); n != 0 {
		t.Fatalf("%d columns after Down", n)
	}
	const owner = "01ITDIVIDENDLISTED00000000"
	run(`INSERT INTO inv_dividend_receipt (id, user_id, broker_code, broker_key_id, account_ref, toss_tx_key, stock_code, pay_date,
			currency, gross_amount, tax_amount, net_amount, cancel_yn, create_dt)
		VALUES ('ITLISTED000000000000000001', '` + owner + `', 'TOSS', 'k', 'r', 'listed-1', 'KEPT', date '2020-01-02', 'KRW', 5, 0, 5, 'N', now())`)
	run(`INSERT INTO inv_dividend_sync (broker_key_id, account_ref, user_id, collected_dt) VALUES ('k', 'r', '` + owner + `', now())`)
	run(strings.TrimPrefix(up, "-- +goose Up"))
	repo := dividend.NewRepository(pool)
	if n := columns(); n != 4 {
		t.Fatalf("%d columns after Up again", n)
	}
	if got, err := repo.List(ctx, owner, "", nil, 10); err != nil || len(got) != 1 {
		t.Fatalf("the dividend after Up again: %+v %v", got, err)
	}
	if got, err := repo.Sums(ctx, owner, 2020); err != nil || len(got) != 1 || got[0].Net.PlainString() != "5" {
		t.Fatalf("its sum: %+v %v", got, err)
	}
	if at, whole, missing, err := repo.Since(ctx, "k", "r", time.Now().UTC()); err != nil || at == nil || whole != nil || missing {
		t.Fatalf("last read %v, from the start %v, missing %v, %v", at, whole, missing, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE inv_dividend_receipt SET gone_yn = 'X'`); err == nil {
		t.Fatal("the table took a gone_yn that is neither Y nor N")
	}
}

/*
TestIntegrationDividendMissing asks Since about accounts with one made-up dividend each: only a row
of the same user and account that was missing, and is not gone for longer than asked, is missing.
*/
func TestIntegrationDividendMissing(t *testing.T) {
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_invest_it_dividend_missing")
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	const owner, stranger = "01ITDIVIDENDMISSING0000000", "01ITDIVIDENDSTRANGER000000"
	now := time.Now().UTC().Truncate(time.Microsecond)
	since := now.AddDate(0, 0, -14)
	day := func(n int) *time.Time {
		at := now.AddDate(0, 0, -n)
		return &at
	}
	repo := dividend.NewRepository(pool)
	for i, c := range []struct {
		name   string
		user   string
		missed *time.Time
		gone   string
		want   bool
	}{
		{"listed", owner, nil, "N", false},
		{"missing once", owner, day(1), "N", true},
		{"missing once long ago", owner, day(30), "N", true},
		{"gone lately", owner, day(13), "Y", true},
		{"gone at the bound", owner, day(14), "Y", true},
		{"gone long ago", owner, day(15), "Y", false},
		{"of another user", stranger, day(1), "N", false},
	} {
		n := strconv.Itoa(i)
		ref := "ref-" + n
		if _, err := pool.Exec(ctx, `INSERT INTO inv_dividend_receipt (id, user_id, broker_code, broker_key_id, account_ref, toss_tx_key, stock_code, pay_date,
				currency, gross_amount, tax_amount, net_amount, cancel_yn, create_dt, missed_dt, gone_yn)
			VALUES ($1, $2, 'TOSS', 'k', $3, $4, 'MISSED', date '2020-01-02', 'KRW', 5, 0, 5, 'N', now(), $5, $6)`,
			"ITMISSED00000000000000000"+n, c.user, ref, "missed-"+n, c.missed, c.gone); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO inv_dividend_sync (broker_key_id, account_ref, user_id, collected_dt, whole_dt)
			VALUES ('k', $1, $2, $3, $3)`, ref, owner, now); err != nil {
			t.Fatal(err)
		}
		last, whole, missing, err := repo.Since(ctx, "k", ref, since)
		if err != nil || last == nil || !last.Equal(now) || whole == nil || !whole.Equal(now) || missing != c.want {
			t.Errorf("%s: last read %v, from the start %v, missing %v, %v", c.name, last, whole, missing, err)
		}
	}
	if last, whole, missing, err := repo.Since(ctx, "k", "never-read", since); err != nil || last != nil || whole != nil || missing {
		t.Errorf("never read: last read %v, from the start %v, missing %v, %v", last, whole, missing, err)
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
