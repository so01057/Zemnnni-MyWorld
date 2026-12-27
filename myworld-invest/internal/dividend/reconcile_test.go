package dividend

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

/* book is alice's dividends as a made-up Toss lists them from one reading to the next */
type book struct {
	t     *testing.T
	svc   *Service
	store *memStore
	toss  *fakeToss
}

/* The clock of synctest starts on Saturday 2000-01-01, 09:00 KST: the next Sunday 07:30 is a day away. */
func withBook(t *testing.T, test func(b *book)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		svc, store, toss := setup()
		test(&book{t, svc, store, toss})
	})
}

/* read has Toss list these lines and collects two hours after the time before */
func (b *book) read(lines ...broker.Transaction) {
	b.t.Helper()
	time.Sleep(2 * time.Hour)
	b.collect(lines...)
}

/* readAt is read at a time of January 2000 in KST, "02 07:30" for the first Sunday's daily one */
func (b *book) readAt(when string, lines ...broker.Transaction) {
	b.t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04", "2000-01-"+when, kst)
	if err != nil {
		b.t.Fatal(err)
	}
	time.Sleep(time.Until(at))
	calls := len(b.toss.queries())
	b.collect(lines...)
	if len(b.toss.queries()) == calls {
		b.t.Fatalf("%s: nothing was read", when)
	}
}

/* collect has Toss list these lines and opens the screen now */
func (b *book) collect(lines ...broker.Transaction) {
	b.t.Helper()
	b.toss.mu.Lock()
	b.toss.lines["a"] = lines
	b.toss.mu.Unlock()
	if _, err := b.svc.List(context.Background(), alice, "", ""); err != nil {
		b.t.Fatal(err)
	}
}

/* nextDay is read a day after the time before */
func (b *book) nextDay(lines ...broker.Transaction) {
	b.t.Helper()
	time.Sleep(22 * time.Hour)
	b.read(lines...)
}

/* from compares the first day the last reading asked for, "" for the whole history */
func (b *book) from(when, want string) {
	b.t.Helper()
	queries := b.toss.queries()
	if got := queries[len(queries)-1].From; got != want {
		b.t.Errorf("%s: read from %q, want %q", when, got, want)
	}
}

/* sunday sleeps until the next weekly reading is due */
func (b *book) sunday() {
	time.Sleep(time.Until(LastWeekly(time.Now()).AddDate(0, 0, 7)))
}

/* want compares the net won of 1999 and the list, as "net day" lines with "x" for a cancelled one */
func (b *book) want(when, net string, list ...string) {
	b.t.Helper()
	ctx := context.Background()
	sum, err := b.svc.Summary(ctx, alice, 1999)
	if err != nil {
		b.t.Fatal(err)
	}
	if got := sum.Total.NetKrw.String(); got != net {
		b.t.Errorf("%s: the year adds up to %s, want %s", when, got, net)
	}
	out, err := b.svc.List(ctx, alice, "", "")
	if err != nil {
		b.t.Fatal(err)
	}
	var got []string
	for _, d := range out.Dividends {
		s := d.NetAmount.String() + " " + d.PayDate[5:]
		if d.Cancelled {
			s += " x"
		}
		got = append(got, s)
	}
	if strings.Join(got, ", ") != strings.Join(list, ", ") {
		b.t.Errorf("%s: listed %q, want %q", when, got, list)
	}
}

func won(day, net string) broker.Transaction {
	return paid("000001", "1999-"+day, "KRW", net, "0", net)
}

func cancelOf(day, net string) broker.Transaction {
	x := won(day, net)
	x.Cancelled = true
	return x
}

func at(x broker.Transaction, clock string) broker.Transaction {
	x.TransactionTime = x.SettlementDate + "T" + clock + "+09:00"
	return x
}

