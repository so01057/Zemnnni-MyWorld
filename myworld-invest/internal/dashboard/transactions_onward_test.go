package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

var fiveAccounts = []string{"a", "b", "c", "d", "e"}

/* secondPages is a cursor that stands at the second page of each of the five accounts */
func secondPages() string {
	c := txCursor{}
	for i, after := range []int{10, 7, 10, 9, 10} {
		a := fiveAccounts[i]
		c.Spots = append(c.Spots, txSpot{Key: "k" + a, Cursor: fmt.Sprintf("%s-after-%d", a, after)})
	}
	return c.encode()
}

/* onward reads a list from cursor to its end and gives each page as JSON; no request may fail */
func onward(t *testing.T, svc *Service, cursor string) (pages, codes []string) {
	t.Helper()
	for range 100 {
		list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, cursor)
		if err != nil {
			t.Fatalf("after %d pages: %v", len(pages), err)
		}
		raw, _ := json.Marshal(list)
		pages = append(pages, string(raw))
		for _, x := range list.Transactions {
			codes = append(codes, x.StockCode)
		}
		if !list.HasNext {
			return pages, codes
		}
		cursor = *list.NextCursor
	}
	t.Fatal("the list does not end")
	return nil, nil
}

func TestLaterPagesOfSlowAccountsComeToTheEnd(t *testing.T) {
	captureLog(t)
	for _, accounts := range [][]string{fiveAccounts[:3], fiveAccounts} {
		t.Run(fmt.Sprint(len(accounts)), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				healthy, all := flakyService(accounts...)
				want := walkOn(t, healthy, all, len(accounts), TxFilter{}, nil)
				svc, toss := flakyService(accounts...)
				toss.takes = onScreen.max - time.Millisecond
				got := walkOn(t, svc, toss, len(accounts), TxFilter{}, nil)
				if got.failed != 0 || len(got.first.FailedBrokers) != 0 || !slices.Equal(got.codes, want.codes) {
					t.Fatalf("%d requests failed, lines = %v\nwant %v", got.failed, got.codes, want.codes)
				}
			})
		})
	}

	/* from a cursor the accounts are read together, and the whole time still holds */
	synctest.Test(t, func(t *testing.T) {
		svc, toss := flakyService(fiveAccounts...)
		toss.takes = onScreen.max - time.Millisecond
		start := time.Now()
		list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, secondPages())
		if took := time.Since(start); err != nil || len(list.Transactions) == 0 || took > txListMax || toss.peak.Load() != 5 {
			t.Fatalf("%d lines, %v after %s, %d reads at once", len(list.Transactions), err, took, toss.peak.Load())
		}
	})
}

func TestTheOrderOfAnswersDoesNotShowOnLaterPages(t *testing.T) {
	captureLog(t)
	rnd := rand.New(rand.NewPCG(7, 60))
	synctest.Test(t, func(t *testing.T) {
		svc, _ := flakyService(fiveAccounts...)
		want, codes := onward(t, svc, "")
		once := slices.Clone(codes)
		slices.Sort(once)
		if once = slices.Compact(once); len(want) < 3 || len(codes) != 60+35+24+18+12 || len(once) != len(codes) {
			t.Fatalf("%d pages, %d lines, %d of them different", len(want), len(codes), len(once))
		}
		for range 40 {
			svc, toss := flakyService(fiveAccounts...)
			toss.slow = func(string, string) time.Duration { return time.Duration(1+rnd.IntN(4000)) * time.Millisecond }
			if got, _ := onward(t, svc, ""); !slices.Equal(got, want) {
				t.Fatalf("pages = %v\nwant %v", got, want)
			}
		}
	})
}

