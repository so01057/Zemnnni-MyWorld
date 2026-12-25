package order

import (
	"context"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

type fakeKeys map[string]*broker.Key

func (f fakeKeys) Find(_ context.Context, id string) (*broker.Key, error) { return f[id], nil }

func sp(s string) *string { return &s }

func code(err error) string {
	if e, ok := err.(*response.Error); ok {
		return e.Code
	}
	if err != nil {
		return "500"
	}
	return ""
}

func TestPlaceChecksInJavaOrder(t *testing.T) {
	keys := fakeKeys{
		"k1": {ID: "k1", UserID: "u1", BrokerCode: "TOSS", UseYn: "Y"},
		"k2": {ID: "k2", UserID: "u1", BrokerCode: "KIS", UseYn: "N"},
		"k3": {ID: "k3", UserID: "u1", BrokerCode: "KIWOOM", UseYn: "Y"},
	}
	svc := NewService(keys, nil, nil, false)
	ctx := context.Background()
	cases := []struct {
		name string
		user string
		in   Request
		want string
	}{
		{"null key id", "u1", Request{}, "500"},
		{"unknown key", "u1", Request{BrokerKeyID: sp("nope")}, "INV001"},
		{"someone else's key before the inactive check", "u2", Request{BrokerKeyID: sp("k2")}, "COMMON403"},
		{"inactive key before the order checks", "u1", Request{BrokerKeyID: sp("k2")}, "INV002"},
		{"key of a broker that is no longer called", "u1", Request{BrokerKeyID: sp("k3"), OrderType: sp("BUY"), Quantity: 1}, "INV003"},
		{"missing order type", "u1", Request{BrokerKeyID: sp("k1"), Quantity: 1}, "INV004"},
		{"lower-case order type", "u1", Request{BrokerKeyID: sp("k1"), OrderType: sp("buy"), Quantity: 1}, "INV004"},
		{"type checked before quantity", "u1", Request{BrokerKeyID: sp("k1"), OrderType: sp("HOLD")}, "INV004"},
		{"zero quantity", "u1", Request{BrokerKeyID: sp("k1"), OrderType: sp("SELL")}, "INV005"},
	}
	for _, c := range cases {
		if _, err := svc.Place(ctx, c.user, c.in); code(err) != c.want {
			t.Errorf("%s: got %v, want %s", c.name, err, c.want)
		}
	}
}

func TestPlaceMockWhileTradingOff(t *testing.T) {
	svc := NewService(fakeKeys{"k1": {ID: "k1", UserID: "u1", BrokerCode: "TOSS", UseYn: "Y"}}, nil, nil, false)
	out, err := svc.Place(context.Background(), "u1", Request{BrokerKeyID: sp("k1"), StockCode: sp("005930"), OrderType: sp("BUY"), Quantity: 3})
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "MOCK" || out.PriceType != "LIMIT" || out.Price.String() != "0" || out.BrokerCode != "TOSS" ||
		out.OrderID == nil || !strings.HasPrefix(*out.OrderID, "MOCK-TOSS-") ||
		out.Message != "모의 주문 처리됨 (실제 거래 비활성 — invest.trading.enabled=false)" {
		t.Fatalf("mock = %+v", out)
	}
	price, _ := jv.Parse("70000.50")
	out, _ = svc.Place(context.Background(), "u1", Request{BrokerKeyID: sp("k1"), OrderType: sp("SELL"), PriceType: sp("MARKET"), Quantity: 1, Price: &price})
	if out.PriceType != "MARKET" || out.Price.String() != "70000.50" {
		t.Fatalf("given price = %+v", out)
	}
}
