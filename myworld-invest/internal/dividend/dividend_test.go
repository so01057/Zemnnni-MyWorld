package dividend

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

const alice, bob = "01TESTUSERALICE00000000000", "01TESTUSERBOB0000000000000"

func num(s string) *jv.Decimal {
	d, err := jv.Parse(s)
	if err != nil {
		panic(err)
	}
	return &d
}

func text(s string) *string { return &s }

/* paid is one made-up dividend line */
func paid(code, day, currency, gross, tax, net string) broker.Transaction {
	return broker.Transaction{Type: broker.TxDividend, Flow: broker.FlowIn, StockCode: code, SettlementDate: day,
		TransactionTime: day + "T09:00:00+09:00", Currency: &currency, Amount: num(gross), Tax: num(tax), Fee: num("0"), NetAmount: num(net)}
}

/*
memStore keeps what Repository would, with the same reconcile. The SQL itself (the columns, the
lock, the key that is gone) is tested against Postgres in internal/app.
*/
type memStore struct {
	mu    sync.Mutex
	keys  []broker.Key
	rows  []kept
	syncs map[string]time.Time
	/* wholes is when a key was last read from the very start */
	wholes map[string]time.Time
	saves  int
	now    func() time.Time
}

func (m *memStore) Due(_ context.Context, userID string, before time.Time) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for _, k := range m.keys {
		if at, ok := m.syncs[k.ID]; k.UserID == userID && (!ok || !at.After(before)) {
			out = append(out, k.ID)
		}
	}
	return out, nil
}

func (m *memStore) DueUsers(ctx context.Context, before time.Time) ([]string, error) {
	var out []string
	for _, u := range []string{alice, bob} {
		if due, _ := m.Due(ctx, u, before); len(due) > 0 {
			out = append(out, u)
		}
	}
	return out, nil
}

func (m *memStore) Since(_ context.Context, keyID, accountRef string, goneSince time.Time) (last, whole *time.Time, missing bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if at, ok := m.syncs[keyID]; ok {
		last = &at
		if w, ok := m.wholes[keyID]; ok {
			whole = &w
		}
	}
	for _, k := range m.keys {
		for _, r := range m.rows {
			if k.ID == keyID && r.UserID == k.UserID && r.AccountRef == accountRef && r.Missed != nil && (!r.Gone || !r.Missed.Before(goneSince)) {
				missing = true
			}
		}
	}
	return last, whole, missing, nil
}

func (m *memStore) Stored(_ context.Context, userID string, txKeys []string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, r := range m.rows {
		if r.UserID == userID && slices.Contains(txKeys, r.TxKey) {
			n++
		}
	}
	return n, nil
}

func (m *memStore) CollectedAt(_ context.Context, userID string) (*time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out *time.Time
	for _, k := range m.keys {
		if k.UserID != userID {
			continue
		}
		at, ok := m.syncs[k.ID]
		if !ok {
			return nil, nil
		}
		if out == nil || at.Before(*out) {
			out = &at
		}
	}
	return out, nil
}

func (m *memStore) Save(_ context.Context, b Batch) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saves++
	now := m.now().UTC()
	var stored []kept
	for _, r := range m.rows {
		if r.UserID == b.UserID && r.AccountRef == b.AccountRef {
			stored = append(stored, r)
		}
	}
	p := reconcile(b, stored, now)
	for i := range m.rows {
		r := &m.rows[i]
		if slices.Contains(p.seen, r.ID) {
			r.Seen = now
		}
		for _, k := range p.changed {
			if k.ID == r.ID {
				r.Cancelled, r.Gone, r.Missed = k.Cancelled, k.Gone, k.Missed
			}
		}
	}
	for _, r := range p.add {
		r.ID = "01TESTROW" + strconv.Itoa(10000000000000000+len(m.rows))
		m.rows = append(m.rows, kept{Receipt: r, Created: now, Seen: now})
	}
	if b.Complete {
		m.syncs[b.KeyID] = b.CollectedAt
		if b.From == "" {
			m.wholes[b.KeyID] = b.CollectedAt
		}
	}
	return len(p.add), nil
}