func TestAFailedFirstReadOfALaterPageCanBeAskedAgain(t *testing.T) {
	captureLog(t)
	refused := &broker.APIError{Broker: broker.Toss, Kind: broker.FailResponse, Status: http.StatusBadRequest}
	auth, limited, down := flakyFailures["auth"], flakyFailures["limited"], flakyFailures["unavailable"]
	rnd := rand.New(rand.NewPCG(7, 61))
	for name, c := range map[string]struct {
		fails map[string]*broker.APIError
		/* nil for ErrTxCursor */
		want *broker.APIError
	}{
		"one":                            {fails: map[string]*broker.APIError{"d": limited}, want: limited},
		"several":                        {fails: map[string]*broker.APIError{"b": auth, "c": limited, "e": down}, want: auth},
		"all":                            {fails: map[string]*broker.APIError{"a": down, "b": auth, "c": auth, "d": limited, "e": auth}, want: down},
		"refused cursor":                 {fails: map[string]*broker.APIError{"c": refused}},
		"refused cursor behind failures": {fails: map[string]*broker.APIError{"a": down, "b": auth, "e": refused}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				healthy, _ := flakyService(fiveAccounts...)
				want, _ := onward(t, healthy, secondPages())
				svc, toss := flakyService(fiveAccounts...)
				for range 20 {
					takes := map[string]time.Duration{}
					for i, at := range rnd.Perm(len(fiveAccounts)) {
						takes["test-key-"+fiveAccounts[i]] = time.Duration(at+1) * time.Second
					}
					toss.slow = func(appKey, _ string) time.Duration { return takes[appKey] }
					toss.fail = func(appKey, _ string) error {
						if f := c.fails[strings.TrimPrefix(appKey, "test-key-")]; f != nil {
							return f
						}
						return nil
					}
					asked := len(toss.asked)
					list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, secondPages())
					if len(list.Transactions) != 0 || len(list.FailedBrokers) != 0 || len(toss.asked)-asked != 5 {
						t.Fatalf("%+v, broker asked %d times", list, len(toss.asked)-asked)
					}
					if c.want == nil {
						if err != ErrTxCursor {
							t.Fatalf("%v: %v, want ErrTxCursor", takes, err)
						}
						continue
					}
					var got, first *response.Error
					if !errors.As(err, &got) || !errors.As(errTxBroker(c.want), &first) ||
						got.Status != first.Status || got.Code != first.Code || got.Detail != first.Detail {
						t.Fatalf("%v: %v, want %v", takes, err, first)
					}
				}
				toss.slow, toss.fail = nil, nil
				if got, _ := onward(t, svc, secondPages()); !slices.Equal(got, want) {
					t.Fatalf("asked again: %v\nwant %v", got, want)
				}
			})
		})
	}
}

func TestALaterPageThatIsEndedStopsEveryRead(t *testing.T) {
	for _, bare := range []bool{false, true} {
		logs := captureLog(t)
		/* synctest.Test does not end while a goroutine of the list is left */
		synctest.Test(t, func(t *testing.T) {
			svc, toss := flakyService(fiveAccounts...)
			toss.takes, toss.bare = silent, bare
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(3*time.Second, cancel)
			start := time.Now()
			list, err := svc.Transactions(ctx, "u1", TxFilter{}, secondPages())
			if took := time.Since(start); !errors.Is(err, context.Canceled) || took != 3*time.Second || len(list.Transactions) != 0 {
				t.Fatalf("%+v %v after %s", list, err, took)
			}
			if toss.running.Load() != 0 || len(toss.asked) != 5 || strings.Contains(logs.String(), "실패") {
				t.Fatalf("%d reads left, %d asked, log %s", toss.running.Load(), len(toss.asked), logs)
			}
		})
	}
}

/* sparse is n pages under the cursors "", "1", "2" and on, all without a line but every fifth */
func sparse(account string, n int) map[string]broker.TxPage {
	pages := map[string]broker.TxPage{}
	for i := range n {
		var page broker.TxPage
		if i%5 == 4 {
			date := time.Date(2026, 12, 20-i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
			page.Items = append(page.Items, line(fmt.Sprintf("%s-%03d", account, i), date, false))
		}
		if i+1 < n {
			page.Next = fmt.Sprint(i + 1)
		}
		cursor := ""
		if i > 0 {
			cursor = fmt.Sprint(i)
		}
		pages[cursor] = page
	}
	return pages
}

/* spotsOf is where a page goes on, by key */
func spotsOf(t *testing.T, list TxList) map[string]txSpot {
	t.Helper()
	if !list.HasNext || list.NextCursor == nil {
		t.Fatalf("no next page: %+v", list)
	}
	c, err := decodeCursor(*list.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]txSpot{}
	for _, sp := range c.Spots {
		out[sp.Key] = sp
	}
	return out
}

func TestSlowPagesWithoutLinesAreGotThrough(t *testing.T) {
	captureLog(t)
	for _, takes := range []time.Duration{7 * time.Second, 9 * time.Second} {
		t.Run(takes.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				svc, toss := flakyService("a")
				toss.pages["test-key-a"], toss.takes = sparse("a", 15), takes
				var codes []string
				cursor, at, empty := "", 0, 0
				for {
					start := time.Now()
					list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, cursor)
					if took := time.Since(start); err != nil || took > txListMax || list.Transactions == nil || len(list.FailedBrokers) != 0 {
						t.Fatalf("from page %d: %+v %v after %s", at, list, err, took)
					}
					for _, x := range list.Transactions {
						codes = append(codes, x.StockCode)
					}
					if len(list.Transactions) == 0 {
						empty++
					}
					if !list.HasNext {
						break
					}
					to := 0
					if _, err := fmt.Sscan(spotsOf(t, list)["ka"].Cursor, &to); err != nil || to <= at {
						t.Fatalf("from page %d to %d: %v", at, to, err)
					}
					cursor, at = *list.NextCursor, to
				}
				if got := strings.Join(codes, " "); got != "a-004 a-009 a-014" || empty == 0 {
					t.Fatalf("lines = %s, %d pages without any", got, empty)
				}
			})
		})
	}
}

