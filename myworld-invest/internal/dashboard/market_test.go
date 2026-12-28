package dashboard

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
)

/* fakeCalendar is a calendar the test opens and closes. */
type fakeCalendar struct {
	mu     sync.Mutex
	states market.States
	asked  []string
}

func (c *fakeCalendar) Refresh(_ context.Context, key broker.Key) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = append(c.asked, key.ID)
}

func (c *fakeCalendar) States() market.States {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.states
}

func (c *fakeCalendar) set(kr, us string, opens *time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.states = market.States{KR: market.State{State: kr, NextOpen: opens}, US: market.State{State: us}}
}

/* fakeRate is a keyless exchange rate; an empty one gives none. */
type fakeRate struct {
	rate    string
	staleAt time.Time
	asked   int
}

func (r *fakeRate) UsdKrw(context.Context) (jv.Decimal, time.Time, bool) {
	r.asked++
	if r.rate == "" {
		return jv.Zero(), time.Time{}, false
	}
	return *n(r.rate), r.staleAt, true
}

/* fakeNotes keeps what the dashboard hands on. */
type fakeNotes map[string]map[string]broker.MarketPrice

func (f fakeNotes) Note(userID string, _ time.Time, prices map[string]broker.MarketPrice) {
	f[userID] = prices
}

func foreignOf(t *testing.T, res Response, usd, krw, purchase, profit, rate, usdKrw string) {
	t.Helper()
	known(t, "foreignEvaluationUsd", usd, res.ForeignEvaluationUsd)
	known(t, "foreignEvaluationKrw", krw, res.ForeignEvaluationKrw)
	known(t, "foreignPurchaseKrw", purchase, res.ForeignPurchaseKrw)
	known(t, "foreignProfitKrw", profit, res.ForeignProfitKrw)
	known(t, "foreignProfitRate", rate, res.ForeignProfitRate)
	known(t, "usdKrwRate", usdKrw, res.UsdKrwRate)
}

func TestForeignAmountsAreNullNotZeroWithoutARate(t *testing.T) {
	/* no foreign stock: they are zero, with keys and without */
	domestic := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000"), DomesticEvaluationKrw: n("1000")}}
	foreignOf(t, build(t, fakeKeys{key("k1", "TOSS", "", false)}, broker.NewClients(domestic)), "0", "0", "0", "0", "0", "0")
	foreignOf(t, build(t, fakeKeys{}, broker.NewClients()), "0", "0", "0", "0", "0", "0")

	/* a foreign stock in an account without a rate: only its dollars are known */
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("3000"), TotalPurchaseAmount: n("2000"),
		TotalProfitAmount: n("1000"), DomesticEvaluationKrw: n("3000"), DomesticPurchaseKrw: n("2000"), ForeignEvaluationUsd: n("50"),
		ForeignEvaluationKrw: n("0"), ForeignPurchaseKrw: n("0"), UsdKrwRate: n("0"), FxMissing: true,
		Positions: []broker.Position{
			{StockCode: "TESTB", Currency: s("USD"), Quantity: jv.FromInt(1), EvaluationAmount: n("50"), ProfitAmount: n("5"), ProfitRate: n("11.1")},
			{StockCode: "000001", Currency: s("KRW"), Quantity: jv.FromInt(1), EvaluationAmount: n("1000"), EvaluationAmountKrw: n("1000")},
			{StockCode: "000002", Currency: s("KRW"), Quantity: jv.FromInt(1), EvaluationAmount: n("2000"), EvaluationAmountKrw: n("2000")},
		}}}
	res := build(t, fakeKeys{key("k1", "TOSS", "", false)}, broker.NewClients(toss))
	foreignOf(t, res, "50", "null", "null", "null", "null", "null")
	amount(t, "totalEvaluation", "3000", res.TotalEvaluation)
	amount(t, "totalPurchase", "2000", res.TotalPurchase)
	amount(t, "totalProfit", "1000", res.TotalProfit)
	amount(t, "totalProfitRate", "50", res.TotalProfitRate)
	if !res.ManualFxMissing {
		t.Fatal("not flagged")
	}
	/* the row without a won amount has no weight and comes last, and does not disturb the others */
	var order []string
	for _, p := range res.Positions {
		order = append(order, p.StockCode)
	}
	if strings.Join(order, " ") != "000002 000001 TESTB" {
		t.Fatalf("order = %v", order)
	}
	amount(t, "weight 000002", "66.67", res.Positions[0].Weight)
	amount(t, "weight 000001", "33.33", res.Positions[1].Weight)
	row := res.Positions[2]
	amount(t, "weight TESTB", "0", row.Weight)
	known(t, "evaluationAmountKrw", "null", row.EvaluationAmountKrw)
	known(t, "evaluationAmount", "50", row.EvaluationAmount)
	known(t, "profitAmount", "5", row.ProfitAmount)
	raw, _ := json.Marshal(res)
	for _, want := range []string{`"foreignEvaluationUsd":50`, `"foreignEvaluationKrw":null`, `"foreignPurchaseKrw":null`,
		`"foreignProfitKrw":null`, `"foreignProfitRate":null`, `"usdKrwRate":null`, `"evaluationAmountKrw":null`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s is not in %s", want, raw)
		}
	}

	/* not even the dollars are known: no quote came for the only foreign holding */
	res = build(t, fakeKeys{}, broker.NewClients(), hand("해외", "TESTB", "USD", 3, "100", nil))
	foreignOf(t, res, "null", "null", "null", "null", "null", "null")
}