func (m *memStore) Sums(_ context.Context, userID string, year int) ([]Sum, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Sum
	for _, r := range m.rows {
		if r.UserID == userID && r.PayDate.Year() == year && !r.Cancelled && !r.Gone {
			out = append(out, Sum{Month: int(r.PayDate.Month()), StockCode: r.StockCode, Currency: r.Currency, Gross: *r.Gross, Tax: *r.Tax, Net: *r.Net, Count: 1})
		}
	}
	return out, nil
}

func (m *memStore) List(_ context.Context, userID, stockCode string, after *Spot, limit int) ([]Receipt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := slices.Clone(m.rows)
	slices.SortFunc(rows, func(a, b kept) int {
		if c := b.PayDate.Compare(a.PayDate); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
	var out []Receipt
	for _, r := range rows {
		past := after == nil || r.PayDate.Before(after.Day) || r.PayDate.Equal(after.Day) && r.ID < after.ID
		if r.UserID == userID && !r.Gone && (stockCode == "" || r.StockCode == stockCode) && past && len(out) < limit {
			out = append(out, r.Receipt)
		}
	}
	return out, nil
}

func (m *memStore) Decrypted(_ context.Context, userID string) (keys, skipped []broker.Key, err error) {
	for _, k := range m.keys {
		if k.UserID == userID {
			keys = append(keys, k)
		}
	}
	return keys, nil, nil
}

/*
fakeToss has the lines of accounts by app key, newest first, and pages them by position. shift
puts a line on top after the first page was read, which pushes the last one over the edge.
*/
type fakeToss struct {
	mu    sync.Mutex
	lines map[string][]broker.Transaction
	/* pageOf is the page size; loop gives the same second cursor for ever */
	pageOf int
	loop   bool
	shift  *broker.Transaction
	fail   error
	asked  []broker.TxQuery
	/* hold blocks a page until it closes */
	hold chan struct{}
	rate *jv.Decimal
}

func (f *fakeToss) AccountRef(_ context.Context, appKey, _ string, _ *string) (string, string, error) {
	return "7", "ref-" + appKey, nil
}

func (f *fakeToss) UsdKrw(context.Context, string, string) (jv.Decimal, bool) {
	if f.rate == nil {
		return jv.Decimal{}, false
	}
	return *f.rate, true
}

func (f *fakeToss) LastUsdKrw() (jv.Decimal, bool) { return jv.Decimal{}, false }

func (f *fakeToss) FetchTransactionPage(ctx context.Context, appKey, _ string, _ *string, q broker.TxQuery) (broker.TxPage, error) {
	if f.hold != nil {
		select {
		case <-f.hold:
		case <-ctx.Done():
			return broker.TxPage{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, q)
	if f.fail != nil {
		return broker.TxPage{}, f.fail
	}
	var all []broker.Transaction
	for _, t := range f.lines[appKey] {
		if (q.From == "" || t.SettlementDate >= q.From) && (q.To == "" || t.SettlementDate <= q.To) {
			all = append(all, t)
		}
	}
	at, _ := strconv.Atoi(q.Cursor)
	size := q.Limit
	if f.pageOf > 0 && q.From == "" {
		size = f.pageOf
	}
	end := min(at+size, len(all))
	page := broker.TxPage{Items: slices.Clone(all[min(at, end):end])}
	if end < len(all) {
		page.Next = strconv.Itoa(end)
	}
	if f.loop {
		page.Next = map[string]string{"": "1", "1": "2", "2": "1"}[q.Cursor]
	}
	if f.shift != nil && q.Cursor == "" {
		f.lines[appKey] = slices.Insert(f.lines[appKey], 0, *f.shift)
		f.shift = nil
	}
	return page, nil
}

func (f *fakeToss) queries() []broker.TxQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

func setup(lines ...broker.Transaction) (*Service, *memStore, *fakeToss) {
	store := &memStore{now: time.Now, syncs: map[string]time.Time{}, wholes: map[string]time.Time{}, keys: []broker.Key{
		{ID: "key-a", UserID: alice, BrokerCode: broker.Toss, AppKey: "a", AppSecret: "s"},
		{ID: "key-b", UserID: bob, BrokerCode: broker.Toss, AppKey: "b", AppSecret: "s"}}}
	toss := &fakeToss{lines: map[string][]broker.Transaction{"a": lines}, rate: num("1400")}
	return NewService(store, store, toss), store, toss
}

func TestCollectingAgainAddsNothingTwice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		buy := paid("000001", "1999-12-01", "KRW", "5", "0", "5")
		buy.Type = broker.TxBuy
		/* the clock of synctest starts in 2000 */
		svc, store, toss := setup(paid("000001", "1999-12-20", "KRW", "1000", "154", "846"), buy,
			paid("TESTA", "1999-03-15", "USD", "2.5", "0.37", "2.13"), paid("000001", "1998-04-10", "KRW", "900", "138", "762"))
		toss.pageOf = 2

		first, err := svc.List(ctx, alice, "", "")
		if err != nil || len(first.Dividends) != 3 || first.CollectedAt == nil || first.Collecting || first.CollectFailed {
			t.Fatalf("first = %+v, %v", first, err)
		}
		asked := toss.queries()
		if len(asked) != 2 || asked[0].From != "" || asked[0].Limit != 100 || !slices.Equal(asked[0].Types, []string{broker.TxDividend}) {
			t.Fatalf("the first collection must read from the start: %+v", asked)
		}
		/* within the hour nothing is asked */
		time.Sleep(59 * time.Minute)
		if _, err := svc.List(ctx, alice, "", ""); err != nil || len(toss.queries()) != 2 {
			t.Fatalf("asked %d times within the hour, %v", len(toss.queries()), err)
		}
		/* later a new one is added and the old ones are read again without doubling */
		time.Sleep(2 * time.Hour)
		toss.mu.Lock()
		toss.lines["a"] = slices.Insert(toss.lines["a"], 0, paid("000001", "2000-01-01", "KRW", "10", "0", "10"))
		toss.mu.Unlock()
		again, err := svc.List(ctx, alice, "", "")
		if err != nil || len(again.Dividends) != 4 || again.Dividends[0].PayDate != "2000-01-01" {
			t.Fatalf("again = %+v, %v", again, err)
		}
		if q := toss.queries()[2]; q.From != "1999-12-25" {
			t.Fatalf("a later collection reads from %q, want seven days before the last", q.From)
		}
		/* read from the very start once more, as after registering the key again */
		store.syncs = map[string]time.Time{}
		if again, err = svc.List(ctx, alice, "", ""); err != nil || len(again.Dividends) != 4 {
			t.Fatalf("from the start again = %+v, %v", again, err)
		}
	})
}

func TestEqualDividendsBothCountUnlessAPageRepeatsOne(t *testing.T) {
	twin := paid("000001", "1999-12-01", "KRW", "100", "15", "85")
	t.Run("two on one page are two", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc, _, toss := setup(twin, twin)
			out, err := svc.List(context.Background(), alice, "", "")
			if err != nil || len(out.Dividends) != 2 || len(toss.queries()) != 1 {
				t.Fatalf("%+v, %v, %d calls", out, err, len(toss.queries()))
			}
		})
	})
	t.Run("two on two pages are two", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc, _, toss := setup(paid("000002", "1999-12-03", "KRW", "7", "0", "7"), twin, twin)
			toss.pageOf = 2
			out, err := svc.List(context.Background(), alice, "", "")
			if err != nil || len(out.Dividends) != 3 {
				t.Fatalf("%+v, %v", out, err)
			}
			if q := toss.queries(); len(q) != 3 || q[2].From != "1999-12-01" || q[2].To != "1999-12-01" {
				t.Fatalf("the day must be read on its own: %+v", q)
			}
		})
	})
	t.Run("one pushed over the edge of a page is one", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc, _, toss := setup(paid("000002", "1999-12-03", "KRW", "7", "0", "7"), twin, paid("000003", "1999-11-01", "KRW", "9", "0", "9"))
			toss.pageOf = 2
			fresh := paid("000004", "1999-12-31", "KRW", "3", "0", "3")
			toss.shift = &fresh
			out, err := svc.List(context.Background(), alice, "000001", "")
			if err != nil || len(out.Dividends) != 1 {
				t.Fatalf("%+v, %v", out, err)
			}
		})
	})
}

