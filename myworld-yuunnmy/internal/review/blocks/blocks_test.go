package blocks

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSanitizeKeepsOnlyTheAllowedList(t *testing.T) {
	cases := []struct {
		name, in, want string
		removed        []string
	}{
		{"allowed stays", `<p style="text-align:center"><b>굵게</b> <strong>강조</strong><br><span style="color:#ff0000">빨강</span></p>`,
			`<p style="text-align:center"><b>굵게</b> <strong>강조</strong><br><span style="color:#ff0000">빨강</span></p>`, nil},
		{"script goes with its content", `<p>앞<script>alert(1)</script>뒤</p>`, `<p>앞뒤</p>`, []string{"<script>"}},
		{"unknown tags are unwrapped", `<div><p><i>기울임</i> <a href="https://example.test">링크</a></p></div>`,
			`<p>기울임 링크</p>`, []string{"<a>", "<div>", "<i>"}},
		{"attributes and bad styles go", `<p class="x" onclick="evil()" style="text-align:center;font-size:30px">가</p><span style="color:red">나</span>`,
			`<p style="text-align:center">가</p><span>나</span>`, []string{"p class", "p onclick", "style color", "style font-size"}},
		{"style on a tag without styles goes", `<b style="color:#000">다</b>`, `<b>다</b>`, []string{"b style"}},
		{"style injection is not a color", `<span style="color:#fff;background:url(javascript:x)">라</span>`,
			`<span style="color:#fff">라</span>`, []string{"style background"}},
		{"comments and text escaping", `<!-- 몰래 --><p>1 &lt; 2 &amp; "따옴표"</p>`, `<p>1 &lt; 2 &amp; &#34;따옴표&#34;</p>`, []string{"주석"}},
		{"plain text is fine", `그냥 글`, `그냥 글`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, removed := Sanitize(tc.in)
			if got != tc.want || strings.Join(removed, "|") != strings.Join(tc.removed, "|") {
				t.Fatalf("Sanitize(%q)\n got %q %q\nwant %q %q", tc.in, got, removed, tc.want, tc.removed)
			}
		})
	}
}

func TestAllowedTextNamesEveryTag(t *testing.T) {
	s := AllowedText()
	for tag := range Allowed {
		if !strings.Contains(s, "<"+tag) {
			t.Fatalf("AllowedText %q misses %s", s, tag)
		}
	}
	if !strings.Contains(s, "text-align") || !strings.Contains(s, "color") {
		t.Fatalf("AllowedText %q misses a style", s)
	}
}

func ctx(sponsored bool, files ...string) Context {
	return Context{Sponsored: sponsored, Files: files}
}

func TestNormalizePutsTheSponsorBlockFirst(t *testing.T) {
	d := Document{Title: " 지어낸  가게 ", Blocks: []Block{
		{Type: TypeImage, File: "01_a.jpg"},
		{Type: TypeText, HTML: `<p style="text-align:center"><b>` + DefaultSponsorText + `</b></p>`},
		{Type: TypeText, HTML: "<p>맛있었어요. 그릇이 넓고 국물 색이 맑았어요</p>"},
	}}
	got, notes := Normalize(d, ctx(true, "01_a.jpg"))
	if len(notes) != 0 || got.Title != "지어낸 가게" || len(got.Blocks) != 3 || got.Blocks[0] != SponsorBlock(DefaultSponsorText, "") ||
		got.Blocks[1].Type != TypeImage {
		t.Fatalf("normalize = %+v, %v", got, notes)
	}
	if fs := Check(got, ctx(true, "01_a.jpg"), notes); !Passed(fs) {
		t.Fatalf("check = %+v", fs)
	}

	own := Context{Sponsored: true, SponsorText: "직접 쓴 <협찬> 문구", Files: []string{"01_a.jpg"}}
	got, _ = Normalize(Document{Title: "t", Blocks: []Block{
		{Type: TypeImage, File: "01_a.jpg"},
		{Type: TypeText, HTML: "<p><b>" + DefaultSponsorText + "</b></p>"},
		{Type: TypeText, HTML: "<p>직접 쓴 &lt;협찬&gt; 문구</p>"},
	}}, own)
	if len(got.Blocks) != 2 || got.Blocks[1].Type != TypeImage {
		t.Fatalf("own sponsor text must show once, without the default notice: %+v", got.Blocks)
	}
	if got.Blocks[0].HTML != `<p style="text-align:center"><b>직접 쓴 &lt;협찬&gt; 문구</b></p>` || PlainText(got.Blocks[0].HTML) != "직접 쓴 <협찬> 문구" {
		t.Fatalf("own sponsor text = %+v", got.Blocks[0])
	}

	got, _ = Normalize(Document{Title: "t", Blocks: []Block{{Type: TypeImage, File: "01_a.jpg"}}}, ctx(false, "01_a.jpg"))
	if len(got.Blocks) != 1 {
		t.Fatalf("not sponsored must add nothing: %+v", got.Blocks)
	}
}