func TestHandWrittenDollarsUseTheKeylessRateWhenNoAccountGaveOne(t *testing.T) {
	usd := hand("해외", "TESTB", "USD", 2, "100", n("120"))
	run := func(keys fakeKeys, clients *broker.Clients, rate *fakeRate, list ...ManualPosition) Response {
		t.Helper()
		svc := NewService(keys, clients).WithManual(fakeManual{list: list}).WithMarket(nil, nil, rate)
		res, err := svc.Build(context.Background(), "u1")
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	got := run(fakeKeys{}, broker.NewClients(), &fakeRate{rate: "1400"}, usd)
	if got.ManualFxMissing || got.Stale {
		t.Fatalf("fxMissing=%v stale=%v", got.ManualFxMissing, got.Stale)
	}
	foreignOf(t, got, "240", "336000", "280000", "56000", "20", "1400")
	amount(t, "totalEvaluation", "336000", got.TotalEvaluation)

	at := time.Date(2026, 12, 25, 1, 2, 3, 0, time.UTC)
	if got = run(fakeKeys{}, broker.NewClients(), &fakeRate{rate: "1400", staleAt: at}, usd); !got.Stale || got.StaleAt == nil || !got.StaleAt.Equal(at) {
		t.Fatalf("an older rate: stale=%v at %v", got.Stale, got.StaleAt)
	}
	if got = run(fakeKeys{}, broker.NewClients(), &fakeRate{}, usd); !got.ManualFxMissing || got.UsdKrwRate != nil {
		t.Fatalf("no rate: fxMissing=%v rate=%v", got.ManualFxMissing, got.UsdKrwRate)
	}

	/* nobody needs it, or the account gave one: it is not asked */
	idle := &fakeRate{rate: "1400"}
	/* foreign stocks of an account are out of the sums: the hand-written ones stay out with them */
	short := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("0"), ForeignEvaluationUsd: n("50"), UsdKrwRate: n("0"),
		FxMissing: true, Positions: []broker.Position{{StockCode: "TESTA", Currency: s("USD"), Quantity: jv.FromInt(1), EvaluationAmount: n("50")}}}}
	got = run(fakeKeys{key("k1", "TOSS", "", false)}, broker.NewClients(short), idle, usd)
	if !got.ManualFxMissing {
		t.Fatal("part of the foreign stocks was converted and the sum was not flagged")
	}
	foreignOf(t, got, "290", "null", "null", "null", "null", "null")
	amount(t, "totalEvaluation", "0", got.TotalEvaluation)
	run(fakeKeys{}, broker.NewClients(), idle, hand("국내", "000001", "KRW", 1, "100", n("120")))
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("0"), UsdKrwRate: n("1300")}}
	got = run(fakeKeys{key("k1", "TOSS", "", false)}, broker.NewClients(toss), idle, usd)
	known(t, "usdKrwRate", "1300", got.UsdKrwRate)
	if idle.asked != 0 {
		t.Fatalf("the keyless rate was asked %d times", idle.asked)
	}
}

