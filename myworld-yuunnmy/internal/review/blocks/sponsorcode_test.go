package blocks

import (
	"reflect"
	"strings"
	"testing"
)

/*
madeUpCode is a made-up sponsor code in the shape sponsor sites give: a link around a tracking
image whose src carries a query. sponsor.example.test is no real site.
*/
const madeUpCode = `<a href="https://sponsor.example.test" target="_blank"><img src="https://sponsor.example.test/traffic.php?code=MADEUP-0001&amp;v=2"></a>`

/* madeUpClean is madeUpCode after CleanSponsorCode: the query kept, target and rel the server's. */
const madeUpClean = `<a href="https://sponsor.example.test" target="_blank" rel="noopener noreferrer"><img src="https://sponsor.example.test/traffic.php?code=MADEUP-0001&amp;v=2"></a>`

func TestCleanSponsorCode(t *testing.T) {
	for _, x := range []struct {
		name, in, want string
		removed        []string
	}{
		{"the sponsor's code keeps its query", madeUpCode, madeUpClean, nil},
		{"text tags stay, their attributes go",
			`<div style="color:red" class="x"><p><b>지어낸 체험단</b><br><strong>트래픽</strong> <span>확인</span></p></div>` + madeUpCode,
			`<div><p><b>지어낸 체험단</b><br><strong>트래픽</strong> <span>확인</span></p></div>` + madeUpClean,
			[]string{"div class", "div style"}},
		{"img keeps alt, width and height only",
			`<img src="http://sponsor.example.test/t.gif?c=1" alt="지어낸  배너" width="300" height="100%" style="x" onerror="alert(1)" border="0">`,
			`<img src="http://sponsor.example.test/t.gif?c=1" alt="지어낸 배너" width="300" height="100%">`,
			[]string{"img border", "img onerror", "img style"}},
		{"a bad width goes", `<img src="https://sponsor.example.test/t.gif" width="100px;x" height="9">`,
			`<img src="https://sponsor.example.test/t.gif" height="9">`, []string{"img width"}},
		{"on* on a link goes, rel and target are the server's",
			`<a href="https://sponsor.example.test/c" onclick="steal()" rel="opener" target="_self">가기</a>`,
			`<a href="https://sponsor.example.test/c" target="_blank" rel="noopener noreferrer">가기</a>`, []string{"a onclick"}},
		{"javascript: href unwraps the link", `<a href="javascript:alert(1)">x</a>` + madeUpCode, `x` + madeUpClean,
			[]string{"<a>", "a href(http·https 아님)"}},
		{"an entity-hidden javascript: is still javascript:", `<a href="javascript&#58;alert(1)">x</a><img src="https://sponsor.example.test/a">`,
			`x<img src="https://sponsor.example.test/a">`, []string{"<a>", "a href(http·https 아님)"}},
		{"a data: src drops the image", `<img src="data:image/png;base64,AAAA">` + madeUpCode, madeUpClean,
			[]string{"<img>", "img src(http·https 아님)"}},
		{"a protocol-relative src is not http", `<img src="//sponsor.example.test/a.gif">` + madeUpCode, madeUpClean,
			[]string{"<img>", "img src(http·https 아님)"}},
		{"script, style, iframe and form go with their content",
			`<script>alert(1)</script><style>a{}</style><iframe src="https://sponsor.example.test"></iframe><form><input value="x">폼</form>` + madeUpCode,
			madeUpClean, []string{"<form>", "<iframe>", "<script>", "<style>"}},
		{"other tags unwrap, comments go", `<table><tr><td><font color="red">문구</font></td></tr></table><!-- c -->` + madeUpCode,
			`문구` + madeUpClean, []string{"<font>", "<table>", "<tbody>", "<td>", "<tr>", "주석"}},
		{"text is escaped again", `<a href="https://sponsor.example.test">&lt;b&gt; &amp; "따옴표"</a>`,
			`<a href="https://sponsor.example.test" target="_blank" rel="noopener noreferrer">&lt;b&gt; &amp; &#34;따옴표&#34;</a>`, nil},
	} {
		got, removed, msg := CleanSponsorCode(x.in)
		if msg != "" || got != x.want || strings.Join(removed, ",") != strings.Join(x.removed, ",") {
			t.Fatalf("%s:\n got %q %q %q\nwant %q %q", x.name, got, removed, msg, x.want, x.removed)
		}
	}
}

