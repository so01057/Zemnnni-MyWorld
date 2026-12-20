package reviews

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* A made-up sponsor code: sponsor.example.test is no real site, the campaign value is invented. */
const (
	madeUpCode  = `<a href="https://sponsor.example.test" target="_blank" onclick="x()"><img src="https://sponsor.example.test/traffic.php?code=MADEUP-0001&amp;v=2"></a>`
	madeUpClean = `<a href="https://sponsor.example.test" target="_blank" rel="noopener noreferrer"><img src="https://sponsor.example.test/traffic.php?code=MADEUP-0001&amp;v=2"></a>`
)

func jsonText(s string) []byte {
	return []byte(`"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`)
}

func TestSponsorCodeFollowsTheSponsorIDRules(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	base := func(yn string, c []byte) Input {
		return Input{StoreName: str("지어낸 식당"), Points: &[]string{"가상 국수"}, Menus: &[]blocks.Menu{{Name: "가상 국수"}},
			ConceptID: str("concept-v2"), SponsoredYn: str(yn), SponsorCode: c}
	}
	for name, in := range map[string]Input{
		"not sponsored":   base("N", jsonText(madeUpCode)),
		"not a string":    base("Y", raw(`{"html":"x"}`)),
		"not a code":      base("Y", jsonText("그냥 글자")),
		"only javascript": base("Y", jsonText(`<a href="javascript:alert(1)">x</a>`)),
		"data: image":     base("Y", jsonText(`<img src="data:image/gif;base64,R0lG">`)),
	} {
		_, err := e.svc.Create(ctx, owner, in)
		if code(t, err) != "COMMON400" {
			t.Fatalf("%s: err = %v, want COMMON400", name, err)
		}
	}
	r, err := e.svc.Create(ctx, owner, base("Y", jsonText(madeUpCode)))
	if err != nil || r.SponsorCode == nil || *r.SponsorCode != madeUpClean {
		t.Fatalf("create keeps the cleaned code: %+v %v", r.SponsorCode, err)
	}
	if got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{StoreName: str("새 이름")}); err != nil || *got.SponsorCode != madeUpClean {
		t.Fatalf("no key keeps the code: %+v %v", got.SponsorCode, err)
	}
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: jsonText("코드 아님")}); code(t, err) != "COMMON400" {
		t.Fatal("a PATCH with no link or image must be 400")
	}
	for _, clear := range []string{`null`, `""`, `"  "`} {
		if got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: raw(clear)}); err != nil || got.SponsorCode != nil {
			t.Fatalf("%s clears: %+v %v", clear, got.SponsorCode, err)
		}
		if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: jsonText(madeUpCode)}); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsoredYn: str("N")}); err != nil || got.SponsorCode != nil {
		t.Fatalf("turning sponsored off drops the code: %+v %v", got.SponsorCode, err)
	}
}

/* noRemote counts every HTTP request the process makes and every hit on a server the code points at. */
type noRemote struct {
	srv   *httptest.Server
	hits  atomic.Int32
	sends atomic.Int32
}

type countingTransport struct{ n *atomic.Int32 }

func (c countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.n.Add(1)
	return nil, http.ErrHandlerTimeout
}

func watchRemote(t *testing.T) *noRemote {
	t.Helper()
	w := &noRemote{}
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { w.hits.Add(1) }))
	t.Cleanup(w.srv.Close)
	old := http.DefaultTransport
	http.DefaultTransport = countingTransport{n: &w.sends}
	t.Cleanup(func() { http.DefaultTransport = old })
	return w
}

func (w *noRemote) check(t *testing.T) {
	t.Helper()
	if w.hits.Load() != 0 || w.sends.Load() != 0 {
		t.Fatalf("the server fetched the code's address: %d hits, %d requests", w.hits.Load(), w.sends.Load())
	}
}

