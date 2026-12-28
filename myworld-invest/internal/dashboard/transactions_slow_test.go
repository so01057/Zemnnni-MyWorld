package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

/* Every account, code, date and amount below is made up, and the clock is that of synctest. */

/* silent is longer than any limit: the broker does not answer. */
const silent = time.Hour

/* takesBy gives the first page of each account after its own time, and the pages after it at once. */
func takesBy(times map[string]time.Duration) func(appKey, cursor string) time.Duration {
	return func(appKey, cursor string) time.Duration {
		if cursor != "" {
			return 0
		}
		return times[strings.TrimPrefix(appKey, "test-key-")]
	}
}

func failedIDs(list TxList) string {
	var ids []string
	for _, f := range list.FailedBrokers {
		ids = append(ids, f.KeyID)
	}
	return strings.Join(ids, " ")
}

/* unavailable is the INV023 of a broker that does not answer, with the text of the dashboard. */
func unavailable(err error) bool {
	var re *response.Error
	return errors.As(err, &re) && re.Code == "INV023" && re.Status == http.StatusServiceUnavailable &&
		re.Detail == broker.UserMessage(flakyFailures["unavailable"])
}

func TestSilentAccountsAreWaitedForTogether(t *testing.T) {
	captureLog(t)
	five := []string{"a", "b", "c", "d", "e"}
	for name, c := range map[string]struct {
		takes  map[string]time.Duration
		took   time.Duration
		failed string
		read   []string
	}{
		"all five silent":  {takes: map[string]time.Duration{"a": silent, "b": silent, "c": silent, "d": silent, "e": silent}, took: onScreen.max},
		"two silent":       {takes: map[string]time.Duration{"b": silent, "d": silent}, took: onScreen.max, failed: "kb kd", read: []string{"a", "c", "e"}},
		"just in time":     {takes: map[string]time.Duration{"c": onScreen.max - time.Millisecond}, took: onScreen.max - time.Millisecond, read: five},
		"just out of time": {takes: map[string]time.Duration{"c": onScreen.max + time.Millisecond}, took: onScreen.max, failed: "kc", read: []string{"a", "b", "d", "e"}},
		"only one answers": {takes: map[string]time.Duration{"a": silent, "b": silent, "c": silent, "d": silent}, took: onScreen.max, failed: "ka kb kc kd", read: []string{"e"}},
	} {
		for _, bare := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					svc, toss := flakyService(five...)
					toss.slow, toss.bare = takesBy(c.takes), bare
					start := time.Now()
					first, err := svc.Transactions(context.Background(), "u1", TxFilter{}, "")
					if took := time.Since(start); took != c.took {
						t.Fatalf("took %s, want %s", took, c.took)
					}
					if len(c.read) == 0 {
						if !unavailable(err) || len(toss.asked) != len(five) {
							t.Fatalf("%+v %v, broker asked %d times", first, err, len(toss.asked))
						}
						return
					}
					if err != nil || failedIDs(first) != c.failed || len(first.Transactions) == 0 {
						t.Fatalf("failed %q, %d lines, %v", failedIDs(first), len(first.Transactions), err)
					}
					for _, f := range first.FailedBrokers {
						if f.Reason != ReasonAPIFailed || f.Message != broker.UserMessage(flakyFailures["unavailable"]) {
							t.Fatalf("failedBrokers entry = %+v", f)
						}
					}
					/* the lines are those of the accounts that answered, to the end of the list */
					healthy, all := flakyService(c.read...)
					want := walkOn(t, healthy, all, len(c.read), TxFilter{}, nil)
					svc, toss = flakyService(five...)
					toss.slow, toss.bare = takesBy(c.takes), bare
					got := walkOn(t, svc, toss, len(five), TxFilter{}, func() { toss.slow = nil })
					if !slices.Equal(got.codes, want.codes) || got.failed != 0 {
						t.Fatalf("lines = %v\nwant %v (%d failed)", got.codes, want.codes, got.failed)
					}
				})
			})
		}
	}
}

