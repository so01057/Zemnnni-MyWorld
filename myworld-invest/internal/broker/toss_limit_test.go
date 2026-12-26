package broker_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dashboard"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/notification"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
)

/* made-up credentials: nothing here is a real key, token or account */
const (
	testAppKey    = "test-app-key"
	testAppSecret = "test-app-secret"
)

/* tossLimitOf is what Toss documents per group and second (overview.md "Rate Limits") */
var tossLimitOf = map[string]int{"AUTH": 5, "ACCOUNT": 1, "ASSET": 5, "TRANSACTION": 5, "MARKET_INFO": 3, "MARKET_DATA_CHART": 20}

var tossGroupOf = map[string]string{
	"/oauth2/token":         "AUTH",
	"/api/v1/accounts":      "ACCOUNT",
	"/api/v1/holdings":      "ASSET",
	"/api/v1/transactions":  "TRANSACTION",
	"/api/v1/exchange-rate": "MARKET_INFO",
	"/api/v1/candles":       "MARKET_DATA_CHART",
}

/*
fakeToss is a Toss without a network that keeps Toss's limits: a call over its group's limit

	and app key in the last second, or one the test told it to refuse, is a 429. It runs on the test's clock.
*/
type fakeToss struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	refuse map[string]int
	/* fail is the status a group answers with until the test clears it */
	fail map[string]int
	/* takes is how long a group holds its answer back (never: it does not answer). The call ends
	   before that with the caller's ctx, or after the 60 seconds of httpx.Broker. slowFor names
	   the one app key it is about, "" for all */
	takes   map[string]time.Duration
	slowFor string
	/* failFor names the one app key fail is about, "" for all */
	failFor string
	/* foreign puts a US stock worth 10 USD (14000 KRW) in every account but domesticOnly */
	foreign      bool
	domesticOnly string
	/* rate is the exchange rate it answers */
	rate string
	/* noAccounts makes the account list empty */
	noAccounts bool
	/* apps is the app key each token was issued for, and recent the calls per app key and group */
	apps   map[string]string
	recent map[string][]time.Time
	/* cut is how many calls the caller gave up on */
	cut     int
	retry   string
	refused int
}

func newFakeToss() *fakeToss {
	return &fakeToss{hits: map[string][]time.Time{}, refuse: map[string]int{}, fail: map[string]int{}, takes: map[string]time.Duration{},
		apps: map[string]string{}, recent: map[string][]time.Time{}, rate: "1400"}
}

func (f *fakeToss) client() *broker.TossClient {
	paths := &broker.Paths{}
	paths.Load(broker.DefaultConfigs)
	c := broker.NewTossClient("http://toss.test", paths)
	c.SetSend(f.send)
	return c
}

const never = time.Hour

/* hold waits like a Toss that is slow or does not answer */
func (f *fakeToss) hold(ctx context.Context, rawURL string, takes time.Duration) error {
	t := time.NewTimer(min(takes, httpx.Broker.Timeout))
	defer t.Stop()
	select {
	case <-ctx.Done():
		f.set(func() { f.cut++ })
		return &url.Error{Op: "Get", URL: rawURL, Err: ctx.Err()}
	case <-t.C:
		if takes >= httpx.Broker.Timeout {
			return &url.Error{Op: "Get", URL: rawURL, Err: context.DeadlineExceeded}
		}
		return nil
	}
}

/* set changes what the fake does while calls are under way */
func (f *fakeToss) set(do func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	do()
}

