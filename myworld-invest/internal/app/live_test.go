package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dashboard"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/holding"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/quote"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
)

/* Every key, code, price and rate here is made up, and only the local fakes are called. */

type keysOf struct {
	mu   sync.Mutex
	keys map[string][]broker.Key
}

func (k *keysOf) Decrypted(_ context.Context, userID string) ([]broker.Key, []broker.Key, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.keys[userID], nil, nil
}

type listed map[string]stock.Master

func (l listed) Find(_ context.Context, code string) (*stock.Master, error) {
	if m, ok := l[code]; ok {
		return &m, nil
	}
	return nil, nil
}
func (listed) SetStockType(context.Context, string, string) error { return nil }

/* written is the hand-written holdings: every user has the same three. */
type written struct {
	holding.Store
	rows []holding.Row
}

func (w written) Active(context.Context, string) ([]holding.Row, error) { return w.rows, nil }

/* outside is Toss, Naver and Yahoo in one server. */
type outside struct {
	mu        sync.Mutex
	toss, old map[string]string
	/* down is the status the Toss prices answer with */
	down  int
	asked []string
}

func (o *outside) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if r.URL.Path != "/oauth2/token" {
		o.asked = append(o.asked, r.URL.RequestURI())
	}
	switch path := r.URL.Path; {
	case path == "/oauth2/token":
		_, _ = io.WriteString(w, `{"access_token":"T1","expires_in":3600}`)
	case path == "/api/v1/prices":
		if o.down != 0 {
			w.WriteHeader(o.down)
			return
		}
		var rows []string
		for _, code := range strings.Split(r.URL.Query().Get("symbols"), ",") {
			if p := strings.Fields(o.toss[code]); len(p) == 2 {
				rows = append(rows, `{"symbol":"`+code+`","timestamp":null,"lastPrice":"`+p[0]+`","currency":"`+p[1]+`"}`)
			}
		}
		_, _ = io.WriteString(w, `{"result":[`+strings.Join(rows, ",")+`]}`)
	case path == "/api/realtime":
		code := strings.TrimPrefix(r.URL.Query().Get("query"), "SERVICE_ITEM:")
		_, _ = io.WriteString(w, `{"result":{"areas":[{"datas":[{"nv":`+o.old[code]+`,"sv":1000}]}]}}`)
	case path == "/v8/finance/chart/KRW=X":
		_, _ = io.WriteString(w, `{"chart":{"result":[{"meta":{"regularMarketPrice":1400}}]}}`)
	case strings.HasPrefix(path, "/v8/finance/chart/") && o.old[path[len("/v8/finance/chart/"):]] != "":
		_, _ = io.WriteString(w, `{"chart":{"result":[{"meta":{"currency":"USD","regularMarketPrice":`+o.old[path[len("/v8/finance/chart/"):]]+`}}]}}`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

/* calls is the paths with that prefix asked since the last time, and forgets them all. */
func (o *outside) calls(prefix string) []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []string
	for _, a := range o.asked {
		if strings.HasPrefix(a, prefix) {
			out = append(out, a)
		}
	}
	o.asked = nil
	return out
}

func number(s string) jv.Decimal {
	v, err := jv.Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

func TestDashboardAndStockPagesShowTheSameTossPrice(t *testing.T) {
	kr, us := "KR", "US"
	o := &outside{toss: map[string]string{"000001": "1111 KRW", "000002": "2222 KRW", "TESTB": "10.5 USD"},
		old: map[string]string{"000001": "1001", "000002": "2002", "TESTB": "9.5"}}
	srv := httptest.NewServer(o)
	defer srv.Close()
	keys := &keysOf{keys: map[string][]broker.Key{}}
	masters := listed{"000001": {StockCode: "000001", Country: &kr}, "000002": {StockCode: "000002", Country: &kr}, "TESTB": {StockCode: "TESTB", Country: &us}}
	paths := &broker.Paths{}
	paths.Load(broker.DefaultConfigs)
	toss := broker.NewTossClient(srv.URL, paths)
	prices := market.NewPrices(keys, toss)
	/* the shared quotes and the stock pages go through the same service, as in Build */
	detail := stock.NewDetailService(masters, srv.URL, srv.URL).WithLive(stock.Live{Keys: keys, Prices: prices})
	var rows []holding.Row
	for code, m := range masters {
		rows = append(rows, holding.Row{ID: code, AccountLabel: "직접", StockCode: code, Country: m.Country, Quantity: number("2"), AvgPrice: number("5")})
	}
	/* the key stays out of the dashboard's own accounts here, so that only the prices come from Toss */
	dash := dashboard.NewService(&keysOf{}, broker.NewClients()).
		WithManual(holding.NewService(written{rows: rows}, masters, detail).WithLive(prices)).
		WithMarket(market.NewCalendar(toss), prices, stock.NewKeylessRate(srv.URL))
	s := &Services{Prices: prices, Dashboard: dash}
	ctx := context.Background()

	/* same checks the dashboard, the stock detail and the live price of a user against want */
	same := func(when, user string, want map[string]string) {
		t.Helper()
		res, err := dash.Screen(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, p := range res.Positions {
			got[p.StockCode] = jv.OrZero(p.CurrentPrice).String()
		}
		for code, price := range want {
			d, errD := detail.DetailOf(ctx, user, code)
			q, errQ := detail.QuoteOf(ctx, user, code)
			if errD != nil || errQ != nil {
				t.Fatal(errD, errQ)
			}
			if d, q := jv.OrZero(d.CurrentPrice).String(), jv.OrZero(q.CurrentPrice).String(); got[code] != price || d != price || q != price {
				t.Errorf("%s: %s of %s: dashboard %s, detail %s, price %s, want %s", when, code, user, got[code], d, q, price)
			}
		}
	}
	fromToss := map[string]string{"000001": "1111", "000002": "2222", "TESTB": "10.5"}
	fromOld := map[string]string{"000001": "1001", "000002": "2002", "TESTB": "9.5"}

	keys.mu.Lock()
	keys.keys["alice"] = []broker.Key{{ID: "k1", BrokerCode: broker.Toss, AppKey: "test-app-key", AppSecret: "test-app-secret"}}
	keys.mu.Unlock()
	same("with a key", "alice", fromToss)
	if got := o.calls("/api/v1/prices"); !slices.Equal(got, []string{"/api/v1/prices?symbols=000001,000002,TESTB"}) {
		t.Errorf("Toss prices were asked %v, want one call for the dashboard and every page after it", got)
	}
	same("the same stocks without a key", "bob", fromOld)
	if got := o.calls("/api/v1/"); len(got) != 0 {
		t.Errorf("Toss was asked %v for a user without a key", got)
	}
	same("with a key again", "alice", fromToss)

	/* a trade on the realtime connection is newer than what was asked */
	received := time.Now().Add(time.Millisecond).UnixMilli()
	noteQuote(prices)("alice", quote.Quote{StockCode: "000001", CurrentPrice: number("1234"), Currency: "KRW", ReceivedAt: received})
	noteQuote(prices)("bob", quote.Quote{StockCode: "000001", CurrentPrice: number("1234"), Currency: "KRW", ReceivedAt: received})
	same("after a trade", "alice", map[string]string{"000001": "1234", "000002": "2222", "TESTB": "10.5"})
	same("after a trade", "bob", fromOld)

	/* the key is deleted: nothing of it is left */
	keys.mu.Lock()
	delete(keys.keys, "alice")
	keys.mu.Unlock()
	s.KeysChanged("alice")
	same("key deleted", "alice", fromOld)

	/* Toss gives one stock, another in a currency that is not the stock's, and one not at all */
	keys.mu.Lock()
	keys.keys["carol"] = []broker.Key{{ID: "k2", BrokerCode: broker.Toss, AppKey: "test-app-key-2", AppSecret: "test-app-secret-2"}}
	keys.keys["dave"] = []broker.Key{{ID: "k3", BrokerCode: broker.Toss, AppKey: "test-app-key-3", AppSecret: "test-app-secret-3"}}
	keys.mu.Unlock()
	o.mu.Lock()
	o.toss = map[string]string{"000001": "1111 KRW", "TESTB": "10.5 KRW"}
	o.mu.Unlock()
	same("part from Toss", "carol", map[string]string{"000001": "1111", "000002": "2002", "TESTB": "9.5"})

	/* over the limit: the old source, and Toss is left alone meanwhile */
	o.mu.Lock()
	o.down = http.StatusTooManyRequests
	o.mu.Unlock()
	o.calls("")
	same("limited", "dave", fromOld)
	if got := o.calls("/api/v1/prices"); len(got) > 2 {
		t.Errorf("Toss was asked %d times while limited", len(got))
	}
}

type onePrice struct{}

func (onePrice) Prices(context.Context, string, string, []string) (map[string]broker.MarketPrice, []string, error) {
	return map[string]broker.MarketPrice{"000001": {Price: number("1000"), Currency: "KRW"}}, nil, nil
}

/*
Two trades come 100 ms apart and the first is handled late: its price must not look newer than the

	second, or the screen would drop the second as old.
*/
func TestTradeHandledLateKeepsTheTimeItWasReceived(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys := &keysOf{keys: map[string][]broker.Key{"alice": {{ID: "k1", BrokerCode: broker.Toss, AppKey: "test-app-key", AppSecret: "test-app-secret"}}}}
		prices, ctx := market.NewPrices(keys, onePrice{}), context.Background()
		want := map[string]string{"000001": "KRW"}
		prices.Read(ctx, "alice", want)
		time.Sleep(time.Second)
		trade := func(price string, at int64) {
			noteQuote(prices)("alice", quote.Quote{StockCode: "000001", CurrentPrice: number(price), Currency: "KRW", ReceivedAt: at})
		}
		first := time.Now().UnixMilli()
		second := first + 100
		time.Sleep(2 * time.Second)

		trade("1001", first)
		if got := prices.Read(ctx, "alice", want)["000001"]; got.Price.String() != "1001" || got.At.UnixMilli() != first || got.At.UnixMilli() > second {
			t.Fatalf("after the first: %s at %d, received at %d and the next at %d", got.Price, got.At.UnixMilli(), first, second)
		}
		trade("1002", second)
		if got := prices.Read(ctx, "alice", want)["000001"]; got.Price.String() != "1002" || got.At.UnixMilli() != second {
			t.Fatalf("after the second: %s at %d, want %d", got.Price, got.At.UnixMilli(), second)
		}
	})
}

func TestServerKeepsStreamsButNotIdleConnections(t *testing.T) {
	srv := Server(":0", http.NotFoundHandler())
	if srv.IdleTimeout != 2*time.Minute || srv.ReadHeaderTimeout != 10*time.Second {
		t.Errorf("idle %s, headers %s", srv.IdleTimeout, srv.ReadHeaderTimeout)
	}
	if srv.WriteTimeout != 0 || srv.ReadTimeout != 0 {
		t.Errorf("write %s, read %s: either ends a dashboard stream", srv.WriteTimeout, srv.ReadTimeout)
	}
}

/* With a short idle limit a stream outlives it, and a connection waiting for a request does not. */
func TestIdleLimitEndsNoStream(t *testing.T) {
	const idle = 50 * time.Millisecond
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = Server("", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for range 4 {
			_, _ = io.WriteString(w, ":\n\n")
			_ = http.NewResponseController(w).Flush()
			time.Sleep(idle)
		}
	}))
	srv.Config.IdleTimeout = idle
	closed := make(chan struct{})
	var once sync.Once
	srv.Config.ConnState = func(_ net.Conn, st http.ConnState) {
		if st == http.StateClosed {
			once.Do(func() { close(closed) })
		}
	}
	srv.Start()
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || string(body) != strings.Repeat(":\n\n", 4) {
		t.Fatalf("stream = %q, %v", body, err)
	}
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("the idle connection was not closed")
	}
}