/* Every read after the first ones is not answered once, in turn: the whole list comes all the same. */
func TestASilentReadFurtherDownLosesNoLine(t *testing.T) {
	captureLog(t)
	healthy, all := flakyService("a", "b", "c")
	want := walkOn(t, healthy, all, 3, TxFilter{}, nil)
	cut, failed := 0, 0
	for at := 4; at <= len(all.asked); at++ {
		synctest.Test(t, func(t *testing.T) {
			svc, toss := flakyService("a", "b", "c")
			hit := false
			toss.slow = func(string, string) time.Duration {
				if len(toss.asked) == at {
					hit = true
					return silent
				}
				return 0
			}
			start := time.Now()
			got := walkOn(t, svc, toss, 3, TxFilter{}, nil)
			if took := time.Since(start); !hit || took != onScreen.max {
				t.Fatalf("read %d (hit %v): the whole list took %s", at, hit, took)
			}
			if !slices.Equal(got.codes, want.codes) || len(got.first.FailedBrokers) != 0 {
				t.Fatalf("read %d: lines = %v\nwant %v", at, got.codes, want.codes)
			}
			failed += got.failed
			if got.failed == 0 {
				cut++
			}
		})
	}
	/* both ways were taken: a page that ends early, and INV023 when there was no line yet */
	if cut == 0 || failed == 0 {
		t.Fatalf("%d pages ended early, %d requests failed", cut, failed)
	}
}

func TestAListEndsWhenItsWholeTimeIsUp(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		healthy, all := flakyService("a", "b")
		want := walkOn(t, healthy, all, 2, TxFilter{}, nil)

		/* no read is over its own 10 seconds, but the third one in a row would end at 27 */
		svc, toss := flakyService("a", "b")
		toss.takes = 9 * time.Second
		var codes []string
		cursor := ""
		for page := 1; ; page++ {
			start := time.Now()
			list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, cursor)
			took := time.Since(start)
			if err != nil || len(list.FailedBrokers) != 0 || len(list.Transactions) == 0 || took > txListMax || page == 1 && took != txListMax {
				t.Fatalf("page %d after %s: %d lines, failed %q, %v", page, took, len(list.Transactions), failedIDs(list), err)
			}
			for _, x := range list.Transactions {
				codes = append(codes, x.StockCode)
			}
			if !list.HasNext {
				break
			}
			cursor = *list.NextCursor
		}
		if !slices.Equal(codes, want.codes) {
			t.Fatalf("lines = %v\nwant %v", codes, want.codes)
		}

		/* a later page needs every account before its first line: up before the third gave its own */
		svc, toss = flakyService("a", "b", "c")
		first, err := svc.Transactions(context.Background(), "u1", TxFilter{}, "")
		if err != nil || !first.HasNext {
			t.Fatalf("first = %+v %v", first, err)
		}
		toss.takes = 9 * time.Second
		start := time.Now()
		list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, *first.NextCursor)
		if took := time.Since(start); !unavailable(err) || took != txListMax || len(list.Transactions) != 0 {
			t.Fatalf("no line yet: %+v %v after %s", list, err, took)
		}

		/* with no time left the broker is not asked at all */
		svc, toss = flakyService("a")
		over, cancel := context.WithTimeout(context.Background(), 0)
		defer cancel()
		src := &txSource{key: flakyKey("a"), spot: txSpot{Key: "ka"}}
		if err := svc.loadTxs(over, src, TxFilter{}); !unavailable(err) || src.unread == nil || src.loaded || len(toss.asked) != 0 {
			t.Fatalf("out of time: %v, broker asked %d times", err, len(toss.asked))
		}
	})
}