func TestCleanSponsorCodeRefusesWhatIsNoCode(t *testing.T) {
	for name, in := range map[string]string{
		"empty":                 "",
		"plain text":            "협찬 코드 붙이는 곳",
		"only bad links":        `<a href="javascript:alert(1)">x</a><img src="data:image/gif;base64,R0lG">`,
		"only a script":         `<script src="https://sponsor.example.test/x.js"></script>`,
		"an image in an iframe": `<iframe><img src="https://sponsor.example.test/a.gif"></iframe>`,
		"too long":              madeUpCode + strings.Repeat("가", MaxSponsorCode),
		"too long after":        strings.Repeat(`<a href="https://e.test">x</a>`, 260),
	} {
		if name == "too long after" && len([]rune(in)) > MaxSponsorCode {
			t.Fatal("the input itself must fit")
		}
		if got, _, msg := CleanSponsorCode(in); msg == "" || got != "" {
			t.Fatalf("%s must be refused: %q %q", name, got, msg)
		}
	}
}

func TestSummarizeSponsorCode(t *testing.T) {
	if got := SummarizeSponsorCode(madeUpClean); got != (CodeSummary{LinkHost: "sponsor.example.test", Links: 1, Images: 1}) {
		t.Fatalf("summary = %+v", got)
	}
	two := `<img src="https://img.example.test/a.gif"><img src="https://img.example.test/b.gif">`
	if got := SummarizeSponsorCode(two); got != (CodeSummary{LinkHost: "img.example.test", Images: 2}) {
		t.Fatalf("an image-only code names the image's host: %+v", got)
	}
}

func codeCtx(files ...string) Context {
	return Context{SponsorCode: madeUpClean, Files: files}
}

func codeBlock() Block {
	sum := CodeSummary{LinkHost: "sponsor.example.test", Links: 1, Images: 1}
	return Block{Type: TypeSponsorBanner, Code: madeUpClean, CodeSummary: &sum}
}

func sameBlock(a, b Block) bool {
	if (a.CodeSummary == nil) != (b.CodeSummary == nil) || (a.CodeSummary != nil && *a.CodeSummary != *b.CodeSummary) {
		return false
	}
	a.CodeSummary, b.CodeSummary = nil, nil
	return reflect.DeepEqual(a, b)
}

func TestSponsorTopIsTheCodeAlone(t *testing.T) {
	got := SponsorTop(codeCtx())
	if len(got) != 1 || !sameBlock(got[0], codeBlock()) {
		t.Fatalf("with a code the top is the code block alone: %+v", got)
	}
	if got := SponsorTop(Context{}); got != nil {
		t.Fatalf("without a code there is no top: %+v", got)
	}
}

func TestNormalizeAndCheckTheCodeOnTop(t *testing.T) {
	c := codeCtx("01_a.jpg")
	d := Document{Title: "t", Blocks: []Block{
		{Type: TypeSponsorBanner, Code: `<img src="https://elsewhere.example.test/x.gif">`},
		{Type: TypeText, HTML: "<p>국수 그릇이 넓고 국물 색이 맑아 보였어요. 면발도 가지런했어요</p>"},
		{Type: TypeImage, File: "01_a.jpg"},
	}}
	got, notes := Normalize(d, c)
	if len(notes) != 0 || len(got.Blocks) != 3 || !sameBlock(got.Blocks[0], codeBlock()) || got.Blocks[1].Type != TypeText {
		t.Fatalf("normalize = %+v %q", got.Blocks, notes)
	}
	if f := Check(got, c, nil); !f[0].Pass || TopCount(got, c) != 1 {
		t.Fatalf("the code on top passes SPONSOR_TOP: %+v", f[0])
	}
	other := c
	other.SponsorCode = `<a href="https://sponsor.example.test" target="_blank" rel="noopener noreferrer"><img src="https://sponsor.example.test/traffic.php?code=MADEUP-0002"></a>`
	f := Check(got, other, nil)
	if f[0].Pass || !strings.Contains(strings.Join(f[0].Issues, ""), "협찬 코드") {
		t.Fatalf("another campaign's code fails SPONSOR_TOP: %+v", f[0])
	}
	if Chars(got, c) != len([]rune("국수 그릇이 넓고 국물 색이 맑아 보였어요. 면발도 가지런했어요")) {
		t.Fatalf("the code block is not body text: %d", Chars(got, c))
	}
}

