package holding

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

/* Every code and price below is made up. */

func TestPriceKeepsTheTimeItsCallStarted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := &quotes{hold: 2 * time.Second, prices: map[string]string{"000001": "1500", "000002": "2500"}}
		svc := NewService(&memStore{rows: []Row{
			{ID: "h1", UserID: alice, UseYn: "Y", StockCode: "000001"},
			{ID: "h2", UserID: alice, UseYn: "Y", StockCode: "000002"},
			{ID: "h3", UserID: alice, UseYn: "Y", StockCode: "000003"},
		}}, masters{}, q).WithLive(tossOf{prices: map[string]string{"000001": "1999"}, takes: time.Second})
		check := func(when string, toss, shared time.Time) {
			t.Helper()
			list, err := svc.Positions(context.Background(), alice)
			if err != nil || len(list) != 3 {
				t.Fatalf("%s: err %v, %+v", when, err, list)
			}
			for i, want := range []time.Time{toss, shared, {}} {
				if p := list[i]; !p.PriceReadAt.Equal(want) || (p.CurrentPrice == nil) != want.IsZero() {
					t.Errorf("%s: %s = %v read at %s, want %s", when, p.StockCode, p.CurrentPrice, p.PriceReadAt, want)
				}
			}
		}
		/* Toss answers after a second and the shared quotes, asked then, two seconds later */
		start := time.Now()
		check("asked", start, start.Add(time.Second))
		time.Sleep(4 * time.Second)
		check("from the cache", start.Add(7*time.Second), start.Add(time.Second))

		/* a newer price does not come: the last one is as old as it was */
		q.set("000002", "")
		time.Sleep(priceTTL)
		check("not renewed", time.Now(), start.Add(time.Second))
		q.set("000002", "2600")
		time.Sleep(priceTTL)
		again := time.Now()
		check("renewed", again, again.Add(time.Second))
	})
}