func TestAnAmendedLineTakesThePlaceOfTheOldOne(t *testing.T) {
	withBook(t, func(b *book) {
		other := won("12-28", "7")
		b.read(won("12-30", "100"), other)
		b.want("first", "107", "100 12-30", "7 12-28")
		b.read(won("12-30", "90"), other)
		b.want("another amount", "97", "90 12-30", "7 12-28")
		b.read(at(won("12-30", "90"), "10:00:00"), other)
		b.want("another time", "97", "90 12-30", "7 12-28")
		/* Toss takes the change back: the first line is the one that counts again */
		b.read(won("12-30", "100"), other)
		b.want("back to the first", "107", "100 12-30", "7 12-28")
	})
}

func TestTwoRealDividendsOfADayBothCount(t *testing.T) {
	withBook(t, func(b *book) {
		one, two := won("12-30", "100"), won("12-30", "40")
		b.read(one)
		/* the old line still comes, so the new one is another dividend */
		b.read(two, one)
		b.want("both", "140", "40 12-30", "100 12-30")
		/* the one left is not new: it does not stand in for the one Toss left out */
		b.read(two)
		b.want("one left out once", "140", "40 12-30", "100 12-30")
		b.read(two, one)
		b.want("both again", "140", "40 12-30", "100 12-30")
	})
}

func TestALineIsGoneOnlyWhenItIsMissingTwice(t *testing.T) {
	withBook(t, func(b *book) {
		a, c := won("12-30", "100"), won("12-28", "7")
		b.read(a, c)
		for range 2 {
			b.read(c)
			b.want("missing once", "107", "100 12-30", "7 12-28")
			b.read(a, c)
			b.want("back", "107", "100 12-30", "7 12-28")
		}
		b.read(c)
		b.nextDay(c)
		b.want("missing twice", "7", "7 12-28")
		b.read(a, c)
		b.want("back after it was gone", "107", "100 12-30", "7 12-28")
		if len(b.store.rows) != 2 {
			b.t.Errorf("%d rows: no row is deleted or stored twice", len(b.store.rows))
		}
	})
}

/*
twoKeys is alice's book with a second key that opens the same account. Its clock stands still
until a test sets it; it starts on a Sunday at 07:30 KST, when everything is read from the start.
*/
func twoKeys(t *testing.T) (b *book, clock *time.Time) {
	t.Helper()
	at := time.Date(2000, 1, 2, 7, 30, 0, 0, kst)
	svc, store, toss := setup()
	svc.now = func() time.Time { return at }
	store.now = svc.now
	store.keys = append(store.keys, broker.Key{ID: "key-a2", UserID: alice, BrokerCode: broker.Toss, AppKey: "a", AppSecret: "s"})
	return &book{t, svc, store, toss}, &at
}

/* round has every key read the whole history now, as if it had just been registered */
func (b *book) round(lines ...broker.Transaction) {
	b.t.Helper()
	b.toss.lines["a"] = lines
	b.store.syncs, b.store.wholes = map[string]time.Time{}, map[string]time.Time{}
	saves := b.store.saves
	b.svc.CollectAll(context.Background())
	if n := b.store.saves - saves; n != 3 {
		b.t.Fatalf("%d collections stored, want two of alice and one of bob", n)
	}
}

func TestALineLeftOutForAMomentStaysThoughTwoKeysReadIt(t *testing.T) {
	recent, old, other := won("12-30", "100"), won("06-01", "40"), won("12-28", "7")
	all := []string{"100 12-30", "7 12-28", "40 06-01"}
	t.Run("gone twenty hours after it was first missing", func(t *testing.T) {
		b, clock := twoKeys(t)
		b.round(recent, other, old)
		b.want("first", "147", all...)
		*clock = clock.AddDate(0, 0, 7)
		b.round(other)
		b.want("both keys came without them", "147", all...)
		*clock = clock.Add(20*time.Hour - time.Second)
		b.round(other)
		b.want("registered again within the twenty hours", "147", all...)
		/* the reading before did not start the twenty hours anew */
		*clock = clock.Add(time.Second)
		b.round(other)
		b.want("twenty hours after", "7", "7 12-28")
		b.round(recent, other, old)
		b.want("back after they were gone", "147", all...)
	})
	t.Run("back in between", func(t *testing.T) {
		b, clock := twoKeys(t)
		b.round(recent, other, old)
		*clock = clock.Add(2 * time.Hour)
		b.round(other)
		*clock = clock.Add(10 * time.Hour)
		b.round(recent, other, old)
		b.want("back", "147", all...)
		/* missing anew: the twenty hours are counted from here */
		*clock = clock.Add(11 * time.Hour)
		b.round(other)
		b.want("missing anew", "147", all...)
		*clock = clock.Add(20*time.Hour - time.Minute)
		b.round(other)
		b.want("not yet twenty hours", "147", all...)
	})
	t.Run("an amended line goes at once", func(t *testing.T) {
		b, clock := twoKeys(t)
		b.round(recent, other, old)
		*clock = clock.Add(2 * time.Hour)
		b.round(won("12-30", "90"), other, old)
		b.want("amended", "137", "90 12-30", "7 12-28", "40 06-01")
	})
}