func (f *fakeToss) send(ctx context.Context, _, rawURL string, form []byte, headers ...string) (map[string]any, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	group, ok := tossGroupOf[u.Path]
	if !ok {
		return nil, &httpx.StatusError{Status: 404}
	}
	f.mu.Lock()
	app, account := "", ""
	if group == "AUTH" {
		q, _ := url.ParseQuery(string(form))
		app = q.Get("client_id")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i] == "Authorization" {
			app = f.apps[strings.TrimPrefix(headers[i+1], "Bearer ")]
		}
		if headers[i] == "X-Tossinvest-Account" {
			account = headers[i+1]
		}
	}
	now := time.Now()
	recent, lane := 0, app+" "+group
	for _, at := range f.recent[lane] {
		if now.Sub(at) < time.Second {
			recent++
		}
	}
	f.recent[lane] = append(f.recent[lane], now)
	f.hits[group] = append(f.hits[group], now)
	if takes := f.takes[group]; takes > 0 && (f.slowFor == "" || f.slowFor == app) {
		f.mu.Unlock()
		if err := f.hold(ctx, rawURL, takes); err != nil {
			return nil, err
		}
		f.mu.Lock()
	}
	defer f.mu.Unlock()
	fail := f.fail[group]
	if f.failFor != "" && f.failFor != app {
		fail = 0
	}
	if st := fail; st != 0 && st != 429 {
		return nil, &httpx.StatusError{Status: st}
	}
	if recent >= tossLimitOf[group] || f.refuse[group] > 0 || fail == 429 {
		if f.refuse[group] > 0 {
			f.refuse[group]--
		}
		f.refused++
		return nil, &httpx.StatusError{Status: 429, ContentType: "application/json", RetryAfter: f.retry,
			Body: `{"error":{"code":"rate-limit-exceeded"}}`}
	}
	body := ""
	switch group {
	case "AUTH":
		token := fmt.Sprintf("token-%d", len(f.hits[group]))
		f.apps[token] = app
		body = fmt.Sprintf(`{"access_token":"%s","expires_in":3600}`, token)
	case "ACCOUNT":
		body = `{"result":[{"accountSeq":7},{"accountSeq":8}]}`
		if f.noAccounts {
			body = `{"result":[]}`
		}
	case "ASSET":
		/* the amount tells one answer from the next */
		body = fmt.Sprintf(`{"result":{"marketValue":{"amount":{"krw":"%d","usd":"0"}},"items":[]}}`, 1000+len(f.hits[group]))
		if f.foreign && account != f.domesticOnly {
			body = fmt.Sprintf(`{"result":{"marketValue":{"amount":{"krw":"%d","usd":"10"}},"items":[{"symbol":"TESTB","currency":"USD",
				"quantity":"1","marketValue":{"amount":"10","purchaseAmount":"8"}}]}}`, 1000+len(f.hits[group]))
		}
	case "TRANSACTION":
		body = `{"result":{"transactions":[],"nextCursor":null,"hasNext":false}}`
	case "MARKET_INFO":
		body = fmt.Sprintf(`{"result":{"rate":"%s"}}`, f.rate)
	case "MARKET_DATA_CHART":
		body = `{"result":{"candles":[]}}`
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (f *fakeToss) count(group string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.hits[group])
}

/* busiest is the most calls of a group that fell into one second */
func (f *fakeToss) busiest(group string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	times := append([]time.Time{}, f.hits[group]...)
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	most := 0
	for i := range times {
		n := 0
		for j := i; j < len(times) && times[j].Sub(times[i]) < time.Second; j++ {
			n++
		}
		most = max(most, n)
	}
	return most
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return buf
}

func logLines(t *testing.T, log, part string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", line)
		}
		if msg, _ := m["msg"].(string); strings.Contains(msg, part) {
			out = append(out, m)
		}
	}
	return out
}

type oneKey struct{}

func (oneKey) Decrypted(context.Context, string) ([]broker.Key, []broker.Key, error) {
	return []broker.Key{{ID: "k1", UserID: "u1", BrokerCode: broker.Toss, AppKey: testAppKey, AppSecret: testAppSecret}}, nil, nil
}

type noQuotes struct{}

func (noQuotes) Quote(context.Context, string) (stock.Quote, error) { return stock.Quote{}, nil }

