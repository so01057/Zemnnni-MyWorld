package dashboard

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

/* Every account, code, date and amount below is made up. */

/*
flakyClient is a pagedClient that filters its pages, as Toss does, and fails the reads fail names.

	takes is how long a read lasts, or slow when it is there; a read that ctx ends first fails as at
	Toss, or with ctx's error when bare. peak is the most reads that were under way together. fail
	and slow run one at a time and may look at asked, which can be ahead of them.
*/
type flakyClient struct {
	pagedClient
	fail    func(appKey, cursor string) error
	takes   time.Duration
	slow    func(appKey, cursor string) time.Duration
	bare    bool
	running atomic.Int32
	peak    atomic.Int32
}

func (c *flakyClient) FetchTransactionPage(ctx context.Context, appKey, secret string, account *string, q broker.TxQuery) (broker.TxPage, error) {
	running := c.running.Add(1)
	defer c.running.Add(-1)
	page, err := c.pagedClient.FetchTransactionPage(ctx, appKey, secret, account, q)
	takes, failure := c.takes, error(nil)
	c.mu.Lock()
	c.peak.Store(max(c.peak.Load(), running))
	if c.slow != nil {
		takes = c.slow(appKey, q.Cursor)
	}
	if c.fail != nil {
		failure = c.fail(appKey, q.Cursor)
	}
	c.mu.Unlock()
	if takes > 0 {
		select {
		case <-time.After(takes):
		case <-ctx.Done():
			if c.bare {
				return broker.TxPage{}, ctx.Err()
			}
			return broker.TxPage{}, flakyFailures["unavailable"]
		}
	}
	if failure != nil {
		return broker.TxPage{}, failure
	}
	if err != nil {
		return broker.TxPage{}, err
	}
	filter := TxFilter{Types: q.Types, From: q.From, To: q.To}
	out := broker.TxPage{Next: page.Next}
	for _, x := range page.Items {
		if filter.takes(txItem(broker.Key{}, x)) {
			out.Items = append(out.Items, x)
		}
	}
	return out, nil
}

var flakyFailures = map[string]*broker.APIError{
	"auth":        {Broker: broker.Toss, Kind: broker.FailAuth, Status: http.StatusUnauthorized},
	"limited":     {Broker: broker.Toss, Kind: broker.FailLimited, Status: http.StatusTooManyRequests},
	"unavailable": {Broker: broker.Toss, Kind: broker.FailUnavailable, Status: http.StatusInternalServerError},
	"unreadable":  {Broker: broker.Toss, Kind: broker.FailResponse},
}

var flakyFilters = map[string]TxFilter{
	"no filter":       {},
	"types and dates": {Types: []string{broker.TxBuy}, From: "2026-10-20", To: "2026-12-18"},
}

func flakyKey(account string) broker.Key {
	return broker.Key{ID: "k" + account, BrokerCode: broker.Toss, AppKey: "test-key-" + account, AppSecret: plainAppSecret,
		Nickname: s("가짜 계좌 " + account)}
}

/* flakyHistory is history with every third line a dividend */
func flakyHistory(account string, count, size int, day time.Time, pending int) map[string]broker.TxPage {
	pages := history(account, count, size, day, pending)
	for _, page := range pages {
		for i := range page.Items {
			if i%3 == 2 {
				page.Items[i].Type, page.Items[i].TradeType, page.Items[i].Flow = broker.TxDividend, "", broker.FlowIn
			}
		}
	}
	return pages
}

/* flakyService is a user u1 with the named accounts out of a, b, c, d and e */
func flakyService(accounts ...string) (*Service, *flakyClient) {
	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	toss := &flakyClient{pagedClient: pagedClient{fakeClient: fakeClient{code: broker.Toss}, pages: map[string]map[string]broker.TxPage{
		"test-key-a": flakyHistory("a", 60, 10, day, 2),
		"test-key-b": flakyHistory("b", 35, 7, day.AddDate(0, 0, -1), 1),
		"test-key-c": flakyHistory("c", 24, 10, day.AddDate(0, 0, -2), 0),
		"test-key-d": flakyHistory("d", 18, 9, day.AddDate(0, 0, -1), 1),
		"test-key-e": flakyHistory("e", 12, 10, day.AddDate(0, 0, -4), 0),
	}}}
	var keys []broker.Key
	for _, a := range accounts {
		keys = append(keys, flakyKey(a))
	}
	return NewService(userKeys{"u1": keys}, broker.NewClients(toss)), toss
}