func TestALineLeftOutForAMomentStaysThoughTwoServersReadAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		recent, old, other := won("12-30", "100"), won("06-01", "40"), won("12-28", "7")
		b, clock := twoKeys(t)
		b.round(recent, other, old)
		second := NewService(b.store, b.store, b.toss)
		second.now = b.svc.now
		/* both servers have their first page asked for before either gets it */
		both := func() {
			t.Helper()
			b.toss.lines["a"] = []broker.Transaction{other}
			b.store.syncs, b.store.wholes = map[string]time.Time{}, map[string]time.Time{}
			b.toss.hold = make(chan struct{})
			saves := b.store.saves
			var wg sync.WaitGroup
			for _, svc := range []*Service{b.svc, second} {
				wg.Go(func() { svc.CollectAll(context.Background()) })
			}
			synctest.Wait()
			close(b.toss.hold)
			wg.Wait()
			b.toss.hold = nil
			if n := b.store.saves - saves; n < 4 {
				t.Fatalf("%d collections stored, want alice's two keys by both servers", n)
			}
		}
		*clock = clock.Add(2 * time.Hour)
		both()
		b.want("missing from four readings at once", "147", "100 12-30", "7 12-28", "40 06-01")
		*clock = clock.Add(20 * time.Hour)
		both()
		b.want("twenty hours after", "7", "7 12-28")
	})
}

func TestAReadingThatDoesNotEndTakesNothingAway(t *testing.T) {
	withBook(t, func(b *book) {
		a, c := won("12-30", "100"), won("12-28", "7")
		b.read(a, c)
		b.toss.loop = true
		for range 3 {
			b.nextDay()
		}
		b.want("a cursor that goes in circles", "107", "100 12-30", "7 12-28")
		b.toss.loop, b.toss.fail = false, &broker.APIError{Kind: broker.FailUnavailable}
		for range 3 {
			b.nextDay()
		}
		b.want("an error", "107", "100 12-30", "7 12-28")
		/* a new line an unfinished reading brought still takes the place of the old one later */
		b.toss.loop, b.toss.fail = true, nil
		b.read(won("12-30", "90"), c)
		b.toss.loop = false
		b.read(won("12-30", "90"), c)
		b.want("the end was read again", "97", "90 12-30", "7 12-28")
	})
}

func TestTheFirstDayOfAReadingIsNotCompared(t *testing.T) {
	withBook(t, func(b *book) {
		/* read on 2000-01-01, so later ones start at 1999-12-25 */
		edge, inside := won("12-25", "100"), won("12-26", "40")
		b.read(edge, inside)
		b.read()
		/* a line is missing, so this one is from the start: the first that can miss the edge */
		b.nextDay()
		b.want("missing twice", "100", "100 12-25")
	})
}