func TestTossCallsStayUnderTheLimitsWhenStreamsBriefAndTokenOverlap(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		toss := f.client()
		svc := dashboard.NewService(oneKey{}, broker.NewClients(toss))
		brief := notification.NewBriefBuilder(svc, noQuotes{})
		ctx := context.Background()
		start := time.Now()
		const span = 2 * time.Minute
		var wg sync.WaitGroup
		loop := func(every time.Duration, do func()) {
			wg.Go(func() {
				for time.Since(start) < span {
					do()
					time.Sleep(every)
				}
			})
		}
		/* three tabs of one user, each asking for a round every 5 seconds */
		for range 3 {
			loop(5*time.Second, func() {
				res, _, err := svc.Shared(ctx, "u1", broker.Toss)
				if err != nil || len(res.FailedBrokers) != 0 || res.Stale {
					t.Errorf("stream round: err %v failed %v stale %v", err, res.FailedBrokers, res.Stale)
				}
			})
		}
		/* briefs that start with a stream round and between rounds */
		loop(20*time.Second, func() {
			b := brief.Collect(ctx, "u1", nil)
			if !strings.Contains(b.KakaoText(), "총 자산") || !strings.Contains(b.HTMLEmail(), "포트폴리오 요약") {
				t.Error("brief has no summary")
			}
		})
		/* the one-off dashboard (a reload) */
		loop(7*time.Second, func() {
			if res, err := svc.Build(ctx, "u1"); err != nil || len(res.FailedBrokers) != 0 {
				t.Errorf("dashboard: err %v failed %v", err, res.FailedBrokers)
			}
		})
		/* the quote connection asking for its token */
		loop(2*time.Second, func() {
			if _, err := toss.Token(ctx, testAppKey, testAppSecret); err != nil {
				t.Errorf("token: %v", err)
			}
		})
		wg.Wait()

		if f.refused != 0 {
			t.Fatalf("Toss answered 429 %d times", f.refused)
		}
		for group, limit := range tossLimitOf {
			if got := f.busiest(group); got > limit {
				t.Errorf("%s: %d calls in one second, limit %d", group, got, limit)
			}
		}
		if got := f.count("ACCOUNT"); got != 1 {
			t.Errorf("account list was read %d times in %s, want 1", got, span)
		}
		if got := f.count("AUTH"); got != 1 {
			t.Errorf("token was issued %d times, want 1", got)
		}
		/* the transactions of an account are read once a minute, however many rounds ask */
		if f.count("ASSET") < 10 || f.count("TRANSACTION") < 1 || f.count("TRANSACTION") > f.count("ASSET")/4 {
			t.Errorf("rounds that reached Toss: holdings %d, transactions %d", f.count("ASSET"), f.count("TRANSACTION"))
		}
	})
}

/* without the spacing the same two calls land in one second: the fake does refuse like Toss */
func TestFakeTossRefusesOverTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		for i := range 2 {
			_, err := f.send(context.Background(), "GET", "http://toss.test/api/v1/accounts", nil)
			var st *httpx.StatusError
			if refused := errors.As(err, &st) && st.Status == 429; refused != (i == 1) {
				t.Fatalf("call %d: err %v", i, err)
			}
		}
	})
}