func TestNormalizeWithoutACodeAddsNoSponsorTop(t *testing.T) {
	d := Document{Title: "t", Blocks: []Block{
		{Type: TypeSponsorBanner, Code: madeUpClean},
		{Type: TypeSponsorBanner, Name: "예전 협찬처 배너"},
		{Type: TypeText, HTML: "<p>본문</p>"},
	}}
	got, notes := Normalize(d, Context{})
	if len(notes) != 0 || len(got.Blocks) != 1 || got.Blocks[0].Type != TypeText {
		t.Fatalf("without a code every sponsorBanner goes: %+v %q", got.Blocks, notes)
	}
	if f := Check(got, Context{}, nil); !f[0].Pass {
		t.Fatalf("without a code SPONSOR_TOP passes: %+v", f[0])
	}
}

/*
Saving an edited draft again never adds a notice: before T-40bg the server put a default notice
under the banner on every normalize, so an owner's edited notice ended up twice.
*/
func TestNormalizeAgainAddsNoNotice(t *testing.T) {
	c := codeCtx()
	c.Edited = true
	d := Document{Title: "t", Blocks: []Block{
		codeBlock(),
		{Type: TypeText, HTML: "<p>주인이 고친 지어낸 문구</p>"},
		{Type: TypeText, HTML: "<p>본문</p>"},
	}}
	once, _ := Normalize(d, c)
	twice, _ := Normalize(once, c)
	if len(twice.Blocks) != 3 || !sameBlock(twice.Blocks[0], codeBlock()) || !reflect.DeepEqual(twice.Blocks[1:], d.Blocks[1:]) {
		t.Fatalf("normalize twice = %+v", twice.Blocks)
	}
	for _, b := range twice.Blocks {
		if strings.Contains(b.HTML, "제공받아") {
			t.Fatalf("the server adds no notice: %+v", twice.Blocks)
		}
	}
}

func TestLegacyDroppedTakesOutOldBannersOnly(t *testing.T) {
	text := Block{Type: TypeText, HTML: "<p>예전 협찬 문구</p>"}
	got := LegacyDropped([]Block{{Type: TypeSponsorBanner, Name: "예전 협찬처"}, text, codeBlock(), {Type: TypeImage, File: "01_a.jpg"}})
	if len(got) != 3 || !reflect.DeepEqual(got[0], text) || !sameBlock(got[1], codeBlock()) || got[2].Type != TypeImage {
		t.Fatalf("legacy dropped = %+v", got)
	}
	if got := LegacyDropped(nil); len(got) != 0 {
		t.Fatalf("nil stays empty: %+v", got)
	}
}

func TestPromptJSONNeverCarriesTheCode(t *testing.T) {
	d, _ := Normalize(Document{Title: "t", Blocks: []Block{{Type: TypeText, HTML: "<p>본문</p>"}}}, codeCtx())
	got, err := PromptJSON(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "sponsor.example.test") || strings.Contains(got, "traffic.php") || strings.Contains(got, "MADEUP") ||
		!strings.Contains(got, `{"type":"sponsorBanner","sponsorCode":"협찬 코드 있음(서버가 넣음)"}`) {
		t.Fatalf("prompt = %s", got)
	}
}