func TestACancellationTakesTheDividendItUndoes(t *testing.T) {
	t.Run("not another one of the same amount", func(t *testing.T) {
		withBook(t, func(b *book) {
			spring, fall := won("03-15", "100"), won("09-15", "100")
			b.read(fall, spring)
			calls := len(b.toss.queries())
			/* both are older than a later reading goes back; the older one is cancelled */
			gone := cancelOf("12-31", "100")
			b.read(gone, fall)
			b.want("cancelled", "100", "100 12-31 x", "100 09-15", "100 03-15 x")
			if q := b.toss.queries()[calls:]; len(q) != 2 || q[0].From == "" || q[1].From != "" {
				b.t.Errorf("a new cancellation has everything read: %+v", q)
			}
			calls = len(b.toss.queries())
			b.read(gone, fall)
			b.want("read again", "100", "100 12-31 x", "100 09-15", "100 03-15 x")
			if q := b.toss.queries()[calls:]; len(q) != 1 {
				b.t.Errorf("a cancellation that is known reads everything again: %+v", q)
			}
			/* a known cancellation takes no other dividend, though Toss leaves one out */
			b.sunday()
			b.read(gone)
			b.want("the other one left out once", "100", "100 12-31 x", "100 09-15", "100 03-15 x")
		})
	})
	t.Run("with a new line for the same day", func(t *testing.T) {
		withBook(t, func(b *book) {
			b.read(won("12-30", "100"))
			b.read(won("12-30", "90"), cancelOf("12-30", "100"))
			for range 3 {
				b.want("cancelled and paid anew", "90", "100 12-30 x", "90 12-30", "100 12-30 x")
				b.read(won("12-30", "90"), cancelOf("12-30", "100"))
			}
		})
	})
	t.Run("beside one that was amended", func(t *testing.T) {
		withBook(t, func(b *book) {
			b.read(won("12-30", "100"), won("12-29", "100"))
			/* the newer one got another time, so the cancellation is of the older one */
			b.read(cancelOf("12-31", "100"), at(won("12-30", "100"), "10:00:00"))
			b.want("one amended, one cancelled", "100", "100 12-31 x", "100 12-30", "100 12-29 x")
		})
	})
	t.Run("that is taken back", func(t *testing.T) {
		withBook(t, func(b *book) {
			b.read(won("12-30", "100"))
			b.read(cancelOf("12-31", "100"))
			b.want("cancelled", "0", "100 12-31 x", "100 12-30 x")
			b.read(won("12-30", "100"))
			b.want("counts again", "100", "100 12-31 x", "100 12-30")
		})
	})
	t.Run("in a reading that does not end", func(t *testing.T) {
		withBook(t, func(b *book) {
			b.read(won("12-30", "100"))
			b.toss.loop = true
			b.read(cancelOf("12-31", "100"))
			b.want("not judged", "100", "100 12-30")
			b.toss.loop = false
			b.read(cancelOf("12-31", "100"))
			b.want("read to the end", "0", "100 12-31 x", "100 12-30 x")
		})
	})
}

func TestTheSundayReadingFillsInWhatIsMissing(t *testing.T) {
	withBook(t, func(b *book) {
		ctx := context.Background()
		old, late := won("06-01", "100"), won("05-01", "40")
		b.read(old)
		/* Toss lists a line of long ago only now */
		b.read(old, late)
		b.want("a line from before the week", "100", "100 06-01")
		b.sunday()
		b.svc.CollectAll(ctx)
		queries := b.toss.queries()
		if last := queries[len(queries)-2]; last.From != "" {
			b.t.Errorf("the Sunday reading starts at %q", last.From)
		}
		b.want("after Sunday", "140", "100 06-01", "40 05-01")
		b.read(old, late)
		queries = b.toss.queries()
		if last := queries[len(queries)-1]; last.From != "1999-12-26" {
			b.t.Errorf("after the Sunday reading the next one starts at %q", last.From)
		}
	})
}

/* leftOut runs test with a line from long ago and one of the last week, and what is listed with it */
func leftOut(t *testing.T, test func(b *book, line, other broker.Transaction, all []string)) {
	t.Helper()
	other := won("12-28", "7")
	t.Run("from long ago", func(t *testing.T) {
		withBook(t, func(b *book) { test(b, won("06-01", "100"), other, []string{"7 12-28", "100 06-01"}) })
	})
	t.Run("of the last week", func(t *testing.T) {
		withBook(t, func(b *book) { test(b, won("12-30", "100"), other, []string{"100 12-30", "7 12-28"}) })
	})
}