func TestTheSameDividendHasTheSameKey(t *testing.T) {
	base := paid("000001", "1999-12-01", "KRW", "100", "15", "85")
	key := contentOf("ref", base)
	same := base
	same.Amount, same.TransactionTime, same.ExchangeRate = num("100.00"), "1999-12-01T00:00:00Z", num("1400")
	if contentOf("ref", same) != key {
		t.Error("the way a number or time is written, or the exchange rate, changed the key")
	}
	for name, change := range map[string]func(*broker.Transaction){
		"time":     func(x *broker.Transaction) { x.TransactionTime = "1999-12-01T09:00:01+09:00" },
		"day":      func(x *broker.Transaction) { x.SettlementDate = "1999-12-02" },
		"stock":    func(x *broker.Transaction) { x.StockCode = "000002" },
		"currency": func(x *broker.Transaction) { x.Currency = text("USD") },
		"tax":      func(x *broker.Transaction) { x.Tax = nil },
		"cancel":   func(x *broker.Transaction) { x.Cancelled = true },
	} {
		other := base
		change(&other)
		if contentOf("ref", other) == key {
			t.Errorf("another %s gave the same key", name)
		}
	}
	if contentOf("other", base) == key {
		t.Error("another account gave the same key")
	}
}

func TestAReadingThatDoesNotEndIsNotTakenAsComplete(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, store, toss := setup(paid("000001", "1999-12-01", "KRW", "100", "15", "85"))
		toss.loop = true
		out, err := svc.List(context.Background(), alice, "", "")
		if err != nil || !out.CollectFailed || out.CollectedAt != nil || len(out.Dividends) != 1 || len(store.syncs) != 0 {
			t.Fatalf("%+v, %v, syncs %v", out, err, store.syncs)
		}
		if n := len(toss.queries()); n > 5 {
			t.Fatalf("%d calls for a cursor that goes in circles", n)
		}
	})
}

