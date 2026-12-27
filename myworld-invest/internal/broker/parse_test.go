package broker

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// The golden file was written by the Java clients' own parse methods (TossInvestClient,
// KisInvestClient, KiwoomInvestClient, called by reflection on the same testdata JSON); see
// testdata/README.md. The Go parsers must print exactly the same values.

func fixture(t *testing.T, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	v, err := jv.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v.(map[string]any)
}

func ps(p *string) string {
	if p == nil {
		return "null"
	}
	return *p
}

func pd(d *jv.Decimal) string {
	if d == nil {
		return "null"
	}
	return d.String()
}

func day(s string) string {
	if s == today().Format(time.DateOnly) {
		return "TODAY"
	}
	return s
}

func writeBalance(b *strings.Builder, label string, x Balance) {
	b.WriteString("BAL " + label)
	for _, d := range []*jv.Decimal{x.TotalEvaluationAmount, x.TotalPurchaseAmount, x.TotalProfitAmount, x.TotalProfitRate,
		x.DomesticEvaluationKrw, x.DomesticPurchaseKrw, x.ForeignEvaluationUsd, x.ForeignEvaluationKrw, x.ForeignPurchaseKrw, x.UsdKrwRate} {
		b.WriteString("|" + pd(d))
	}
	b.WriteString("\n")
	for _, p := range x.Positions {
		b.WriteString(strings.Join([]string{"POS", p.StockCode, ps(p.StockName), ps(p.Market), ps(p.Currency), p.Quantity.String(),
			pd(p.AvgPrice), pd(p.CurrentPrice), pd(p.EvaluationAmount), pd(p.EvaluationAmountKrw), pd(p.ProfitAmount), pd(p.ProfitRate)}, "|") + "\n")
	}
}