func TestTheReadingsOfOneDayCountALineMissingOnce(t *testing.T) {
	/* the daily reading of Sunday and the screens opened after it all come without the line */
	sunday := func(b *book, line, other broker.Transaction, all []string) {
		b.t.Helper()
		b.readAt("01 10:00", other, line)
		for _, when := range []string{"02 07:30", "02 09:00", "02 10:30", "02 12:00"} {
			b.readAt(when, other)
			b.want(when, "107", all...)
		}
	}
	t.Run("listed again that day", func(t *testing.T) {
		leftOut(t, func(b *book, line, other broker.Transaction, all []string) {
			sunday(b, line, other, all)
			b.readAt("02 14:00", other, line)
			b.want("back", "107", all...)
			/* a day after it was first missing, but it was back in between */
			b.readAt("03 07:30", other)
			b.want("missing anew", "107", all...)
		})
	})
	t.Run("missing the next day too", func(t *testing.T) {
		leftOut(t, func(b *book, line, other broker.Transaction, all []string) {
			sunday(b, line, other, all)
			b.readAt("03 07:30", other)
			b.want("gone", "7", "7 12-28")
		})
	})
}

func TestALineFirstMissingInTheAfternoonStaysTheNextMorning(t *testing.T) {
	leftOut(t, func(b *book, line, other broker.Transaction, all []string) {
		b.readAt("01 10:00", other, line)
		/* the daily reading of Sunday did not run, so this one is from the start */
		b.readAt("02 14:00", other)
		b.from("Sunday afternoon", "")
		b.want("first missing", "107", all...)
		b.readAt("03 07:30", other)
		b.want("the next morning", "107", all...)
		b.readAt("04 07:30", other)
		b.want("the morning after", "7", "7 12-28")
	})
}

func TestAWeekdayReadFromTheStartCountsALineMissingOnce(t *testing.T) {
	withBook(t, func(b *book) {
		other, old, gone := won("12-28", "7"), won("06-01", "100"), won("05-01", "40")
		b.readAt("01 10:00", other, old, gone)
		for _, when := range []string{"02 07:30", "03 07:30", "04 07:30"} {
			b.readAt(when, other, old)
		}
		b.want("another line is gone", "107", "7 12-28", "100 06-01")
		for _, when := range []string{"05 07:30", "05 09:00", "05 12:30", "05 20:00"} {
			b.readAt(when, other)
			b.from(when, "")
			b.want(when, "107", "7 12-28", "100 06-01")
		}
		b.readAt("06 07:30", other, old)
		b.want("back on Thursday", "107", "7 12-28", "100 06-01")
	})
}

func TestAnOldLineLeftOutOnASundayIsBackOnMonday(t *testing.T) {
	withBook(t, func(b *book) {
		other, old := won("12-28", "7"), won("06-01", "100")
		b.read(other, old)
		b.sunday()
		b.read(other)
		b.want("left out on Sunday", "107", "7 12-28", "100 06-01")
		b.nextDay(other, old)
		b.from("Monday", "")
		b.want("back on Monday", "107", "7 12-28", "100 06-01")
		/* nothing is missing any more */
		b.nextDay(other, old)
		b.from("Tuesday", "1999-12-27")
	})
}

func TestAnOldLineThatWasGoneIsBackDaysLater(t *testing.T) {
	withBook(t, func(b *book) {
		other, old := won("12-28", "7"), won("06-01", "100")
		b.read(other, old)
		b.sunday()
		b.read(other)
		b.nextDay(other)
		b.want("missing twice", "7", "7 12-28")
		for range 2 {
			b.nextDay(other)
			b.from("while it is gone", "")
		}
		b.nextDay(other, old)
		b.want("back on Thursday", "107", "7 12-28", "100 06-01")
		b.nextDay(other, old)
		b.from("Friday", "1999-12-30")
	})
}