func isTxBroker(err error) bool {
	var re *response.Error
	return errors.As(err, &re) && re.Code == "INV023"
}

/* walk is what reading a list to its end saw */
type walk struct {
	codes  []string
	first  TxList
	failed int
}

/*
walkOn reads the list to its end, as a screen does: an INV023 is asked again with the same

	cursor. between runs after the first page. No request may read more than accounts + 2 pages.
*/
func walkOn(t *testing.T, svc *Service, toss *flakyClient, accounts int, filter TxFilter, between func()) walk {
	t.Helper()
	var w walk
	cursor, listed := "", 0
	for range 100 {
		asked := len(toss.asked)
		list, err := svc.Transactions(context.Background(), "u1", filter, cursor)
		if n := len(toss.asked) - asked; n > accounts+txExtraPages {
			t.Fatalf("one request read %d pages of %d accounts", n, accounts)
		}
		if err != nil {
			if !isTxBroker(err) {
				t.Fatalf("after %d pages: %v", listed, err)
			}
			w.failed++
			continue
		}
		if list.FailedBrokers == nil || (cursor != "" && len(list.FailedBrokers) != 0) {
			t.Fatalf("page %d: failedBrokers = %#v", listed+1, list.FailedBrokers)
		}
		if listed++; listed == 1 {
			w.first = list
			if between != nil {
				between()
			}
		}
		for _, x := range list.Transactions {
			w.codes = append(w.codes, x.StockCode)
		}
		if !list.HasNext {
			return w
		}
		cursor = *list.NextCursor
	}
	t.Fatal("the list does not end")
	return w
}

func TestAnAccountThatFailsFirstIsLeftOutAndNamed(t *testing.T) {
	captureLog(t)
	for fname, filter := range flakyFilters {
		healthy, asked := flakyService("a", "c")
		want := walkOn(t, healthy, asked, 2, filter, nil)
		if len(want.codes) == 0 || len(want.first.FailedBrokers) != 0 {
			t.Fatalf("%s: healthy list %+v", fname, want)
		}
		for name, failure := range flakyFailures {
			t.Run(fname+"/"+name, func(t *testing.T) {
				svc, toss := flakyService("a", "b", "c")
				toss.fail = func(appKey, _ string) error {
					if appKey == "test-key-b" {
						return failure
					}
					return nil
				}
				got := walkOn(t, svc, toss, 3, filter, func() { toss.fail = nil })
				if entry := apiFailed(flakyKey("b"), failure); len(got.first.FailedBrokers) != 1 || got.first.FailedBrokers[0] != entry ||
					entry.Reason != ReasonAPIFailed || entry.Message == "" {
					t.Fatalf("failedBrokers = %+v, want %+v", got.first.FailedBrokers, entry)
				}
				/* the broker is back from the second page on, and the account still stays out */
				if !slices.Equal(got.codes, want.codes) || got.failed != 0 {
					t.Fatalf("lines = %v\nwant %v (%d failed)", got.codes, want.codes, got.failed)
				}
				if n := strings.Count(strings.Join(toss.asked, " "), "test-key-b:"); n != 1 {
					t.Fatalf("the account left out was read %d times", n)
				}
				if got.first.NextCursor != nil {
					raw, err := base64.RawURLEncoding.DecodeString(*got.first.NextCursor)
					if err != nil || strings.Contains(string(raw), `"kb"`) {
						t.Fatalf("cursor = %s %v", raw, err)
					}
				}
				for i, q := range toss.queries {
					if !slices.Equal(q.Types, filter.Types) || q.From != filter.From || q.To != filter.To {
						t.Fatalf("query %d = %+v", i, q)
					}
				}
			})
		}
	}
}