func writeTxs(b *strings.Builder, label string, list []Transaction) {
	b.WriteString("TXS " + label + "\n")
	for _, x := range list {
		b.WriteString(strings.Join([]string{"TX", day(x.TradeDate), x.StockCode, ps(x.StockName), x.TradeType, ps(x.Currency),
			strconv.FormatInt(x.Quantity, 10), pd(x.Price), pd(x.Amount), pd(x.Fee)}, "|") + "\n")
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestParsersMatchJavaGolden(t *testing.T) {
	rate, _ := jv.Parse("1380.5")
	rate2, _ := jv.Parse("1333.33")
	var b strings.Builder
	writeBalance(&b, "toss rate=1380.5", must(ParseTossBalance(fixture(t, "toss_holdings.json"), rate)))
	writeBalance(&b, "toss rate=0", must(ParseTossBalance(fixture(t, "toss_holdings.json"), jv.Zero())))
	writeBalance(&b, "toss norate rate=1333.33", must(ParseTossBalance(fixture(t, "toss_holdings_norate.json"), rate2)))
	writeBalance(&b, "kis", must(ParseKISBalance(fixture(t, "kis_balance.json"))))
	writeTxs(&b, "kis", must(ParseKISTransactions(fixture(t, "kis_ccld.json"))))
	writeBalance(&b, "kiwoom", must(ParseKiwoomBalance(fixture(t, "kiwoom_kt00018.json"))))
	writeTxs(&b, "kiwoom", must(ParseKiwoomTransactions(fixture(t, "kiwoom_kt00007.json"))))

	want, err := os.ReadFile(filepath.Join("testdata", "golden_java.txt"))
	if err != nil {
		t.Fatal(err)
	}
	gotLines, wantLines := strings.Split(b.String(), "\n"), strings.Split(strings.ReplaceAll(string(want), "\r\n", "\n"), "\n")
	if len(gotLines) != len(wantLines) {
		t.Fatalf("got %d lines, want %d:\n%s", len(gotLines), len(wantLines), b.String())
	}
	/* on purpose not like Java: without a rate the won amount of a foreign stock is null, not 0 */
	noRate := false
	for i, line := range wantLines {
		if strings.HasPrefix(line, "BAL ") {
			noRate = strings.HasPrefix(line, "BAL toss rate=0|")
		}
		if f := strings.Split(line, "|"); noRate && f[0] == "POS" && f[4] == USD {
			f[9] = "null"
			wantLines[i] = strings.Join(f, "|")
		}
	}
	for i := range wantLines {
		if gotLines[i] != wantLines[i] {
			t.Errorf("line %d\n got: %s\nwant: %s", i+1, gotLines[i], wantLines[i])
		}
	}
}

func TestBadShapesFallBackLikeJava(t *testing.T) {
	/* a ClassCastException in Java's parse was caught by fetchBalance → empty balance */
	if _, err := ParseTossBalance(map[string]any{"result": []any{}}, jv.Zero()); err == nil {
		t.Error("result as a list must fail")
	}
	if _, err := ParseTossBalance(map[string]any{"result": map[string]any{"items": []any{nil}}}, jv.Zero()); err == nil {
		t.Error("a null item must fail")
	}
	b, err := ParseTossBalance(nil, jv.Zero())
	if err != nil || b.TotalEvaluationAmount.String() != "0" || len(b.Positions) != 0 {
		t.Errorf("nil raw = %+v %v", b, err)
	}
	if _, err := ParseKISTransactions(map[string]any{"output1": []any{map[string]any{"ord_dt": "2026-11-03"}}}); err == nil {
		t.Error("an unreadable KIS order date fails the whole list")
	}
	k := kisEmptyBalance()
	if k.DomesticEvaluationKrw != nil || k.TotalEvaluationAmount == nil {
		t.Error("KIS empty balance sets only the totals")
	}
}

// Java: TossInvestClientParsingTest
func TestParseTossInstant(t *testing.T) {
	want := time.Date(2026, 10, 24, 1, 0, 0, 0, time.UTC)
	for _, s := range []string{"2026-10-24T10:00:00+09:00", "2026-10-24T01:00:00Z", "2026-10-24T10:00:00", "2026-10-24T10:00:00.123"} {
		got, ok := ParseTossInstant(s)
		if !ok || !got.Equal(want) {
			t.Errorf("%s = %v %v", s, got, ok)
		}
	}
	for _, s := range []string{"", " ", "어제 오후"} {
		if _, ok := ParseTossInstant(s); ok {
			t.Errorf("%q must not parse", s)
		}
	}
}

func TestClientsAndKeyHelpers(t *testing.T) {
	c := NewClients(NewTossClient("", &Paths{}), NewKISClient(""), NewKiwoomClient(""))
	if got := strings.Join(c.Supported(), ","); got != "KIS,TOSS,KIWOOM" {
		t.Errorf("supported = %s (Java HashMap order is KIS,TOSS,KIWOOM)", got)
	}
	lower := "toss"
	if x, err := c.Get(&lower); err != nil || x.Code() != Toss {
		t.Errorf("get(toss) = %v %v", x, err)
	}
	ebest := "ebest"
	if _, err := c.Get(&ebest); err == nil || !strings.Contains(err.Error(), "지원하지 않는 증권사입니다: ebest") {
		t.Errorf("get(ebest) = %v", err)
	}
	if _, err := c.Get(nil); err == nil {
		t.Error("a null code fails (NullPointerException in Java)")
	}
	for raw, want := range map[string]string{"": "****", "abcd": "****", "abcde": "abcd****", "KapseSDbbq": "Kaps****"} {
		if got := mask(raw); got != want {
			t.Errorf("mask(%q) = %s", raw, got)
		}
	}
	for in, want := range map[string]string{"1234567801": "12345678|01", "12345678013": "12345678|01", "123": "123|01"} {
		a, p := splitAccount(in)
		if a+"|"+p != want {
			t.Errorf("splitAccount(%s) = %s|%s", in, a, p)
		}
	}
}