func TestAnOldLineWithAnotherPayDateCountsTwiceForADay(t *testing.T) {
	withBook(t, func(b *book) {
		other, moved := won("12-28", "7"), won("06-02", "100")
		b.read(other, won("06-01", "100"))
		b.sunday()
		b.read(other, moved)
		b.want("moved on Sunday", "207", "7 12-28", "100 06-02", "100 06-01")
		b.nextDay(other, moved)
		b.want("on Monday", "107", "7 12-28", "100 06-02")
	})
}

func TestALineGoneForTwoWeeksIsLookedForOnSundaysOnly(t *testing.T) {
	withBook(t, func(b *book) {
		other, gone := won("12-28", "7"), won("12-30", "100")
		b.read(gone, other)
		b.sunday()
		b.read(gone, other)
		b.nextDay(other)
		b.from("the Monday it is first missing", "1999-12-26")
		for range missedDays {
			b.nextDay(other)
			b.from("within the two weeks", "")
		}
		b.want("gone", "7", "7 12-28")
		b.nextDay(gone, other)
		b.from("after them", "2000-01-10")
		b.want("not seen", "7", "7 12-28")
		b.sunday()
		b.read(gone, other)
		b.from("Sunday", "")
		b.want("back on Sunday", "107", "100 12-30", "7 12-28")
	})
}

func TestALineMissingInOneAccountHasOnlyThatOneReadWhole(t *testing.T) {
	withBook(t, func(b *book) {
		b.store.keys = append(b.store.keys, broker.Key{ID: "key-c", UserID: alice, BrokerCode: broker.Toss, AppKey: "c", AppSecret: "s"})
		b.toss.lines["c"] = []broker.Transaction{won("05-01", "40")}
		other, old := won("12-28", "7"), won("06-01", "100")
		b.read(other, old)
		b.sunday()
		b.read(other)
		b.want("left out in one", "147", "7 12-28", "100 06-01", "40 05-01")
		for _, day := range []string{"1999-12-26", "1999-12-27"} {
			calls := len(b.toss.queries())
			b.nextDay(other)
			if q := b.toss.queries()[calls:]; len(q) != 2 || q[0].From != "" || q[1].From != day {
				b.t.Errorf("want the first account read whole and the second from %s: %+v", day, q)
			}
			b.want("gone in one", "47", "7 12-28", "40 05-01")
		}
	})
}

func TestTwoAccountsLeaveEachOtherAlone(t *testing.T) {
	withBook(t, func(b *book) {
		b.store.keys = append(b.store.keys, broker.Key{ID: "key-c", UserID: alice, BrokerCode: broker.Toss, AppKey: "c", AppSecret: "s"})
		b.toss.lines["c"] = []broker.Transaction{won("12-30", "100")}
		b.read(won("12-30", "100"))
		b.want("the same dividend on both", "200", "100 12-30", "100 12-30")
		/* amended on one, and cancelled there later: the other account's stays */
		b.read(won("12-30", "90"))
		b.want("amended on one", "190", "90 12-30", "100 12-30")
		b.read(cancelOf("12-31", "90"))
		b.want("cancelled on one", "100", "90 12-31 x", "90 12-30 x", "100 12-30")
	})
}

func TestLastWeekly(t *testing.T) {
	for now, want := range map[string]string{
		"2026-12-27T07:29:59+09:00": "2026-12-20T07:30:00+09:00",
		"2026-12-27T07:30:00+09:00": "2026-12-27T07:30:00+09:00",
		"2026-12-26T23:00:00Z":      "2026-12-27T07:30:00+09:00",
		"2027-01-02T12:00:00+09:00": "2026-12-27T07:30:00+09:00",
	} {
		at, _ := time.Parse(time.RFC3339, now)
		if got := LastWeekly(at).Format(time.RFC3339); got != want {
			t.Errorf("at %s: %s, want %s", now, got, want)
		}
	}
}