func TestToss429RestsTheGroupThenRecovers(t *testing.T) {
	buf := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		c := f.client()
		ctx := context.Background()
		start := time.Now()
		at := func() time.Duration { return time.Since(start) }
		balance := func() (broker.Balance, error) { return c.FetchBalance(ctx, testAppKey, testAppSecret, nil) }

		/* nothing to show yet: the 429 is a failure, of the kind "rate limited", after one more
		   try at the end of Retry-After */
		f.refuse["ASSET"], f.retry = 2, "3"
		_, err := balance()
		var api *broker.APIError
		if !errors.As(err, &api) || api.Kind != broker.FailLimited || api.Status != 429 {
			t.Fatalf("first balance: %v", err)
		}
		if at() != 3*time.Second || f.count("ASSET") != 2 {
			t.Fatalf("after %s, %d holdings calls; want the second try 3s later", at(), f.count("ASSET"))
		}

		/* the next call waits out the rest and gets a new answer */
		b, err := balance()
		if err != nil || b.Stale || at() != 6*time.Second || f.count("ASSET") != 3 {
			t.Fatalf("recovery: err %v stale %v at %s calls %d", err, b.Stale, at(), f.count("ASSET"))
		}
		fresh := b.TotalEvaluationAmount.String()

		/* no Retry-After: 1s, then 2s. Meanwhile the last balance stands in, marked stale. The
		   call itself went 250ms after the one before it, the gap of its group */
		f.refuse["ASSET"], f.retry = 2, ""
		b, err = balance()
		if err != nil || !b.Stale || b.TotalEvaluationAmount.String() != fresh || at() != 7250*time.Millisecond {
			t.Fatalf("stale: err %v stale %v amount %s at %s", err, b.Stale, b.TotalEvaluationAmount, at())
		}
		/* a rest longer than a call may wait: the call is not sent at all */
		f.refuse["ASSET"], f.retry = 1, "60"
		b, err = balance()
		if err != nil || !b.Stale || at() != 9250*time.Millisecond || f.count("ASSET") != 6 {
			t.Fatalf("long rest: err %v stale %v at %s calls %d", err, b.Stale, at(), f.count("ASSET"))
		}
		b, err = balance()
		if err != nil || !b.Stale || at() != 9250*time.Millisecond || f.count("ASSET") != 6 {
			t.Fatalf("during the rest: err %v stale %v at %s calls %d", err, b.Stale, at(), f.count("ASSET"))
		}
		if txs, err := c.FetchTransactions(ctx, testAppKey, testAppSecret, nil); err != nil || txs == nil {
			t.Fatalf("trades during the rest: %v %v", txs, err)
		}

		/* one line for the group in this minute, with the group and the pause only */
		lines := logLines(t, buf.String(), "호출 한도 초과")
		if len(lines) != 1 || lines[0]["group"] != "ASSET" || lines[0]["pauseMs"] != float64(3000) || len(lines[0]) != 5 {
			t.Fatalf("429 lines = %v", lines)
		}
		if busy := logLines(t, buf.String(), "호출 차례"); len(busy) != 1 || busy[0]["group"] != "ASSET" || len(busy[0]) != 5 {
			t.Fatalf("busy lines = %v", busy)
		}
		if failed := logLines(t, buf.String(), "증권사 호출 실패"); len(failed) != 0 {
			t.Fatalf("a 429 wrote the general failure line: %v", failed)
		}
		for _, secret := range []string{testAppKey, testAppSecret, "token-1"} {
			if strings.Contains(buf.String(), secret) {
				t.Fatalf("log has %q", secret)
			}
		}

		time.Sleep(60 * time.Second)
		if b, err = balance(); err != nil || b.Stale || b.TotalEvaluationAmount.String() == fresh {
			t.Fatalf("after the rest: err %v stale %v amount %s", err, b.Stale, b.TotalEvaluationAmount)
		}
	})
}

func TestToss429OnTheTokenIsNotARefusedKey(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		c := f.client()
		ctx := context.Background()
		start := time.Now()
		f.refuse["AUTH"], f.retry = 1, "2"
		_, err := c.Token(ctx, testAppKey, testAppSecret)
		var api *broker.APIError
		/* the token call is a POST: the 429 is its answer, it is not sent a second time */
		if !errors.As(err, &api) || api.Kind != broker.FailLimited || f.count("AUTH") != 1 || time.Since(start) != 0 {
			t.Fatalf("token under 429: %v, %d calls, at %s", err, f.count("AUTH"), time.Since(start))
		}
		if msg := broker.UserMessage(err); strings.Contains(msg, "키") {
			t.Fatalf("a rate limit told the user to check the key: %q", msg)
		}
		/* a refused key would get the same failure back for 60 seconds without a call; after a
		   429 the next token waits for Retry-After and is issued */
		if _, err := c.Token(ctx, testAppKey, testAppSecret); err != nil || time.Since(start) != 2*time.Second || f.count("AUTH") != 2 {
			t.Fatalf("token after the rest: err %v at %s calls %d", err, time.Since(start), f.count("AUTH"))
		}
	})
}