func TestNormalizeDropsWhatTheFormatCannotHold(t *testing.T) {
	d := Document{Title: "t", Blocks: []Block{
		{Type: "place", Text: "지도"},
		{Type: "sticker"},
		{Type: TypeText, HTML: "<p><i>기울임</i></p>"},
		{Type: TypeText, HTML: "<script>x</script>"},
		{Type: TypeText, HTML: "<p><br></p>"},
		{Type: TypeQuote, Text: "  메뉴와\n가격 "},
		{Type: TypeHeading, Text: " "},
		{Type: TypeDivider, Text: "무시"},
	}}
	got, notes := Normalize(d, ctx(false))
	want := []Block{{Type: TypeText, HTML: "<p>기울임</p>"}, {Type: TypeText, HTML: "<p><br></p>"},
		{Type: TypeQuote, Text: "메뉴와 가격"}, {Type: TypeDivider}}
	if len(got.Blocks) != len(want) {
		t.Fatalf("blocks = %+v", got.Blocks)
	}
	for i := range want {
		if got.Blocks[i] != want[i] {
			t.Fatalf("block %d = %+v, want %+v", i, got.Blocks[i], want[i])
		}
	}
	if len(notes) != 5 {
		t.Fatalf("notes = %q", notes)
	}
	fs := Check(got, ctx(false), notes)
	if fs[1].Code != CheckFormat || fs[1].Pass || len(fs[1].Issues) != 5 {
		t.Fatalf("format finding = %+v", fs[1])
	}
}

func TestCheckFindsImageProblems(t *testing.T) {
	d := Document{Title: "t", Blocks: []Block{
		{Type: TypeImage, File: "01_a.jpg"},
		{Type: TypeImage, File: "09_other.jpg"},
		{Type: TypeImage, File: "01_a.jpg"},
	}}
	fs := Check(d, ctx(false, "01_a.jpg", "02_b.png"), nil)
	byCode := map[string]Finding{}
	for _, f := range fs {
		byCode[f.Code] = f
	}
	if f := byCode[CheckImageFiles]; f.Pass || len(f.Issues) != 2 || !strings.Contains(f.Issues[0], "09_other.jpg") {
		t.Fatalf("image files = %+v", f)
	}
	if f := byCode[CheckAllPhotos]; f.Pass || len(f.Issues) != 1 || !strings.Contains(f.Issues[0], "02_b.png") {
		t.Fatalf("all photos = %+v", f)
	}
	if !byCode[CheckSponsorTop].Pass || !byCode[CheckFormat].Pass || !byCode[CheckBlockContent].Pass {
		t.Fatalf("others = %+v", fs)
	}
	if b := Blocking(fs); len(b) != 1 || b[0].Code != CheckImageFiles {
		t.Fatalf("blocking = %+v", b)
	}
}

func TestCheckFindsAMissingSponsorAndEmptyDraft(t *testing.T) {
	fs := Check(Document{}, ctx(true), nil)
	if fs[0].Pass || fs[4].Pass || len(Blocking(fs)) != 2 {
		t.Fatalf("findings = %+v", fs)
	}
}

func TestPlainText(t *testing.T) {
	if got := PlainText(`<p style="text-align:center"><b>가</b><br>나  다</p>`); got != "가 나 다" {
		t.Fatalf("PlainText = %q", got)
	}
}

func byCode(fs []Finding) map[string]Finding {
	out := map[string]Finding{}
	for _, f := range fs {
		out[f.Code] = f
	}
	return out
}

func TestMinLengthCountsBodyTextAtTheBoundary(t *testing.T) {
	c := Context{Sponsored: true, Files: []string{"01_a.jpg"}, MinChars: 1000}
	doc := func(body int) Document {
		return Document{Title: "t", Blocks: []Block{
			SponsorBlock(DefaultSponsorText, ""),
			{Type: TypeHeading, Text: "소제목"},
			{Type: TypeImage, File: "01_a.jpg"},
			{Type: TypeText, HTML: `<p style="text-align:center"><b>가 나</b><br>` + strings.Repeat("다", body-3-4-6) + `</p>`},
			{Type: TypeDivider},
			{Type: TypeQuote, Text: "인용 한 줄"},
		}}
	}
	for _, tc := range []struct {
		chars int
		pass  bool
	}{{999, false}, {1000, true}} {
		d := doc(tc.chars)
		if n := Chars(d, c); n != tc.chars {
			t.Fatalf("Chars = %d, want %d", n, tc.chars)
		}
		f := byCode(Check(d, c, nil))[CheckMinLength]
		if f.Pass != tc.pass {
			t.Fatalf("%d chars: %+v", tc.chars, f)
		}
		if !tc.pass && (len(f.Issues) != 1 || !strings.Contains(f.Issues[0], "999자") || !strings.Contains(f.Issues[0], "1000자 이상")) {
			t.Fatalf("issue must say the count: %+v", f)
		}
		if b := Blocking(Check(d, c, nil)); len(b) != 0 {
			t.Fatalf("length must not block: %+v", b)
		}
	}
	c.MinChars = 0
	if f := byCode(Check(doc(20), c, nil))[CheckMinLength]; !f.Pass {
		t.Fatalf("zero turns the check off: %+v", f)
	}
}