func TestADraftOpensWithTheSponsorCodeAndNoRemoteRequest(t *testing.T) {
	w := watchRemote(t)
	trackCode := `<a href="` + w.srv.URL + `/campaign"><img src="` + w.srv.URL + `/traffic.php?code=MADEUP-0002"></a>`
	trackClean := `<a href="` + w.srv.URL + `/campaign" target="_blank" rel="noopener noreferrer"><img src="` + w.srv.URL + `/traffic.php?code=MADEUP-0002"></a>`
	e := newEnv(t)
	ctx := context.Background()
	r := sponsored(t, e)
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: jsonText(trackCode)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	d, err := e.svc.Draft(ctx, owner, r.ReviewID, 2)
	if err != nil {
		t.Fatal(err)
	}
	top := d.Blocks[0]
	if top.Type != blocks.TypeSponsorBanner || top.Code != trackClean || top.BannerFile != "" || top.LinkURL != "" || top.SponsorID != "sponsor-1" ||
		top.CodeSummary == nil || top.CodeSummary.Images != 1 || top.CodeSummary.Links != 1 || top.CodeSummary.LinkHost != "127.0.0.1" ||
		d.Blocks[1] != blocks.SponsorBlock("지어낸 협찬처 문구", "https://example.test/sponsor") {
		t.Fatalf("draft top = %+v", d.Blocks[:2])
	}
	for i, req := range e.gen.reqs {
		if strings.Contains(req.Prompt, "traffic.php") || strings.Contains(req.Prompt, w.srv.URL) || strings.Contains(req.System, "traffic.php") {
			t.Fatalf("request %d carries the code", i)
		}
	}
	if !strings.Contains(e.gen.reqs[len(e.gen.reqs)-2].Prompt, "협찬 코드 있음") {
		t.Fatal("the writer is told there is a code")
	}
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 2); err != nil {
		t.Fatal(err)
	}

	x, err := e.svc.Export(ctx, owner, r.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	if !x.SponsorInDraft || x.SponsorCode == nil || x.SponsorCode.FileName != "00_협찬코드.html" || x.SponsorCode.Content != trackClean ||
		x.SponsorCode.ContentType != "text/html; charset=utf-8" || x.SponsorCode.ByteSize != int64(len(trackClean)) ||
		x.SponsorCode.SHA256 != hexSum([]byte(trackClean)) {
		t.Fatalf("export code = %+v %v", x.SponsorCode, x.SponsorInDraft)
	}
	if len(x.Photos) != 2 || x.Photos[0].FileName != "01_front.jpg" {
		t.Fatalf("with a code the banner is not exported: %+v", x.Photos)
	}
	w.check(t)
}

func TestConfirmRefusesADraftWithAnotherCampaignsCode(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := sponsored(t, e)
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: jsonText(madeUpCode)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); code(t, err) != "REVIEW019" {
		t.Fatalf("a draft made before the code must not be confirmed: %v", err)
	}
}

func TestPhotosZipPutsTheSponsorCodeFirst(t *testing.T) {
	w := watchRemote(t)
	z := newZipEnv(t)
	withSponsors(t, z.env)
	z.data["banner"] = bannerBytes
	z.data["code"] = []byte(madeUpClean)
	ctx := context.Background()
	if _, err := z.svc.Update(ctx, owner, z.review.ReviewID, Input{SponsoredYn: str("Y"), SponsorID: raw(`"sponsor-1"`),
		SponsorCode: jsonText(madeUpCode)}); err != nil {
		t.Fatal(err)
	}
	z.draft(DraftDraft, "image:02_noodle.png")
	got, missing := z.entries(t, z.get(owner, "?draftVersion=1"))
	if got != "00_협찬코드.html=code,01_noodle.png=noodle,02_front.jpg=front,03_side.webp=side" || missing != "" {
		t.Fatalf("zip = %s %q", got, missing)
	}
	if _, err := z.svc.Update(ctx, owner, z.review.ReviewID, Input{SponsorCode: raw(`null`)}); err != nil {
		t.Fatal(err)
	}
	if got, _ := z.entries(t, z.get(owner, "?draftVersion=1")); !strings.HasPrefix(got, "00_협찬배너.png=banner,") {
		t.Fatalf("without a code the banner comes back: %s", got)
	}
	w.check(t)
}