func TestTossAccountListIsCachedPerKeyAndDropped(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		c := f.client()
		ctx := context.Background()
		round := func(secret string) {
			t.Helper()
			if _, err := c.FetchBalance(ctx, testAppKey, secret, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := c.FetchTransactions(ctx, testAppKey, secret, nil); err != nil {
				t.Fatal(err)
			}
		}
		for range 3 {
			round(testAppSecret)
		}
		if got := f.count("ACCOUNT"); got != 1 {
			t.Fatalf("three rounds read the account list %d times", got)
		}
		/* another secret is another key: it does not get the first one's accounts. (The fake
		   counts per group only, so the second key's calls come a little later.) */
		time.Sleep(2 * time.Second)
		round("other-secret")
		if got := f.count("ACCOUNT"); got != 2 {
			t.Fatalf("a second key: %d account calls", got)
		}
		/* a stored account value is looked up in the list too, never used as it is */
		time.Sleep(2 * time.Second)
		stored := "7"
		if _, err := c.FetchBalance(ctx, testAppKey, "third-secret", &stored); err != nil || f.count("ACCOUNT") != 3 {
			t.Fatalf("stored account: err %v, %d account calls", err, f.count("ACCOUNT"))
		}
		/* changing or deleting the key drops its list */
		time.Sleep(2 * time.Second)
		c.Forget(testAppKey, testAppSecret)
		round(testAppSecret)
		if got := f.count("ACCOUNT"); got != 4 {
			t.Fatalf("after Forget: %d account calls", got)
		}
		/* and it is read again after ten minutes */
		time.Sleep(9 * time.Minute)
		round(testAppSecret)
		if got := f.count("ACCOUNT"); got != 4 {
			t.Fatalf("within ten minutes: %d account calls", got)
		}
		time.Sleep(2 * time.Minute)
		round(testAppSecret)
		if got := f.count("ACCOUNT"); got != 5 {
			t.Fatalf("after ten minutes: %d account calls", got)
		}
		if f.refused != 0 {
			t.Fatalf("Toss answered 429 %d times", f.refused)
		}
	})
}

/* requests that find no list at the same moment share one read */
func TestTossAccountListIsReadOnceForRequestsAtOnce(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		c := f.client()
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				if _, err := c.FetchBalance(context.Background(), testAppKey, testAppSecret, nil); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if f.count("ACCOUNT") != 1 || f.refused != 0 {
			t.Fatalf("%d account calls, %d refused", f.count("ACCOUNT"), f.refused)
		}
	})
}

/* a call whose turn would come after the request's deadline fails without being sent */
func TestTossCallPastTheDeadlineIsNotSent(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFakeToss()
		c := f.client()
		if _, err := c.FetchBalance(context.Background(), testAppKey, testAppSecret, nil); err != nil {
			t.Fatal(err)
		}
		c.Forget(testAppKey, testAppSecret)
		/* the account list was just read, so its next turn is 1.25s away */
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		start := time.Now()
		_, err := c.FetchBalance(ctx, testAppKey, testAppSecret, nil)
		var api *broker.APIError
		if !errors.As(err, &api) || api.Kind != broker.FailLimited || f.count("ACCOUNT") != 1 || time.Since(start) >= time.Second {
			t.Fatalf("err %v, %d account calls, after %s", err, f.count("ACCOUNT"), time.Since(start))
		}
	})
}
