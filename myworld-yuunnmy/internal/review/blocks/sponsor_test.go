package blocks

import (
	"strings"
	"testing"
)

/* A made-up sponsor: example.test link, no real site. */
func sponsorCtx(banner bool, files ...string) Context {
	s := &Sponsor{ID: "sponsor-1", Name: "지어낸협찬", LinkURL: "https://example.test/s?a=1&b=2"}
	if banner {
		s.BannerFile = BannerFile("image/png")
	}
	return Context{Sponsored: true, Sponsor: s, Files: files}
}

func banner() Block {
	return Block{Type: TypeSponsorBanner, SponsorID: "sponsor-1", Name: "지어낸협찬", LinkURL: "https://example.test/s?a=1&b=2",
		BannerFile: "00_협찬배너.png"}
}

func TestBannerFileFollowsTheContentType(t *testing.T) {
	for ct, want := range map[string]string{"image/png": "00_협찬배너.png", "image/jpeg": "00_협찬배너.jpg", "image/gif": "00_협찬배너.gif",
		"image/webp": "00_협찬배너.webp"} {
		if got := BannerFile(ct); got != want {
			t.Fatalf("BannerFile(%s) = %s, want %s", ct, got, want)
		}
	}
}

func TestSponsorBlockLinksTheNotice(t *testing.T) {
	got := SponsorBlock(`문구 <b>`, `https://example.test/?a=1&b="2"`)
	want := `<p style="text-align:center"><a href="https://example.test/?a=1&amp;b=&#34;2&#34;"><b>문구 &lt;b&gt;</b></a></p>`
	if got.Type != TypeText || got.HTML != want {
		t.Fatalf("SponsorBlock = %q, want %q", got.HTML, want)
	}
	if PlainText(got.HTML) != "문구 <b>" {
		t.Fatalf("the notice must read as its text: %q", PlainText(got.HTML))
	}
}

func TestNormalizePutsTheBannerAndTheNoticeOnTop(t *testing.T) {
	c := sponsorCtx(true, "01_a.jpg")
	d := Document{Title: "t", Blocks: []Block{
		{Type: TypeText, HTML: "<p>첫 문단은 가게 앞에서 본 풍경을 길게 이야기합니다</p>"},
		{Type: TypeSponsorBanner, SponsorID: "모델이 지어낸 배너", BannerFile: "00_x.png"},
		{Type: TypeImage, File: "01_a.jpg"},
		{Type: TypeText, HTML: "<p>국수 그릇이 넓고 국물 색이 맑아 보였어요. 면발도 가지런했어요</p>"},
	}}
	got, notes := Normalize(d, c)
	if len(notes) != 0 {
		t.Fatalf("a model's banner goes without a note: %q", notes)
	}
	if len(got.Blocks) != 5 || got.Blocks[0] != banner() || got.Blocks[1] != SponsorBlock(DefaultSponsorText, "https://example.test/s?a=1&b=2") ||
		got.Blocks[2].Type != TypeText || got.Blocks[3].Type != TypeImage {
		t.Fatalf("blocks = %+v", got.Blocks)
	}
	if !strings.Contains(got.Blocks[1].HTML, `<a href="https://example.test/s?a=1&amp;b=2">`) {
		t.Fatalf("the notice must link to the sponsor: %q", got.Blocks[1].HTML)
	}
	fs := Check(got, c, notes)
	for _, f := range fs {
		if (f.Code == CheckSponsorTop || f.Code == CheckFormat || f.Code == CheckPhotoText || f.Code == CheckImageFiles) && !f.Pass {
			t.Fatalf("%s failed: %+v", f.Code, f)
		}
	}

	/* The owner moves the banner down and deletes the notice: both come back on top, no note. */
	moved := []Block{got.Blocks[2], got.Blocks[3], got.Blocks[0], got.Blocks[4]}
	c.Edited = true
	again, notes := Normalize(Document{Title: "t", Blocks: moved}, c)
	if len(notes) != 0 || len(again.Blocks) != 5 || again.Blocks[0] != banner() || again.Blocks[1] != got.Blocks[1] {
		t.Fatalf("edited = %+v, notes %q", again.Blocks, notes)
	}
	/* Normalizing the stored draft again keeps one top: the linked notice is not counted as removed formatting. */
	twice, notes := Normalize(again, c)
	if len(notes) != 0 || len(twice.Blocks) != 5 {
		t.Fatalf("twice = %+v, notes %q", twice.Blocks, notes)
	}
}

func TestNoBannerMeansTheNoticeAlone(t *testing.T) {
	c := sponsorCtx(false)
	c.SponsorText = "지어낸 협찬처 문구"
	got, _ := Normalize(Document{Title: "t", Blocks: []Block{banner(), {Type: TypeText, HTML: "<p>본문</p>"}}}, c)
	if len(got.Blocks) != 2 || got.Blocks[0] != SponsorBlock("지어낸 협찬처 문구", "https://example.test/s?a=1&b=2") {
		t.Fatalf("blocks = %+v", got.Blocks)
	}
	plain, _ := Normalize(Document{Title: "t", Blocks: []Block{banner(), {Type: TypeText, HTML: "<p>본문</p>"}}}, ctx(false))
	if len(plain.Blocks) != 1 {
		t.Fatalf("a review that is not sponsored loses any banner: %+v", plain.Blocks)
	}
}

func TestSponsorTopCheck(t *testing.T) {
	c := sponsorCtx(true, "01_a.jpg")
	text := Block{Type: TypeText, HTML: "<p>국수 그릇이 넓고 국물 색이 맑아 보였어요</p>"}
	notice := SponsorBlock(DefaultSponsorText, "https://example.test/s?a=1&b=2")
	cases := []struct {
		name   string
		blocks []Block
		pass   bool
	}{
		{"banner then notice", []Block{banner(), notice, text}, true},
		{"notice without the banner", []Block{notice, text}, false},
		{"banner below the notice", []Block{notice, banner(), text}, false},
		{"another sponsor's banner", []Block{{Type: TypeSponsorBanner, SponsorID: "sponsor-2", BannerFile: "00_협찬배너.png"}, notice, text}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := Check(Document{Title: "t", Blocks: tc.blocks}, c, nil)[0]
			if f.Code != CheckSponsorTop || f.Pass != tc.pass {
				t.Fatalf("SPONSOR_TOP = %+v, want pass %v", f, tc.pass)
			}
			if !tc.pass && !strings.Contains(strings.Join(f.Issues, " "), "협찬 배너") {
				t.Fatalf("the issue must name the banner: %q", f.Issues)
			}
		})
	}
}

func TestTheTopIsNeitherWordsNorPhoto(t *testing.T) {
	c := sponsorCtx(true, "01_a.jpg")
	c.MinChars = 1
	d := Document{Title: "t", Blocks: []Block{banner(), SponsorBlock(DefaultSponsorText, "https://example.test/s?a=1&b=2"), {Type: TypeImage, File: "01_a.jpg"}}}
	if n := Chars(d, c); n != 0 {
		t.Fatalf("Chars = %d, the banner and the notice are not body", n)
	}
	for _, f := range Check(d, c, nil) {
		switch f.Code {
		case CheckPhotoText, CheckMinLength:
			if f.Pass {
				t.Fatalf("%s must fail: the top is no words about the photo", f.Code)
			}
		case CheckImageFiles, CheckAllPhotos, CheckSponsorTop:
			if !f.Pass {
				t.Fatalf("%s must pass: the banner is not a photo of the review: %+v", f.Code, f)
			}
		}
	}
}