/* Every read after the first ones fails once, in turn: the whole list comes all the same. */
func TestAnAccountThatFailsLaterLosesNoLine(t *testing.T) {
	captureLog(t)
	for fname, filter := range flakyFilters {
		t.Run(fname, func(t *testing.T) {
			healthy, all := flakyService("a", "b", "c")
			want := walkOn(t, healthy, all, 3, filter, nil)
			cut, failed := 0, 0
			for at := 4; at <= len(all.asked); at++ {
				for name, failure := range flakyFailures {
					svc, toss := flakyService("a", "b", "c")
					/* counted here: reads side by side can all be in asked before the first comes here */
					hit, reads := false, 0
					toss.fail = func(string, string) error {
						if reads++; reads == at {
							hit = true
							return failure
						}
						return nil
					}
					got := walkOn(t, svc, toss, 3, filter, nil)
					if !hit || !slices.Equal(got.codes, want.codes) || len(got.first.FailedBrokers) != 0 {
						t.Fatalf("read %d %s (hit %v): lines = %v\nwant %v", at, name, hit, got.codes, want.codes)
					}
					failed += got.failed
					if got.failed == 0 {
						cut++
					}
				}
			}
			/* both ways were taken: a page that ends early, and INV023 when there was no line yet */
			if cut == 0 || failed == 0 {
				t.Fatalf("%d pages ended early, %d requests failed", cut, failed)
			}
		})
	}
}

func TestAListFailsOnlyWhenEveryAccountDoes(t *testing.T) {
	captureLog(t)
	ctx := context.Background()
	kinds := map[string]error{"test-key-a": flakyFailures["auth"], "test-key-b": flakyFailures["limited"], "test-key-c": flakyFailures["unavailable"]}
	fail := func(appKey, _ string) error { return kinds[appKey] }
	for _, tc := range []struct {
		accounts []string
		status   int
		text     error
	}{
		{[]string{"a", "b", "c"}, http.StatusBadGateway, flakyFailures["auth"]},
		{[]string{"b", "a"}, http.StatusServiceUnavailable, flakyFailures["limited"]},
		{[]string{"a"}, http.StatusBadGateway, flakyFailures["auth"]},
	} {
		svc, toss := flakyService(tc.accounts...)
		toss.fail = fail
		list, err := svc.Transactions(ctx, "u1", TxFilter{}, "")
		var re *response.Error
		if !errors.As(err, &re) || re.Code != "INV023" || re.Status != tc.status || re.Detail != broker.UserMessage(tc.text) || len(list.Transactions) != 0 {
			t.Errorf("%v: %+v %v", tc.accounts, list, err)
		}
		if len(toss.asked) != len(tc.accounts) {
			t.Errorf("%v: broker asked %d times", tc.accounts, len(toss.asked))
		}
	}

	/* the other account has no line at all: an empty list that says who is missing */
	svc, toss := flakyService("a", "b")
	toss.pages["test-key-b"] = map[string]broker.TxPage{"": {}}
	toss.fail = func(appKey, _ string) error {
		if appKey == "test-key-a" {
			return flakyFailures["auth"]
		}
		return nil
	}
	list, err := svc.Transactions(ctx, "u1", TxFilter{}, "")
	if err != nil || list.HasNext || len(list.FailedBrokers) != 1 || list.FailedBrokers[0].KeyID != "ka" {
		t.Fatalf("nothing in the other account: %+v %v", list, err)
	}
	raw, _ := json.Marshal(list)
	if !strings.Contains(string(raw), `"transactions":[]`) || !strings.Contains(string(raw), `"failedBrokers":[{"keyId":"ka",`) ||
		strings.Contains(string(raw), "test-key") || strings.Contains(string(raw), plainAppSecret) {
		t.Fatalf("answer = %s", raw)
	}

	/* an account of empty pages does not use up the reads before the failing one had its turn */
	svc, toss = flakyService("a", "b")
	toss.pages["test-key-a"] = map[string]broker.TxPage{"": {Next: "1"}, "1": {Next: "2"}, "2": {Next: "3"}, "3": {Next: "4"}, "4": {}}
	toss.fail = func(appKey, _ string) error {
		if appKey == "test-key-b" {
			return flakyFailures["limited"]
		}
		return nil
	}
	list, err = svc.Transactions(ctx, "u1", TxFilter{}, "")
	if err != nil || !list.HasNext || len(list.FailedBrokers) != 1 || len(toss.asked) != 2+txExtraPages {
		t.Fatalf("empty pages: %+v %v, broker asked %d times", list, err, len(toss.asked))
	}

	/* nobody failed: an empty array, not null */
	svc, _ = flakyService()
	list, err = svc.Transactions(ctx, "u1", TxFilter{}, "")
	if raw, _ = json.Marshal(list); err != nil || !strings.Contains(string(raw), `"failedBrokers":[]`) {
		t.Fatalf("no failure: %s %v", raw, err)
	}
}

