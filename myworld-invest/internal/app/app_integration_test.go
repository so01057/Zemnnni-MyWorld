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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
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
	cfg := platform.Config{URLs: platform.URLs{Toss: dead.URL, KIS: dead.URL, Kiwoom: dead.URL, Yahoo: dead.URL, Naver: naver.URL,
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
		"brokerCode": "TOSS", "appKey": tossApp, "appSecret": "토스 시크릿", "accountNo": "7", "nickname": "메인"}, 200)["data"].(map[string]any)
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
	if plain, err := cipher.Decrypt(storedSecret); err != nil || plain != "토스 시크릿" || storedKey == tossApp {
		t.Fatalf("stored secret %q -> %q, %v (key stored as %q)", storedSecret, plain, err, storedKey)
	}
	call(user, "POST", "/api/v1/invest/broker-keys", map[string]any{"brokerCode": "NOPE", "appKey": "a", "appSecret": "b"}, 400)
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
			VALUES ($1, $2, 'KIS', $3, $4, '옛 키', 'Y', now())`, id, owner, staleApp, staleSecret); err != nil {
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
	if dash["hasKeys"] != true || stale == nil || stale["reason"] != "DECRYPT_FAILED" || stale["brokerCode"] != "KIS" ||
		stale["accountNickname"] != "옛 키" || stale["message"] == "" {
		t.Fatalf("dashboard with a stale key = %v", dash)
	}
	if events := streamRound(t, srv.URL, user, 1); !strings.HasPrefix(events, "event:dashboard\n") || !strings.Contains(events, staleID) {
		t.Fatalf("stream with a stale key = %q", events)
	}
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
	if list := call(user, "GET", "/api/v1/invest/notification/settings/"+sid+"/watchlist", nil, 200)["data"].([]any); len(list) != 1 ||
		list[0].(map[string]any)["include"] != false {
		t.Fatalf("watch list after upsert = %v", list)
	}
	call(other, "DELETE", "/api/v1/invest/notification/settings/"+sid+"/watchlist/"+watch["id"].(string), nil, 403)
	if code := call(user, "DELETE", "/api/v1/invest/notification/settings/"+sid+"/watchlist/nope", nil, 404)["code"]; code != "INV007" {
		t.Fatalf("missing watch code %v", code)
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
		(SELECT count(*) FROM inv_manual_holding WHERE user_id = $1)`, user.ID, sid).Scan(&left); err != nil {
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
	bad := call(keyless, "POST", path, row("", itStockKR, 1.5, 0), 400)
	if errs, _ := bad["errors"].(map[string]any); len(errs) != 3 || errs["accountLabel"] == nil || errs["quantity"] == nil || errs["avgPrice"] == nil {
		t.Fatalf("field errors = %v", bad)
	}
	unknown := call(keyless, "POST", path, row("키움", "999999", 1, 1), 400)
	if errs, _ := unknown["errors"].(map[string]any); errs["stockCode"] == nil {
		t.Fatalf("unknown stock = %v", unknown)
	}

	/* someone else's row is 403, a missing one 404, and neither changes anything */
	if denied := call(failing, "PUT", path+"/"+id, row("키움", itStockKR, 99, 1), 403); denied["code"] != "INV012" {
		t.Fatalf("put by another user = %v", denied)
	}
	call(failing, "DELETE", path+"/"+id, nil, 403)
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
	var quantity int64
	var price, useYn, creator, modifier string
	if err := pool.QueryRow(ctx, `SELECT quantity, avg_price::text, use_yn, creator, modifier FROM inv_manual_holding
		WHERE id = $1 AND user_id = $2 AND modify_dt >= create_dt`, id, keyless.ID).Scan(&quantity, &price, &useYn, &creator, &modifier); err != nil {
		t.Fatal(err)
	}
	if quantity != 20 || price != "1000.00000000" || useYn != "Y" || creator != keyless.ID || modifier != keyless.ID {
		t.Fatalf("stored row = %d %s %s %s %s", quantity, price, useYn, creator, modifier)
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
		VALUES ($1, $2, 'KIS', 'not a cipher text', 'not a cipher text', '옛 키', 'Y', now())`, brokenKey, failing.ID); err != nil {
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

/* streamRound opens the dashboard stream as u and returns its first n events. */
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
	buf := make([]byte, 4096)
	for strings.Count(got.String(), "\n\n") < n {
		k, err := resp.Body.Read(buf)
		got.Write(buf[:k])
		if err != nil {
			t.Fatalf("stream ended after %q: %v", got.String(), err)
		}
	}
	return got.String()
}

/*
TestIntegrationAdoptFlyway builds a database the way the Java service left it (Flyway at V5,

	no goose table, the old one-key-per-broker constraint) and checks that Prepare records V1..V5
	without rerunning them, runs 00006 over a state table that is already there and 00007 after
	it, drops the constraint and keeps the data.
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
	if err != nil || len(versions) != migrations.LastFlyway+2 || versions[len(versions)-1] != 7 {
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
	if _, err := pool.Exec(ctx, `SELECT 1 FROM inv_manual_holding`); err != nil {
		t.Fatalf("00007 after the Flyway versions: %v", err)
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
