package market

import (
	"context"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

func TestKrMarketState(t *testing.T) {
	kst := time.FixedZone("KST", 9*3600)
	for at, want := range map[time.Time]string{
		time.Date(2026, 12, 12, 10, 0, 0, 0, kst):       "CLOSED",
		time.Date(2026, 12, 11, 8, 59, 59, 0, kst):      "PRE",
		time.Date(2026, 12, 11, 9, 0, 0, 0, kst):        "REGULAR",
		time.Date(2026, 12, 11, 15, 30, 0, 0, kst):      "REGULAR",
		time.Date(2026, 12, 11, 15, 30, 0, 1000, kst):   "POST",
		time.Date(2026, 12, 11, 0, 30, 0, 0, time.UTC):  "REGULAR",
		time.Date(2026, 12, 10, 23, 30, 0, 0, time.UTC): "PRE",
		time.Date(2026, 12, 13, 15, 30, 0, 0, time.UTC): "PRE",
		time.Date(2026, 12, 12, 15, 30, 0, 0, time.UTC): "CLOSED",
	} {
		if got := KrMarketState(at); got != want {
			t.Errorf("%v = %s, want %s", at, got, want)
		}
	}
}

type someKeys struct{ ok, skipped []broker.Key }

func (k someKeys) Decrypted(context.Context, string) ([]broker.Key, []broker.Key, error) {
	return k.ok, k.skipped, nil
}

func TestTossKeyIgnoresKeysThatDidNotDecrypt(t *testing.T) {
	keys := someKeys{ok: []broker.Key{{ID: "k1", BrokerCode: broker.KIS}, {ID: "k2", BrokerCode: broker.Toss, AppKey: "a"}},
		skipped: []broker.Key{{ID: "k0", BrokerCode: broker.Toss}}}
	if got, ok := TossKey(context.Background(), keys, "u1"); !ok || got.ID != "k2" {
		t.Fatalf("toss key = %+v", got)
	}
	if _, ok := TossKey(context.Background(), someKeys{skipped: keys.skipped}, "u1"); ok {
		t.Fatal("a key that did not decrypt must not be used")
	}
}
