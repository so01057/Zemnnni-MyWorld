package dashboard

import (
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
)

func TestManualPriceReadAtGoesWithItsPrice(t *testing.T) {
	at := time.Date(2026, 1, 5, 9, 0, 0, 123_900_000, time.UTC)
	priced := hand("직접", "000001", broker.KRW, 1, "100", n("150"))
	priced.PriceReadAt = at
	unpriced := hand("직접", "000002", broker.KRW, 1, "100", nil)
	unpriced.PriceReadAt = at
	untold := hand("직접", "000003", broker.KRW, 1, "100", n("150"))
	res := build(t, fakeKeys{}, broker.NewClients(), priced, unpriced, untold)
	if got := position(t, res, "000001").PriceReadAt; got == nil || *got != at.UnixMilli() {
		t.Errorf("priced: %v, want %d", got, at.UnixMilli())
	}
	for _, code := range []string{"000002", "000003"} {
		if got := position(t, res, code).PriceReadAt; got != nil {
			t.Errorf("%s: %d, want null", code, *got)
		}
	}
	if out := string(Event("dashboard", res)); strings.Count(out, `"priceReadAt":null`) != 2 {
		t.Errorf("event = %s", out)
	}
}

func TestBrokerPositionWithoutAPriceHasNoPriceReadAt(t *testing.T) {
	toss := &fakeClient{code: "TOSS", bal: broker.Balance{ReadAt: time.Now(), Positions: []broker.Position{{StockCode: "000001"}}}}
	res := build(t, fakeKeys{key("k1", "TOSS", "토스", true)}, broker.NewClients(toss))
	if got := position(t, res, "000001").PriceReadAt; got != nil {
		t.Errorf("%d, want null", *got)
	}
}