func TestAFailedCollectionStoresNothingAndRestsAMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		svc, store, toss := setup(paid("000001", "1999-12-01", "KRW", "100", "15", "85"))
		toss.fail = &broker.APIError{Kind: broker.FailUnavailable}
		for range 3 {
			out, err := svc.Summary(ctx, alice, 1999)
			if err != nil || !out.CollectFailed || out.CollectedAt != nil {
				t.Fatalf("%+v, %v", out, err)
			}
		}
		if len(toss.queries()) != 1 || store.saves != 0 {
			t.Fatalf("%d calls, %d saves", len(toss.queries()), store.saves)
		}
		toss.fail = nil
		/* a changed key is tried at once, otherwise it is tried after the minute */
		svc.KeysChanged(alice)
		if out, err := svc.Summary(ctx, alice, 1999); err != nil || out.CollectFailed || out.Total.NetKrw.String() != "85" {
			t.Fatalf("%+v, %v", out, err)
		}
	})
}

func TestASlowCollectionGoesOnAfterTheAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, _, toss := setup(paid("000001", "1999-12-01", "KRW", "100", "15", "85"))
		toss.hold = make(chan struct{})
		ctx, cancel := context.WithCancel(context.Background())
		start := time.Now()
		var wg sync.WaitGroup
		for range 3 {
			wg.Go(func() {
				out, err := svc.List(ctx, alice, "", "")
				if err != nil || !out.Collecting || len(out.Dividends) != 0 {
					t.Errorf("%+v, %v", out, err)
				}
			})
		}
		wg.Wait()
		if took := time.Since(start); took != screenWait {
			t.Fatalf("answered after %s", took)
		}
		cancel()
		close(toss.hold)
		synctest.Wait()
		out, err := svc.List(context.Background(), alice, "", "")
		if err != nil || len(out.Dividends) != 1 || len(toss.queries()) != 1 {
			t.Fatalf("%+v, %v, %d calls: three screens share one collection", out, err, len(toss.queries()))
		}
	})
}

