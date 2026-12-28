package market

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestReadTellsWhenThePriceWasAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		keys, toss := &userKeys{}, &priceBook{prices: map[string]string{"000001": "1500"}, takes: time.Second}
		keys.set("u1", tossKey("k1"))
		p := NewPrices(keys, toss)
		read := func(when string, want time.Time) {
			t.Helper()
			got := p.Read(context.Background(), "u1", won("000001", "GONE"))
			if len(got) != 1 || !got["000001"].At.Equal(want) || got["000001"].Price.String() != "1500" {
				t.Fatalf("%s: %+v, want the price of %s", when, got, want)
			}
		}
		start := time.Now()
		read("asked", start)
		time.Sleep(2 * time.Second)
		read("from the cache", start)
		time.Sleep(pricesFor)
		read("asked again", time.Now())
	})
}
