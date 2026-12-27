package market

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

/* hours answers MarketSessions with sessions counted from the time it is asked. */
type hours struct {
	mu    sync.Mutex
	list  map[string][]broker.MarketSession
	err   error
	calls []string
}

func (h *hours) MarketSessions(_ context.Context, appKey, _, country string) ([]broker.MarketSession, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls = append(h.calls, appKey+" "+country)
	return h.list[country], h.err
}

func (h *hours) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.calls)
}

func states(t *testing.T, c *Calendar, want string) {
	t.Helper()
	raw, _ := json.Marshal(c.States())
	if string(raw) != want {
		t.Fatalf("at %s: %s, want %s", time.Now().UTC().Format(time.RFC3339), raw, want)
	}
}

func TestCalendarTellsOpenClosedAndTheNextOpening(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		/* the test clock starts on Saturday 2000-01-01T00:00Z; these are made-up hours after it */
		start := time.Now()
		at := func(h int) time.Time { return start.Add(time.Duration(h) * time.Hour) }
		h := &hours{list: map[string][]broker.MarketSession{
			KR: {{Name: broker.SessionPost, Start: at(-10), End: at(-6)}, {Name: broker.SessionPre, Start: at(2), End: at(3)},
				{Name: broker.SessionRegular, Start: at(4), End: at(6)}},
			US: {{Name: broker.SessionRegular, Start: at(-1), End: at(1)}, {Name: broker.SessionPost, Start: at(1), End: at(5)}},
		}}
		c, ctx := NewCalendar(h), context.Background()
		states(t, c, `{"KR":{"state":"CLOSED","nextOpen":null},"US":{"state":"CLOSED","nextOpen":null}}`)
		if _, known := c.Session(KR); known {
			t.Fatal("a session without trading hours")
		}
		c.Refresh(ctx, tossKey("k1"))
		c.Refresh(ctx, tossKey("k1"))
		synctest.Wait()
		states(t, c, `{"KR":{"state":"CLOSED","nextOpen":"2000-01-01T02:00:00Z"},"US":{"state":"OPEN","nextOpen":null}}`)
		if s, known := c.Session(KR); !known || s != Closed {
			t.Fatalf("KR session = %s %v", s, known)
		}
		if s, known := c.Session(US); !known || s != broker.SessionRegular {
			t.Fatalf("US session = %s %v", s, known)
		}
		if h.count() != 2 {
			t.Fatalf("calls = %v, want one a country", h.calls)
		}

		/* used for an hour, then asked again with whichever key comes by */
		time.Sleep(calendarFor - time.Second)
		c.Refresh(ctx, tossKey("k2"))
		synctest.Wait()
		if h.count() != 2 {
			t.Fatalf("asked again within the hour: %v", h.calls)
		}
		time.Sleep(time.Hour + 2*time.Second)
		states(t, c, `{"KR":{"state":"OPEN","nextOpen":null},"US":{"state":"OPEN","nextOpen":null}}`)
		h.mu.Lock()
		h.err = errors.New("down")
		h.mu.Unlock()
		for range 3 {
			c.Refresh(ctx, tossKey("k2"))
			synctest.Wait()
			time.Sleep(calendarGap / 3)
		}
		if h.count() != 4 || !strings.HasPrefix(h.calls[3], "test-app-k2 ") {
			t.Fatalf("calls = %v, want one more a country in that minute", h.calls)
		}
		/* the old hours still tell, until the last of them is over */
		time.Sleep(time.Hour)
		states(t, c, `{"KR":{"state":"CLOSED","nextOpen":"2000-01-01T04:00:00Z"},"US":{"state":"OPEN","nextOpen":null}}`)
		time.Sleep(4 * time.Hour)
		states(t, c, `{"KR":{"state":"CLOSED","nextOpen":null},"US":{"state":"CLOSED","nextOpen":null}}`)
	})
}

func TestUsMarketGuess(t *testing.T) {
	for at, want := range map[string]bool{
		"2026-12-11T09:29:59-05:00": false, "2026-12-11T09:30:00-05:00": true, "2026-12-11T15:59:59-05:00": true,
		"2026-12-11T16:00:00-05:00": false, "2026-12-12T12:00:00-05:00": false, "2026-07-10T13:30:00Z": true,
	} {
		when, _ := time.Parse(time.RFC3339, at)
		if got := usRegular(when); got != want {
			t.Errorf("%s = %v", at, got)
		}
	}
}