func TestPhotoTextNeedsWordsByEveryPhoto(t *testing.T) {
	files := []string{"01_a.jpg", "02_b.jpg", "03_c.jpg", "04_d.jpg"}
	img := func(f string) Block { return Block{Type: TypeImage, File: f} }
	words := Block{Type: TypeText, HTML: "<p>사진 이야기</p>"}
	cases := []struct {
		name   string
		sp     bool
		blocks []Block
		failed []string
	}{
		{"each photo with text", false, []Block{img(files[0]), words, img(files[1]), {Type: TypeQuote, Text: "한 줄"}, img(files[2]),
			{Type: TypeHeading, Text: "소제목"}, img(files[3])}, nil},
		{"pair between text passes", false, []Block{words, img(files[0]), img(files[1]), words}, nil},
		{"photos in a row", false, []Block{words, img(files[0]), img(files[1]), img(files[2]), img(files[3]), words},
			[]string{"2번째 사진(3번 블록", "3번째 사진(4번 블록"}},
		{"group with no words around", false, []Block{img(files[0]), img(files[1]), {Type: TypeDivider}, words},
			[]string{"1번째 사진(1번 블록", "2번째 사진(2번 블록"}},
		{"divider and empty text are not words", false, []Block{words, {Type: TypeDivider}, img(files[0]),
			{Type: TypeText, HTML: "<p><br></p>"}}, []string{"1번째 사진(3번 블록"}},
		{"sponsor notice is not words", true, []Block{SponsorBlock(DefaultSponsorText, ""), img(files[0]), {Type: TypeDivider}},
			[]string{"1번째 사진(2번 블록, 01_a.jpg)"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := byCode(Check(Document{Title: "t", Blocks: tc.blocks}, Context{Sponsored: tc.sp, Files: files}, nil))[CheckPhotoText]
			if f.Pass != (len(tc.failed) == 0) || len(f.Issues) != len(tc.failed) {
				t.Fatalf("photo text = %+v, want %q", f, tc.failed)
			}
			for i, want := range tc.failed {
				if !strings.Contains(f.Issues[i], want) {
					t.Fatalf("issue %d = %q, want %q", i, f.Issues[i], want)
				}
			}
		})
	}
}

func TestNormalizeFillsLeftOutFormatWithDefaults(t *testing.T) {
	var d Document
	raw := `{"title":"t","blocks":[{"type":"text","html":"<p>왼쪽 글</p>"},{"type":"text","text":"html 없이 쓴 <글>"},{"type":"image","file":"01_a.jpg"},{"type":"divider"}]}`
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	got, notes := Normalize(d, Context{})
	if len(notes) != 0 || len(got.Blocks) != 4 {
		t.Fatalf("normalize = %+v, %v", got, notes)
	}
	if got.Blocks[0].HTML != "<p>왼쪽 글</p>" || got.Blocks[1].HTML != "<p>html 없이 쓴 &lt;글&gt;</p>" || got.Blocks[1].Text != "" {
		t.Fatalf("text blocks = %+v", got.Blocks[:2])
	}
	if got.Blocks[2] != (Block{Type: TypeImage, File: "01_a.jpg"}) || got.Blocks[3] != (Block{Type: TypeDivider}) {
		t.Fatalf("other blocks = %+v", got.Blocks[2:])
	}
}

func TestPromptJSONIsCompactWithABlockPerLine(t *testing.T) {
	s, err := PromptJSON(Document{Title: "t", Blocks: []Block{{Type: TypeText, HTML: `<p style="text-align:center">가</p>`}, {Type: TypeDivider}}})
	want := "{\"title\":\"t\",\"blocks\":[\n{\"type\":\"text\",\"html\":\"<p style=\\\"text-align:center\\\">가</p>\"},\n{\"type\":\"divider\"}\n]}"
	if err != nil || s != want || !json.Valid([]byte(s)) {
		t.Fatalf("PromptJSON = %s, %v", s, err)
	}
	if s, _ := PromptJSON(Document{Title: "t"}); s != "{\"title\":\"t\",\"blocks\":[\n]}" || !json.Valid([]byte(s)) {
		t.Fatalf("empty = %s", s)
	}
}