func TestDailyCollectionReadsEveryUserAndOnlyTheirOwn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		svc, _, toss := setup(paid("000001", "1999-12-01", "KRW", "100", "15", "85"))
		toss.lines["b"] = []broker.Transaction{paid("000002", "1999-12-02", "KRW", "200", "30", "170")}
		svc.CollectAll(ctx)
		if len(toss.queries()) != 2 {
			t.Fatalf("%d calls for two users", len(toss.queries()))
		}
		for user, code := range map[string]string{alice: "000001", bob: "000002"} {
			out, err := svc.List(ctx, user, "", "")
			if err != nil || len(out.Dividends) != 1 || out.Dividends[0].StockCode != code {
				t.Fatalf("%s sees %+v, %v", user, out, err)
			}
		}
		if len(toss.queries()) != 2 {
			t.Fatal("the screen collected again right after the daily collection")
		}
	})
}

func TestNextDaily(t *testing.T) {
	for now, want := range map[string]string{
		"2026-12-26T07:29:59+09:00": "2026-12-26T07:30:00+09:00",
		"2026-12-26T07:30:00+09:00": "2026-12-27T07:30:00+09:00",
		"2026-12-31T23:00:00Z":      "2027-01-02T07:30:00+09:00",
	} {
		at, _ := time.Parse(time.RFC3339, now)
		if got := NextDaily(at).Format(time.RFC3339); got != want {
			t.Errorf("after %s: %s, want %s", now, got, want)
		}
	}
}

func sum(month int, code, currency, gross, tax, net string) Sum {
	return Sum{Month: month, StockCode: code, Currency: currency, Gross: *num(gross), Tax: *num(tax), Net: *num(net), Count: 1}
}

func TestSummaryAddsUpByMonthStockAndCurrency(t *testing.T) {
	out := summarize(2026, []Sum{
		sum(3, "000001", "KRW", "1000", "154", "846"),
		sum(3, "TESTA", "USD", "2.5", "0.37", "2.13"),
		sum(6, "TESTA", "USD", "1.25", "0.18", "1.07"),
		sum(6, "000001", "KRW", "500", "77", "423"),
	}, num("1400.5"))
	raw, _ := json.Marshal(out.Total)
	/* 3.75 and 0.55 and 3.2 dollars at 1400.5: 5251.875, 770.275 and 4481.6 won */
	if want := `{"currencies":[{"currency":"KRW","grossAmount":1500,"taxAmount":231,"netAmount":1269,"count":2},` +
		`{"currency":"USD","grossAmount":3.75,"taxAmount":0.55,"netAmount":3.20,"count":2}],"grossKrw":6752,"taxKrw":1001,"netKrw":5751}`; string(raw) != want {
		t.Fatalf("total\n got %s\nwant %s", raw, want)
	}
	if len(out.Months) != 12 || out.Months[2].Month != 3 || out.Months[2].NetKrw.String() != "3829" || out.Months[5].NetKrw.String() != "1922" {
		t.Fatalf("months = %+v", out.Months)
	}
	if m := out.Months[0]; m.NetKrw == nil || !m.NetKrw.IsZero() || m.Currencies == nil || len(m.Currencies) != 0 {
		t.Fatalf("a month without a dividend = %+v", m)
	}
	if len(out.Stocks) != 2 || out.Stocks[0].StockCode != "TESTA" || out.Stocks[0].NetKrw.String() != "4482" || *out.Stocks[1].StockName != "000001" {
		t.Fatalf("stocks = %+v", out.Stocks)
	}
	if out.FxBasis != FxCurrent || !strings.Contains(out.FxNote, "지금 환율") || out.UsdKrwRate.String() != "1400.5" || out.FxMissing {
		t.Fatalf("fx = %s %s %v %v", out.FxBasis, out.FxNote, out.UsdKrwRate, out.FxMissing)
	}
}