/* line answers the calls behind the indicator list. */
type line struct {
	mu     sync.Mutex
	kospi  string
	rate   string
	calls  int
	priced time.Time
}

func (l *line) IndicatorPrices(_ context.Context, _, _ string, symbols []string) (map[string]broker.MarketPrice, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if !slices.Equal(symbols, []string{"KOSPI", "KOSDAQ"}) {
		return nil, errors.New("symbols")
	}
	if l.kospi == "" {
		return nil, errors.New("down")
	}
	return map[string]broker.MarketPrice{"KOSPI": {Price: dec(l.kospi), At: l.priced}, "KOSDAQ": {Price: dec("800")}}, nil
}

func dec(s string) jv.Decimal {
	v, err := jv.Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

/* Friday and the Thursday before it, on the test clock (it starts on Saturday 2000-01-01) */
func (l *line) IndicatorDays(_ context.Context, _, _, symbol string) ([]broker.DayClose, error) {
	if symbol == "KOSDAQ" {
		return []broker.DayClose{{Day: "1999-12-31", Close: dec("800")}, {Day: "1999-12-30", Close: dec("1000")}}, nil
	}
	return []broker.DayClose{{Day: "1999-12-31", Close: dec("2500")}, {Day: "1999-12-30", Close: dec("2400")}}, nil
}

func (l *line) UsdKrw(context.Context, string, string) (jv.Decimal, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rate == "" {
		return jv.Zero(), false
	}
	return dec(l.rate), true
}

func (l *line) UsdKrwAt(_ context.Context, _, _ string, at time.Time) (jv.Decimal, error) {
	if at.In(seoul).Hour() != 0 {
		return jv.Zero(), errors.New("not midnight")
	}
	return dec("1400"), nil
}

func (l *line) set(do func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	do()
}

func TestIndicatorsAreKeptHalfAMinuteAndOnlyForUsersWithAKey(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys := &userKeys{}
		keys.set("alice", tossKey("k1"))
		keys.set("bob", tossKey("k2"))
		friday := time.Date(1999, 12, 31, 15, 30, 0, 0, seoul)
		l := &line{kospi: "2520", rate: "1386", priced: friday}
		i, ctx := NewIndicators(keys, l), context.Background()
		list := func(user string) string {
			raw, _ := json.Marshal(i.Get(ctx, user))
			return string(raw)
		}
		if got := list("carol"); got != "[]" || l.calls != 0 {
			t.Fatalf("without a key: %s after %d calls", got, l.calls)
		}
		first := `[{"code":"KOSPI","name":"코스피","value":2520,"change":120,"changeRate":5.00,"asOf":"1999-12-31T06:30:00Z"},` +
			`{"code":"KOSDAQ","name":"코스닥","value":800,"change":-200,"changeRate":-20.00,"asOf":"2000-01-01T00:00:00Z"},` +
			`{"code":"USD_KRW","name":"달러 환율","value":1386,"change":-14,"changeRate":-1.00,"asOf":"2000-01-01T00:00:00Z"}]`
		if got := list("alice"); got != first {
			t.Fatalf("list =\n%s\nwant\n%s", got, first)
		}
		l.set(func() { l.kospi = "2600" })
		time.Sleep(indicatorsFor - time.Second)
		if got := list("bob"); got != first || l.calls != 1 {
			t.Fatalf("within half a minute: %s after %d calls", got, l.calls)
		}
		if got := list("carol"); got != "[]" {
			t.Fatalf("without a key once others filled it: %s", got)
		}
		time.Sleep(time.Second)
		if got := i.Get(ctx, "bob"); l.calls != 2 || got[0].Value.String() != "2600" {
			t.Fatalf("after half a minute: %+v after %d calls", got, l.calls)
		}

		/* what does not come keeps its last value for a while, then it is left out */
		l.set(func() { l.kospi = "" })
		time.Sleep(indicatorsFor)
		if got := i.Get(ctx, "alice"); len(got) != 3 || got[0].Value.String() != "2600" {
			t.Fatalf("with the indexes down: %+v", got)
		}
		time.Sleep(indicatorsLast)
		if got := i.Get(ctx, "alice"); len(got) != 1 || got[0].Code != usdKrw {
			t.Fatalf("with the indexes down for long: %+v", got)
		}
	})
}