func TestDashboardRefreshesTheCalendarAndHandsOnTossPrices(t *testing.T) {
	cal, notes := &fakeCalendar{}, fakeNotes{}
	opens := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	cal.set(market.Closed, market.Open, &opens)
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("100"), Positions: []broker.Position{
		{StockCode: "000001", Currency: s("KRW"), Quantity: jv.FromInt(1), CurrentPrice: n("100"), EvaluationAmount: n("100")}}}}
	kis := &fakeClient{code: "KIS", bal: broker.Balance{TotalEvaluationAmount: n("100"), Positions: []broker.Position{
		{StockCode: "000002", Currency: s("KRW"), Quantity: jv.FromInt(1), CurrentPrice: n("100"), EvaluationAmount: n("100")}}}}
	svc := NewService(fakeKeys{key("k1", "KIS", "", false), key("k2", "TOSS", "", false)}, broker.NewClients(toss, kis)).
		WithMarket(cal, notes, &fakeRate{})
	res, err := svc.Screen(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(res)
	want := `"marketState":{"KR":{"state":"CLOSED","nextOpen":"2026-12-28T00:00:00Z"},"US":{"state":"OPEN","nextOpen":null}}`
	if !strings.Contains(string(raw), want) {
		t.Errorf("%s is not in %s", want, raw)
	}
	if len(cal.asked) != 1 || cal.asked[0] != "k2" {
		t.Errorf("the calendar was asked with %v, want the Toss key once", cal.asked)
	}
	if got := notes["u1"]; len(got) != 1 || got["000001"].Price.String() != "100" || got["000001"].Currency != "KRW" {
		t.Errorf("handed on %+v, want the stock of the Toss account only", got)
	}
	/* the last values of an account that does not answer are not new prices */
	delete(notes, "u1")
	toss.bal.Stale = true
	if _, err := svc.Screen(context.Background(), "u1"); err != nil || len(notes) != 0 {
		t.Errorf("stale values were handed on: %v %v", notes, err)
	}
}

/* streamInto runs one stream of u1 into w until the returned stop is called. */
func streamInto(h *Handler, w http.ResponseWriter, interval string) (stop func()) {
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	h.Routes(r)
	ctx, cancel := context.WithCancel(context.Background())
	req := streamRequest(ctx, "")
	req.URL.RawQuery = "interval=" + interval
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.ServeHTTP(w, req)
	}()
	return func() {
		cancel()
		<-done
	}
}

func roundTimes(w *written) []time.Duration {
	at, events := w.all()
	var out []time.Duration
	for i, e := range events {
		if strings.HasPrefix(e, "event:dashboard\n") || strings.HasPrefix(e, "event:error\n") {
			out = append(out, at[i])
		}
	}
	return out
}

func TestStreamSlowsDownWhileBothMarketsAreClosed(t *testing.T) {
	captureLog(t)
	seconds := func(list ...int) []time.Duration {
		var out []time.Duration
		for _, n := range list {
			out = append(out, time.Duration(n)*time.Second)
		}
		return out
	}
	const far = 10 * time.Hour
	for name, c := range map[string]struct {
		kr, us, interval string
		/* opensIn is when KR opens and usIn when US does; zero is not known */
		opensIn, usIn time.Duration
		brokerDown    bool
		want          []time.Duration
	}{
		"both closed":             {kr: market.Closed, us: market.Closed, interval: "5", opensIn: far, usIn: far, want: seconds(0, 60, 120)},
		"a longer interval stays": {kr: market.Closed, us: market.Closed, interval: "100", opensIn: far, usIn: far, want: seconds(0, 100)},
		"one opens soon":          {kr: market.Closed, us: market.Closed, interval: "50", opensIn: 55 * time.Second, usIn: far, want: seconds(0, 55, 105)},
		"US opens soon":           {kr: market.Closed, us: market.Closed, interval: "50", opensIn: far, usIn: 55 * time.Second, want: seconds(0, 55, 105)},
		"no hours yet":            {kr: market.Closed, us: market.Closed, interval: "50", want: seconds(0, 50, 100)},
		"no hours of US yet":      {kr: market.Closed, us: market.Closed, interval: "50", opensIn: far, want: seconds(0, 50, 100)},
		"KR open":                 {kr: market.Open, us: market.Closed, interval: "50", want: seconds(0, 50, 100)},
		"US open":                 {kr: market.Closed, us: market.Open, interval: "50", want: seconds(0, 50, 100)},
		"an error is retried":     {kr: market.Closed, us: market.Closed, interval: "50", opensIn: far, usIn: far, brokerDown: true, want: seconds(0, 50, 100)},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cal := &fakeCalendar{}
				cal.set(c.kr, c.us, after(c.opensIn))
				cal.states.US.NextOpen = after(c.usIn)
				toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}
				if c.brokerDown {
					toss.err = io.ErrUnexpectedEOF
				}
				svc := NewService(fakeKeys{key("k1", "TOSS", "", false)}, broker.NewClients(toss)).WithMarket(cal, nil, nil)
				w := &written{client: client{header: http.Header{}}, start: time.Now()}
				stop := streamInto(NewHandler(svc, nil, nil), w, c.interval)
				if c.opensIn > 0 && c.opensIn < far {
					time.Sleep(c.opensIn)
					cal.set(market.Open, c.us, nil)
					time.Sleep(121*time.Second - c.opensIn)
				} else if c.usIn > 0 && c.usIn < far {
					time.Sleep(c.usIn)
					cal.set(c.kr, market.Open, after(c.opensIn-c.usIn))
					time.Sleep(121*time.Second - c.usIn)
				} else {
					time.Sleep(121 * time.Second)
				}
				synctest.Wait()
				got := roundTimes(w)
				stop()
				if len(got) != len(c.want) {
					t.Fatalf("rounds at %v, want %v", got, c.want)
				}
				for i := range got {
					if got[i] != c.want[i] {
						t.Fatalf("rounds at %v, want %v", got, c.want)
					}
				}
			})
		})
	}
}

