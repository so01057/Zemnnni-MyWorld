package blocks

import (
	"strings"
	"testing"
)

func textDoc(texts ...string) Document {
	d := Document{Title: "t"}
	for _, t := range texts {
		d.Blocks = append(d.Blocks, Block{Type: TypeText, HTML: "<p>" + t + "</p>"})
	}
	return d
}

func TestNoDistanceFailsMetersAndKilometersOnly(t *testing.T) {
	for _, bad := range []string{"지어낸역 2번 출구에서 150m", "200 m 정도", "1.2km 떨어진", "300미터만 가면", "2킬로 남짓", "3 KM"} {
		if f := noDistance(textDoc("가", bad), Context{}); f.Pass || len(f.Issues) != 1 || !strings.HasPrefix(f.Issues[0], "2번 블록에 거리") {
			t.Fatalf("%q: %+v", bad, f)
		}
	}
	for _, ok := range []string{"지어낸역에서 걸어서 5분", "국물 500ml", "면 두께 3mm", "고기 1킬로그램", "300킬로칼로리", "10min 대기", "2층 창가"} {
		if f := noDistance(textDoc(ok), Context{}); !f.Pass {
			t.Fatalf("%q: %+v", ok, f)
		}
	}
}

func TestPriceSourceTakesOnlyTheOrderedDishesPrices(t *testing.T) {
	p1, p2, p3 := "12,000원", "10000", "시가"
	c := Context{Menus: []Menu{{Name: "가상 국수", Price: &p1}, {Name: "지어낸 만두", Price: &p2}, {Name: "지어낸 회", Price: &p3}, {Name: "지어낸 물"}}}
	for _, ok := range []string{"가상 국수 12,000원", "가상 국수 12000 원", "1만 2천원짜리", "1.2만원", "지어낸 만두 1만원", "만두는 10,000원", "1만 2,000원",
		"공원 옆이에요", "천원짜리 느낌"} {
		if f := priceSource(textDoc(ok), c); !f.Pass {
			t.Fatalf("%q: %+v", ok, f)
		}
	}
	for _, bad := range []string{"메뉴판에 8,000원", "1만 3천원", "12,500원", "2만원", "5천원"} {
		if f := priceSource(textDoc("가", bad), c); f.Pass || len(f.Issues) != 1 || !strings.HasPrefix(f.Issues[0], "2번 블록의 가격") {
			t.Fatalf("%q: %+v", bad, f)
		}
	}
	if f := priceSource(textDoc("9,000원"), Context{Menus: []Menu{{Name: "가상 국수"}}}); f.Pass {
		t.Fatalf("a dish without a price allows no price: %+v", f)
	}
}

func TestPricesReadWonAmounts(t *testing.T) {
	want := map[string]int64{"12,000원": 12000, "1만원": 10000, "1.5만원": 15000, "5천원": 5000, "1만 2천원": 12000, "3만5천 원": 35000, "1만 2,000원": 12000}
	for in, v := range want {
		if got := prices(in); len(got) != 1 || got[0].Value != v {
			t.Fatalf("%q = %+v", in, got)
		}
	}
	if got := prices("공원 옆 원래 자리"); len(got) != 0 {
		t.Fatalf("no number, no price: %+v", got)
	}
}

func TestNormalizeClearsMarkdownAndReportsIt(t *testing.T) {
	d := Document{Title: "t", Blocks: []Block{
		{Type: TypeText, HTML: "<p>**가상 국수**가 나왔어요</p><p>- 첫째 줄<br>* 둘째 줄<br>• 셋째 줄</p>"},
		{Type: TypeText, HTML: "<p># 지어낸 제목</p><p>__굵게__ 쓴 `코드` 와 * 별 하나, ## 중간 제목</p>"},
		{Type: TypeText, HTML: "<p>#지어낸맛집 태그는 남고 -5도 숫자도 남아요 &amp; &#39;따옴표&#39;</p>"},
		{Type: TypeHeading, Text: "## **지어낸 소제목**"},
		{Type: TypeQuote, Text: "* 지어낸 인용"},
	}}
	out, notes := Normalize(d, Context{})
	want := []string{
		"<p><b>가상 국수</b>가 나왔어요</p><p>첫째 줄<br>둘째 줄<br>셋째 줄</p>",
		"<p>지어낸 제목</p><p><b>굵게</b> 쓴 코드 와  별 하나,  중간 제목</p>",
		"<p>#지어낸맛집 태그는 남고 -5도 숫자도 남아요 &amp; &#39;따옴표&#39;</p>",
	}
	for i, w := range want {
		if out.Blocks[i].HTML != w {
			t.Fatalf("block %d = %s, want %s", i+1, out.Blocks[i].HTML, w)
		}
	}
	if out.Blocks[3].Text != "지어낸 소제목" || out.Blocks[4].Text != "지어낸 인용" {
		t.Fatalf("short texts = %+v", out.Blocks[3:])
	}
	if len(notes) != 4 || !strings.HasPrefix(notes[0], "1번 블록의 마크다운 기호") || !strings.HasPrefix(notes[2], "4번 블록") {
		t.Fatalf("notes = %q", notes)
	}
	if f := Check(out, Context{}, notes)[1]; f.Code != CheckFormat || f.Pass {
		t.Fatalf("the cleanup sends the writer back: %+v", f)
	}
	if _, notes := Normalize(Document{Title: "t", Blocks: []Block{{Type: TypeText, HTML: "<p>평범한 글 - 그대로</p>"}}}, Context{}); len(notes) != 0 {
		t.Fatalf("plain text has nothing to clear: %q", notes)
	}
}

func TestCheckHasFourteenFindings(t *testing.T) {
	fs := Check(textDoc("가"), Context{}, nil)
	if len(fs) != 14 || fs[10].Code != CheckNoDistance || fs[11].Code != CheckPriceSource || fs[12].Code != CheckMenuDepth || fs[13].Code != CheckPhotoMenuTag {
		t.Fatalf("findings = %+v", fs)
	}
	if len(Blocking([]Finding{{Code: CheckNoDistance}, {Code: CheckPriceSource}, {Code: CheckMenuDepth}, {Code: CheckPhotoMenuTag}})) != 0 {
		t.Fatal("distance, price, menu depth and photo menu tags only report")
	}
}