func TestSummaryWithoutARateShowsNoWonTotalThatLeavesDollarsOut(t *testing.T) {
	out := summarize(2026, []Sum{sum(1, "000001", "KRW", "100", "15", "85"), sum(2, "TESTA", "USD", "1", "0.15", "0.85")}, nil)
	if !out.FxMissing || out.Total.NetKrw != nil || len(out.Total.Currencies) != 2 {
		t.Fatalf("total = %+v", out.Total)
	}
	if out.Months[0].NetKrw.String() != "85" || out.Months[1].NetKrw != nil {
		t.Fatalf("months = %+v", out.Months[:2])
	}
	if len(out.Stocks) != 2 || out.Stocks[0].StockCode != "000001" || out.Stocks[1].NetKrw != nil {
		t.Fatalf("a stock without a won figure goes last: %+v", out.Stocks)
	}
}

func TestListGoesPageByPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		var lines []broker.Transaction
		for i := range 120 {
			/* three on each day, so a page ends in the middle of one */
			day := time.Date(1999, 12, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -i/3).Format(time.DateOnly)
			lines = append(lines, paid("000001", day, "KRW", strconv.Itoa(i+1), "0", strconv.Itoa(i+1)))
		}
		svc, _, _ := setup(lines...)
		seen := map[string]bool{}
		cursor, pages := "", 0
		for {
			out, err := svc.List(ctx, alice, "", cursor)
			if err != nil {
				t.Fatal(err)
			}
			pages++
			for _, d := range out.Dividends {
				seen[d.ID] = true
			}
			if !out.HasNext {
				break
			}
			cursor = *out.NextCursor
		}
		if pages != 3 || len(seen) != 120 {
			t.Fatalf("%d pages with %d different rows", pages, len(seen))
		}
		/* the cursor of one user shows another user nothing of theirs */
		if out, err := svc.List(ctx, bob, "", cursor); err != nil || len(out.Dividends) != 0 {
			t.Fatalf("bob sees %+v, %v", out, err)
		}
	})
}

func TestRoutesNeedAUserAndRefuseWrongQueries(t *testing.T) {
	svc, _, _ := setup()
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewHandler(svc).Routes(r)
	for _, c := range []struct {
		user   bool
		path   string
		status int
		has    string
	}{
		{false, "/api/v1/invest/dividends", 401, "COMMON401"},
		{false, "/api/v1/invest/dividends/summary", 401, "COMMON401"},
		{true, "/api/v1/invest/dividends", 200, `"dividends":[]`},
		{true, "/api/v1/invest/dividends/summary", 200, `"stocks":[]`},
		{true, "/api/v1/invest/dividends/summary?year=abc", 400, "INV026"},
		{true, "/api/v1/invest/dividends/summary?year=0", 400, "INV026"},
		{true, "/api/v1/invest/dividends/summary?year=99999", 400, "INV026"},
		{true, "/api/v1/invest/dividends?stockCode=" + strings.Repeat("A", 51), 400, "INV026"},
		{true, "/api/v1/invest/dividends?stockCode=A%00", 400, "INV026"},
		{true, "/api/v1/invest/dividends?cursor=nope", 400, "INV027"},
	} {
		req := httptest.NewRequest(http.MethodGet, c.path, nil)
		if c.user {
			req.Header.Set(authheader.HeaderUserID, alice)
			req.Header.Set(authheader.HeaderUserRole, "USER")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.has) {
			t.Errorf("%s = %d %s", c.path, w.Code, w.Body)
		}
	}
}

func TestBadCursors(t *testing.T) {
	for _, s := range []string{"!", "YQ", Spot{ID: "short"}.encode(), Spot{ID: strings.Repeat("\x00", 26)}.encode()} {
		if _, err := decodeSpot(s); !errors.Is(err, ErrCursor) {
			t.Errorf("%q: %v", s, err)
		}
	}
	at := Spot{Day: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), ID: "01TESTROW00000000000000000"}
	if got, err := decodeSpot(at.encode()); err != nil || *got != at {
		t.Errorf("%+v, %v", got, err)
	}
}