/* after is the time d from now, nil for none. */
func after(d time.Duration) *time.Time {
	if d == 0 {
		return nil
	}
	at := time.Now().Add(d)
	return &at
}

/* A stream that opened before the trading hours came slows down once they are here. */
func TestStreamSlowsDownWhenTheTradingHoursCome(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		cal := &fakeCalendar{}
		cal.set(market.Closed, market.Closed, nil)
		toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}
		svc := NewService(fakeKeys{key("k1", "TOSS", "", false)}, broker.NewClients(toss)).WithMarket(cal, nil, nil)
		w := &written{client: client{header: http.Header{}}, start: time.Now()}
		stop := streamInto(NewHandler(svc, nil, nil), w, "10")
		time.Sleep(15 * time.Second)
		cal.mu.Lock()
		cal.states.KR.NextOpen, cal.states.US.NextOpen = after(10*time.Hour), after(10*time.Hour)
		cal.mu.Unlock()
		time.Sleep(70 * time.Second)
		synctest.Wait()
		got := roundTimes(w)
		stop()
		want := []time.Duration{0, 10 * time.Second, 20 * time.Second, 80 * time.Second}
		if !slices.Equal(got, want) {
			t.Fatalf("rounds at %v, want %v", got, want)
		}
	})
}

/* Trading hours that never come do not make a stream ask the broker more than an open market does. */
func TestStreamWithoutTradingHoursAsksNoMoreThanWhileOpen(t *testing.T) {
	captureLog(t)
	calls := func(state string) (balances int32, calendar int) {
		synctest.Test(t, func(t *testing.T) {
			cal := &fakeCalendar{}
			cal.set(state, state, nil)
			toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}
			svc := NewService(fakeKeys{key("k1", "TOSS", "", false)}, broker.NewClients(toss)).WithMarket(cal, nil, nil)
			stop := streamInto(NewHandler(svc, nil, nil), &written{client: client{header: http.Header{}}, start: time.Now()}, "5")
			time.Sleep(10*time.Minute + time.Second)
			synctest.Wait()
			stop()
			balances, calendar = toss.balanceCalls, len(cal.asked)
		})
		return balances, calendar
	}
	unknown, unknownAsked := calls(market.Closed)
	open, openAsked := calls(market.Open)
	if unknown != open || unknownAsked != openAsked || unknown > int32(10*time.Minute/CollectEvery)+1 {
		t.Fatalf("without hours %d balances and %d calendar asks, while open %d and %d", unknown, unknownAsked, open, openAsked)
	}
}

/* The headers and the first comment line are on their way before anything was collected. */
func TestStreamAnswersBeforeTheFirstCollection(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := &fakeClient{code: "TOSS", bal: broker.Balance{TotalEvaluationAmount: n("1000")}}
		keys := &slowKeys{fakeKeys: fakeKeys{key("k1", "TOSS", "", false)}, takes: 8 * time.Second}
		w := &written{client: client{header: http.Header{}}, start: time.Now()}
		stop := streamInto(NewHandler(NewService(keys, broker.NewClients(toss)), nil, nil), w, "5")
		synctest.Wait()
		at, events := w.all()
		if len(events) != 1 || events[0] != string(heartbeat) || at[0] != 0 || w.Header().Get("Content-Type") != "text/event-stream" {
			t.Fatalf("before the collection: %q at %v, headers %v", events, at, w.Header())
		}
		time.Sleep(8 * time.Second)
		synctest.Wait()
		if got := roundTimes(w); len(got) != 1 || got[0] != 8*time.Second {
			t.Fatalf("rounds at %v", got)
		}
		stop()
	})
}