func TestAListWithoutAnAccountIsReadAgain(t *testing.T) {
	captureLog(t)
	ctx := context.Background()
	svc, toss := flakyService("a", "b")
	at := newClock()
	svc.txs.now = at.now
	toss.fail = func(appKey, _ string) error {
		if appKey == "test-key-b" {
			return flakyFailures["unavailable"]
		}
		return nil
	}
	read := func() (TxList, int) {
		t.Helper()
		before := len(toss.asked)
		list, err := svc.Transactions(ctx, "u1", TxFilter{}, "")
		if err != nil {
			t.Fatal(err)
		}
		return list, len(toss.asked) - before
	}
	for range 2 {
		if list, asked := read(); len(list.FailedBrokers) != 1 || asked == 0 {
			t.Fatalf("failing: failedBrokers %+v, broker asked %d times", list.FailedBrokers, asked)
		}
	}
	toss.fail = nil
	if list, asked := read(); len(list.FailedBrokers) != 0 || asked == 0 {
		t.Fatalf("back: failedBrokers %+v, broker asked %d times", list.FailedBrokers, asked)
	}
	at.forward(txKeepFor - time.Second)
	if _, asked := read(); asked != 0 {
		t.Fatalf("a whole list was read again within %s", txKeepFor)
	}
	at.forward(time.Second)
	if _, asked := read(); asked == 0 {
		t.Fatalf("a whole list was kept past %s", txKeepFor)
	}
}

func TestSameListsWithoutAnAccountAreReadOneAfterAnother(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		svc, toss := flakyService("b", "c")
		toss.pages["test-key-c"] = map[string]broker.TxPage{"": {}}
		toss.takes = 100 * time.Millisecond
		toss.fail = func(appKey, _ string) error {
			if appKey == "test-key-b" {
				return flakyFailures["limited"]
			}
			return nil
		}
		start := time.Now()
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, "")
				if err != nil || len(list.FailedBrokers) != 1 {
					t.Errorf("failedBrokers %+v, %v", list.FailedBrokers, err)
				}
			})
		}
		wg.Wait()
		/* one list at a time: its two accounts together, and no account of another list beside them */
		if took := time.Since(start); toss.peak.Load() != 2 || len(toss.asked) != 8 || took != 4*toss.takes {
			t.Fatalf("%d reads at once, %d in all, over %s", toss.peak.Load(), len(toss.asked), took)
		}
	})
}

func TestOnlyABrokerFailureLeavesAnAccountOut(t *testing.T) {
	captureLog(t)
	/* the request ends while the second account is read, first at its first page, then further down */
	for _, at := range []int{2, 3} {
		svc, toss := flakyService("a", "b")
		ctx, cancel := context.WithCancel(context.Background())
		toss.fail = func(string, string) error {
			if len(toss.asked) == at {
				cancel()
				return &broker.APIError{Broker: broker.Toss, Kind: broker.FailUnavailable}
			}
			return nil
		}
		list, err := svc.Transactions(ctx, "u1", TxFilter{}, "")
		if err == nil || len(list.FailedBrokers) != 0 || len(list.Transactions) != 0 || len(toss.asked) != at {
			t.Fatalf("ended at read %d: %+v %v, broker asked %d times", at, list, err, len(toss.asked))
		}
		cancel()
		toss.fail = nil
		if list, err = svc.Transactions(context.Background(), "u1", TxFilter{}, ""); err != nil || len(list.FailedBrokers) != 0 {
			t.Fatalf("asked again: %+v %v", list.FailedBrokers, err)
		}
	}

	/* a cursor Toss does not take is INV021, with lines picked before it or not */
	svc, toss := flakyService("a")
	delete(toss.pages["test-key-a"], "a-after-20")
	if list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, ""); err != ErrTxCursor || len(list.Transactions) != 0 {
		t.Fatalf("refused cursor: %+v %v", list, err)
	}

	/* the keys could not be read; and keys that are not called are not in this answer */
	down := errors.New("made-up database failure")
	if _, err := NewService(splitKeys{err: down}, broker.NewClients(toss)).Transactions(context.Background(), "u1", TxFilter{}, ""); !errors.Is(err, down) {
		t.Fatalf("keys not read: %v", err)
	}
	svc = NewService(splitKeys{ok: []broker.Key{flakyKey("b")}, skipped: []broker.Key{flakyKey("c")}}, broker.NewClients(toss))
	if list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, ""); err != nil || len(list.Transactions) == 0 || len(list.FailedBrokers) != 0 {
		t.Fatalf("a skipped key: %+v %v", list.FailedBrokers, err)
	}
}