/* Wherever the broker stops answering there is one page without lines at most, then INV023. */
func TestABrokerThatStaysDownIsAnErrorAfterOneEmptyPage(t *testing.T) {
	captureLog(t)
	empties := 0
	for downFrom := 1; downFrom <= 15; downFrom++ {
		synctest.Test(t, func(t *testing.T) {
			svc, toss := flakyService("a")
			toss.pages["test-key-a"], toss.takes = sparse("a", 15), 7*time.Second
			downNow := false
			toss.fail = func(string, string) error {
				if len(toss.asked) >= downFrom {
					downNow = true
					return flakyFailures["unavailable"]
				}
				return nil
			}
			var codes []string
			cursor, empty, failed := "", 0, 0
			for failed < 3 {
				list, err := svc.Transactions(context.Background(), "u1", TxFilter{}, cursor)
				if err != nil {
					if !unavailable(err) {
						t.Fatal(err)
					}
					failed++
					continue
				}
				if failed > 0 {
					t.Fatalf("down from read %d: a page after an error: %+v", downFrom, list)
				}
				for _, x := range list.Transactions {
					codes = append(codes, x.StockCode)
				}
				if downNow && len(list.Transactions) == 0 {
					empty++
				}
				spotsOf(t, list)
				cursor = *list.NextCursor
			}
			if empty > 1 {
				t.Fatalf("down from read %d: %d pages without lines", downFrom, empty)
			}
			empties += empty
			toss.fail = nil
			_, rest := onward(t, svc, cursor)
			if got := strings.Join(append(codes, rest...), " "); got != "a-004 a-009 a-014" {
				t.Fatalf("down from read %d: lines = %s", downFrom, got)
			}
		})
	}
	if empties == 0 {
		t.Fatal("no page came without lines")
	}
}

/* One account of three has only pages without lines for long: nothing is lost, no request fails. */
func TestOneAccountWithoutLinesDoesNotStopTheOthers(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		service := func() (*Service, *flakyClient) {
			svc, toss := flakyService("a", "b", "c")
			toss.pages["test-key-c"] = sparse("c", 15)
			return svc, toss
		}
		healthy, all := service()
		want := walkOn(t, healthy, all, 3, TxFilter{}, nil)
		svc, toss := service()
		toss.takes = 9 * time.Second
		got := walkOn(t, svc, toss, 3, TxFilter{}, nil)
		if got.failed != 0 || len(got.codes) != 60+35+3 || !slices.Equal(got.codes, want.codes) {
			t.Fatalf("%d requests failed, lines = %v\nwant %v", got.failed, got.codes, want.codes)
		}
	})
}

func TestAPageWithoutLinesSaysWhereItCame(t *testing.T) {
	captureLog(t)
	ctx := context.Background()

	/* a is read to its end, then b fails further down, before a line could be picked */
	svc, toss := flakyService("a", "b", "c")
	toss.pages["test-key-a"] = map[string]broker.TxPage{"": {}}
	toss.pages["test-key-b"] = sparse("b", 5)
	down := true
	toss.fail = func(appKey, cursor string) error {
		if down && appKey == "test-key-b" && cursor == "1" {
			return flakyFailures["limited"]
		}
		return nil
	}
	list, err := svc.Transactions(ctx, "u1", TxFilter{}, "")
	if err != nil || len(list.Transactions) != 0 || len(list.FailedBrokers) != 0 {
		t.Fatalf("%+v %v", list, err)
	}
	if spots := spotsOf(t, list); len(spots) != 2 || spots["kb"].Cursor != "1" || spots["kc"] != (txSpot{Key: "kc"}) {
		t.Fatalf("goes on at %+v", spots)
	}
	if _, err := svc.Transactions(ctx, "u1", TxFilter{}, *list.NextCursor); !isTxBroker(err) {
		t.Fatalf("still failing: %v", err)
	}
	down = false
	if _, codes := onward(t, svc, *list.NextCursor); len(codes) != 24+1 {
		t.Fatalf("lines = %v", codes)
	}

	/* it names the account the list goes without */
	svc, toss = flakyService("b", "c")
	toss.pages["test-key-b"] = sparse("b", 5)
	toss.fail = func(appKey, cursor string) error {
		if appKey == "test-key-c" || cursor == "1" {
			return flakyFailures["limited"]
		}
		return nil
	}
	list, err = svc.Transactions(ctx, "u1", TxFilter{}, "")
	if err != nil || len(list.Transactions) != 0 || failedIDs(list) != "kc" || len(spotsOf(t, list)) != 1 {
		t.Fatalf("%+v %v", list, err)
	}

	/* a cursor Toss refuses is INV021 all the same */
	svc, toss = flakyService("b")
	toss.pages["test-key-b"] = map[string]broker.TxPage{"": {Next: "gone"}}
	if list, err := svc.Transactions(ctx, "u1", TxFilter{}, ""); err != ErrTxCursor {
		t.Fatalf("refused cursor: %+v %v", list, err)
	}
}
