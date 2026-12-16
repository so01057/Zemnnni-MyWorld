package collect

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseListUnescapesQuotesAndTitles(t *testing.T) {
	body := []byte(`{"resultCode":"S","postList":[` +
		`{"logNo":"1001","title":"%EA%B0%80%EC%83%81+%EC%8B%9D%EB%8B%B9+%EC%B2%AB+%EB%B0%A9%EB%AC%B8+%ED%9B%84%EA%B8%B0","addDate":"2024. 3. 15.","categoryNo":"7","memo":"it\'s fine"},` +
		`{"logNo":1002,"title":"Cafe%27s+day","addDate":"3시간 전","categoryNo":0}` +
		`],"countPerPage":"30","totalCount":"4"}`)
	page, err := ParseList(body)
	if err != nil {
		t.Fatal(err)
	}
	want := []ListItem{
		{LogNo: "1001", Title: "가상 식당 첫 방문 후기", AddDate: "2024. 3. 15.", CategoryNo: "7"},
		{LogNo: "1002", Title: "Cafe's day", AddDate: "3시간 전", CategoryNo: "0"},
	}
	if page.TotalCount != 4 || !reflect.DeepEqual(page.Items, want) {
		t.Fatalf("page = %+v", page)
	}
}

func TestParseListRejectsBrokenJSON(t *testing.T) {
	if _, err := ParseList([]byte(`<html>점검 중</html>`)); err == nil {
		t.Fatal("html instead of json must fail")
	}
}

func TestParseDate(t *testing.T) {
	now := time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)
	cases := map[string]string{
		"2024. 3. 15. 12:30": "2024-03-15T12:30:00+09:00",
		"2024. 3. 5.":        "2024-03-05T00:00:00+09:00",
		"3시간 전":              "2026-12-16T09:00:00+09:00",
		"15분 전":              "2026-12-16T11:45:00+09:00",
		"방금 전":               "2026-12-16T12:00:00+09:00",
	}
	for in, want := range cases {
		got := ParseDate(in, now)
		if got == nil || got.Format(time.RFC3339) != want {
			t.Errorf("ParseDate(%q) = %v, want %s", in, got, want)
		}
	}
	if ParseDate("어제", now) != nil {
		t.Error("unknown text must be nil")
	}
}

func TestParseSmartEditorPost(t *testing.T) {
	p, ok, err := ParsePost(readFixture(t, "smarteditor.html"))
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if p.Title != "가상 식당 첫 방문 후기" || p.PublishDate != "2024. 3. 15. 12:30" || p.Editor != post.EditorSmartEditorOne {
		t.Fatalf("meta = %q %q %q", p.Title, p.PublishDate, p.Editor)
	}
	var types []string
	for _, b := range p.Blocks {
		types = append(types, b.Type)
	}
	wantTypes := "text,image,text,imageGroup,imageStrip,quotation,heading,divider,place,sticker,link,video,other"
	if strings.Join(types, ",") != wantTypes {
		t.Fatalf("types = %v", types)
	}

	first := p.Blocks[0].Paragraphs
	if len(first) != 3 {
		t.Fatalf("paragraphs = %+v", first)
	}
	if first[0].Text != "안녕하세요 오늘은 가상 식당이에요 😊" || first[0].Align != "center" || !reflect.DeepEqual(first[0].FontSizes, []string{"fs19"}) {
		t.Errorf("first paragraph = %+v", first[0])
	}
	if !reflect.DeepEqual(first[1].Bold, []string{"정말 맛있었어요!"}) {
		t.Errorf("bold = %+v", first[1].Bold)
	}
	if first[2].Text != "" {
		t.Errorf("zero-width space must be removed: %q", first[2].Text)
	}
	styled := p.Blocks[2].Paragraphs
	if !styled[0].Colored || styled[0].Highlight || styled[1].Colored || !styled[1].Highlight || styled[1].Align != "" {
		t.Errorf("styles = %+v", styled)
	}

	img := p.Blocks[1]
	if img.Src != "https://example.test/img/1.jpg" || img.Caption != "메뉴판" {
		t.Errorf("image = %+v", img)
	}
	if g := p.Blocks[3]; g.Layout != "collage" || !reflect.DeepEqual(g.Srcs, []string{"https://example.test/img/2.jpg", "https://example.test/img/3.jpg"}) {
		t.Errorf("group = %+v", g)
	}
	if q := p.Blocks[5]; q.Text != "인용한 문장이에요." || q.Caption != "지어낸 출처" {
		t.Errorf("quotation = %+v", q)
	}
	if h := p.Blocks[6]; h.Text != "소제목" {
		t.Errorf("heading = %+v", h)
	}
	if pl := p.Blocks[8]; pl.Title != "가상 식당 본점" || pl.Text != "어딘가 1-2" {
		t.Errorf("place = %+v", pl)
	}
	if l := p.Blocks[10]; l.URL != "https://example.test/menu" || l.Title != "메뉴 안내" {
		t.Errorf("link = %+v", l)
	}
	if v := p.Blocks[11]; v.Src != "https://example.test/video/1" {
		t.Errorf("video = %+v", v)
	}
	if o := p.Blocks[12]; o.Class != "se-component se-table se-l-default" || o.Text != "표 칸" {
		t.Errorf("other = %+v", o)
	}
	if n := post.ImageCount(p.Blocks); n != 5 {
		t.Errorf("image count = %d, want 5 (stickers are not photos)", n)
	}
}

func TestParseLegacyPost(t *testing.T) {
	p, ok, err := ParsePost(readFixture(t, "legacy.html"))
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if p.Editor != post.EditorLegacy || p.Title != "옛 편집기 글" || len(p.Blocks) != 1 {
		t.Fatalf("legacy = %+v", p)
	}
	b := p.Blocks[0]
	if b.Type != post.BlockLegacy || b.Text != "첫 줄이에요\n둘째 줄이에요 😀\n\n사진 아래 글" || b.ImageCount != 1 {
		t.Fatalf("legacy block = %+v", b)
	}
}

func TestParsePrivatePostIsSkipped(t *testing.T) {
	_, ok, err := ParsePost(readFixture(t, "private.html"))
	if err != nil || ok {
		t.Fatalf("private page must be ok=false, got ok=%v err=%v", ok, err)
	}
}
