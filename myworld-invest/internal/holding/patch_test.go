package holding

import (
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

/* What a PATCH body says to write; the store itself is tested on Postgres (internal/app). */
func TestPatchBodySaysWhatToWrite(t *testing.T) {
	read := func(body string) (Change, []string) {
		t.Helper()
		in, err := patchInput(httptest.NewRecorder(), httptest.NewRequest("PATCH", "/x", strings.NewReader(body)))
		if err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		c, wrong := change(in)
		return c, slices.Sorted(maps.Keys(wrong))
	}
	for body, want := range map[string]Sent{
		`{"expectedStockCode":"000001"}`:                                                       {},
		`{"expectedStockCode":"000001","memo":null}`:                                           {Memo: true},
		`{"expectedStockCode":"000001","dividendPerShare":null}`:                               {DividendPerShare: true},
		`{"expectedStockCode":" 000001 ","stockCode":"000001"}`:                                {StockCode: true},
		`{"expectedStockCode":"000001","quantity":"3","avgPrice":1,"accountLabel":"가"}`:        {Quantity: true, AvgPrice: true, AccountLabel: true},
		`{"expectedStockCode":"000001","stockCode":"TESTA","quantity":3,"avgPrice":1}`:         {StockCode: true, Quantity: true, AvgPrice: true, DividendPerShare: true},
		`{"expectedStockCode":"000001","dividendPerShare":0,"dividendOnlyIfEmpty":true,"x":1}`: {DividendPerShare: true},
	} {
		c, wrong := read(body)
		if len(wrong) != 0 || c.Sent != want || c.ExpectedStockCode != "000001" {
			t.Errorf("%s = %+v for %q, wrong %v", body, c.Sent, c.ExpectedStockCode, wrong)
		}
	}
	for body, want := range map[string]string{
		`{}`:                                    "expectedStockCode",
		`{"expectedStockCode":null,"memo":"x"}`: "expectedStockCode",
		`{"expectedStockCode":"000001","stockCode":"TESTA"}`:                                 "avgPrice quantity",
		`{"expectedStockCode":"000001","stockCode":null}`:                                    "stockCode",
		`{"expectedStockCode":"000001","accountLabel":null,"quantity":null,"avgPrice":null}`: "accountLabel avgPrice quantity",
		`{"stockCode":"TESTA"}`: "expectedStockCode",
		`{"expectedStockCode":"000001","dividendPerShare":-1,"memo":"` + strings.Repeat("가", 101) + `"}`: "dividendPerShare memo",
	} {
		if _, wrong := read(body); strings.Join(wrong, " ") != want {
			t.Errorf("%s: wrong %v, want %s", body, wrong, want)
		}
	}
	for _, body := range []string{``, `[]`, `{"expectedStockCode":{}}`, `{"expectedStockCode":"000001","quantity":"abc"}`,
		`{"expectedStockCode":"000001","dividendOnlyIfEmpty":[]}`} {
		if _, err := patchInput(httptest.NewRecorder(), httptest.NewRequest("PATCH", "/x", strings.NewReader(body))); err == nil {
			t.Errorf("%s was read", body)
		}
	}
}