/* The answers come in another order every time; the list does not show it. */
func TestTheOrderOfAnswersDoesNotShow(t *testing.T) {
	captureLog(t)
	accounts := []string{"a", "b", "c", "d", "e"}
	read := func(t *testing.T, takes map[string]time.Duration, down ...string) (string, error) {
		t.Helper()
		svc, toss := flakyService(accounts...)
		toss.slow = takesBy(takes)
		kinds := []string{"auth", "limited", "unavailable", "unreadable", "auth"}
		toss.fail = func(appKey, _ string) error {
			if i := slices.Index(down, strings.TrimPrefix(appKey, "test-key-")); i >= 0 {
				return flakyFailures[kinds[i]]
			}
			return nil
		}
		list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, "")
		raw, _ := json.Marshal(list)
		return string(raw), err
	}
	rnd := rand.New(rand.NewPCG(7, 6))
	synctest.Test(t, func(t *testing.T) {
		want, err := read(t, nil, "b", "d")
		if err != nil || !strings.Contains(want, `"failedBrokers":[{"keyId":"kb",`) {
			t.Fatalf("at once: %s %v", want, err)
		}
		_, wantErr := read(t, nil, accounts...)
		for range 40 {
			takes := map[string]time.Duration{}
			for i, at := range rnd.Perm(len(accounts)) {
				takes[accounts[i]] = time.Duration(at+1) * time.Second
			}
			if got, err := read(t, takes, "b", "d"); err != nil || got != want {
				t.Fatalf("%v: %s %v\nwant %s", takes, got, err, want)
			}
			/* all fail: the first account's failure, whoever failed first */
			_, err := read(t, takes, accounts...)
			var got, first *response.Error
			if !errors.As(err, &got) || !errors.As(wantErr, &first) || got.Status != first.Status || got.Code != first.Code || got.Detail != first.Detail {
				t.Fatalf("%v: %v, want %v", takes, err, wantErr)
			}
		}
	})
}

func TestARequestThatEndsStopsEveryRead(t *testing.T) {
	for name, c := range map[string]struct {
		slow  func(appKey, cursor string) time.Duration
		asked int
	}{
		"in the first reads": {slow: func(string, string) time.Duration { return silent }, asked: 5},
		"further down, with lines picked": {slow: func(_, cursor string) time.Duration {
			if cursor != "" {
				return silent
			}
			return 0
		}, asked: 6},
	} {
		for _, bare := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				logs := captureLog(t)
				/* synctest.Test does not end while a goroutine of the list is left */
				synctest.Test(t, func(t *testing.T) {
					svc, toss := flakyService("a", "b", "c", "d", "e")
					toss.slow, toss.bare = c.slow, bare
					ctx, cancel := context.WithCancel(context.Background())
					time.AfterFunc(3*time.Second, cancel)
					start := time.Now()
					list, err := svc.Transactions(ctx, "u1", TxFilter{}, "")
					if took := time.Since(start); !errors.Is(err, context.Canceled) || took != 3*time.Second ||
						len(list.FailedBrokers) != 0 || len(list.Transactions) != 0 {
						t.Fatalf("%+v %v after %s", list, err, took)
					}
					if toss.running.Load() != 0 || len(toss.asked) != c.asked {
						t.Fatalf("%d reads left, %d asked", toss.running.Load(), len(toss.asked))
					}
					if len(svc.late.until) != 0 || strings.Contains(logs.String(), "실패") {
						t.Fatalf("written down as a failure: %v %s", svc.late.until, logs.String())
					}
				})
			})
		}
	}
}

/* mute is a broker whose balances do not come either. */
type mute struct{ *flakyClient }

func (m mute) FetchBalance(ctx context.Context, _, _ string, _ *string) (broker.Balance, error) {
	<-ctx.Done()
	return broker.Balance{}, flakyFailures["unavailable"]
}

func TestASlowListDoesNotShortenTheDashboard(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		_, toss := flakyService()
		toss.takes = silent
		svc := NewService(userKeys{"u1": {flakyKey("a")}}, broker.NewClients(mute{toss}))
		ctx := context.Background()
		took := func(read func() error) time.Duration {
			start := time.Now()
			_ = read()
			return time.Since(start)
		}
		list := func() error { _, err := svc.Transactions(ctx, "u1", TxFilter{}, ""); return err }
		screen := func() error { _, err := svc.Screen(ctx, "u1"); return err }
		if got := took(list); got != onScreen.max || len(svc.late.until) != 0 {
			t.Fatalf("the list took %s, late %v", got, svc.late.until)
		}
		if got := took(screen); got != onScreen.max {
			t.Fatalf("the dashboard after it took %s, want %s", got, onScreen.max)
		}
		/* and the other way round: the list neither takes the short limit of the dashboard nor lifts it */
		if got := took(list); got != onScreen.max {
			t.Fatalf("the list after a late dashboard took %s", got)
		}
		toss.takes = 0
		if err := list(); err != nil {
			t.Fatal(err)
		}
		if got := took(screen); got != onScreen.late {
			t.Fatalf("the late dashboard took %s, want %s", got, onScreen.late)
		}
	})
}
