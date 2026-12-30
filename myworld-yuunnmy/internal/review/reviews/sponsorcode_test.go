package reviews

import (
	"context"
	"encoding/json"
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

func raw(s string) json.RawMessage { return json.RawMessage(s) }

func TestSponsorCodeAloneMakesAReviewSponsored(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	base := func(c []byte) Input {
		return Input{StoreName: str("지어낸 식당"), Points: &[]string{"가상 국수"}, Menus: &[]blocks.Menu{{Name: "가상 국수"}},
			ConceptID: str("concept-v2"), SponsorCode: c}
	}
	for name, in := range map[string]Input{
		"not a string":    base(raw(`{"html":"x"}`)),
		"not a code":      base(jsonText("그냥 글자")),
		"only javascript": base(jsonText(`<a href="javascript:alert(1)">x</a>`)),
		"data: image":     base(jsonText(`<img src="data:image/gif;base64,R0lG">`)),
	} {
		_, _, err := e.svc.Create(ctx, owner, in)
		if code(t, err) != "COMMON400" {
			t.Fatalf("%s: err = %v, want COMMON400", name, err)
		}
	}
	/* The old keys (T-40ao's sponsor, the yes/no switch and the notice) are ignored, whatever they hold. */
	var in Input
	body := `{"storeName":"지어낸 식당","points":["가상 국수"],"menus":[{"name":"가상 국수"}],"conceptId":"concept-v2",
		"sponsoredYn":"N","sponsorId":"sponsor-none","sponsorText":"지어낸 문구","sponsorCode":` + string(jsonText(madeUpCode)) + `}`
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatal(err)
	}
	r, _, err := e.svc.Create(ctx, owner, in)
	if err != nil || r.SponsorCode == nil || *r.SponsorCode != madeUpClean || r.SponsoredYn != "Y" {
		t.Fatalf("create keeps the cleaned code and is sponsored: %+v %v", r, err)
	}
	if out, _ := json.Marshal(r); strings.Contains(string(out), "sponsorId") || strings.Contains(string(out), "sponsorText") {
		t.Fatalf("a review no longer has a sponsor or a notice: %s", out)
	}
	if got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{StoreName: str("새 이름")}); err != nil || *got.SponsorCode != madeUpClean || got.SponsoredYn != "Y" {
		t.Fatalf("no key keeps the code: %+v %v", got.SponsorCode, err)
	}
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: jsonText("코드 아님")}); code(t, err) != "COMMON400" {
		t.Fatal("a PATCH with no link or image must be 400")
	}
	for _, clear := range []string{`null`, `""`, `"  "`} {
		if got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: raw(clear)}); err != nil || got.SponsorCode != nil || got.SponsoredYn != "N" {
			t.Fatalf("%s clears the code and the review is not sponsored: %+v %v", clear, got, err)
		}
		if got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: jsonText(madeUpCode)}); err != nil || got.SponsoredYn != "Y" {
			t.Fatal(err)
		}
	}
	plain, _, err := e.svc.Create(ctx, owner, base(nil))
	if err != nil || plain.SponsoredYn != "N" || plain.SponsorCode != nil {
		t.Fatalf("no code, not sponsored: %+v %v", plain, err)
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
	if top.Type != blocks.TypeSponsorBanner || top.Code != trackClean || top.Name != "" ||
		top.CodeSummary == nil || top.CodeSummary.Images != 1 || top.CodeSummary.Links != 1 || top.CodeSummary.LinkHost != "127.0.0.1" ||
		d.Blocks[1].Type == blocks.TypeSponsorBanner || strings.Contains(d.Blocks[1].HTML, "제공받아") {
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
	if len(x.Photos) != 2 || x.Photos[0].FileName != "01_front.jpg" || x.SponsorText != nil || x.Sponsor != nil {
		t.Fatalf("the export has the photos only, no notice and no sponsor: %+v", x)
	}
	w.check(t)
}

func TestConfirmRefusesADraftWithAnotherCampaignsCode(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := sponsored(t, e)
	other := `<a href="https://sponsor.example.test/b"><img src="https://sponsor.example.test/traffic.php?code=MADEUP-0003"></a>`
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: jsonText(other)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); code(t, err) != "REVIEW019" {
		t.Fatalf("a draft made with another code must not be confirmed: %v", err)
	}
	/* A review whose code is cleared is no longer sponsored: the old code block goes when the owner saves the draft. */
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorCode: raw(`null`)}); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	saved, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: d.Title, Blocks: d.Blocks})
	if err != nil || saved.Blocks[0].Type == blocks.TypeSponsorBanner {
		t.Fatalf("without a code the draft keeps no sponsor block: %+v %v", saved.Blocks, err)
	}
}

func TestPhotosZipPutsTheSponsorCodeFirst(t *testing.T) {
	w := watchRemote(t)
	z := newZipEnv(t)
	z.data["code"] = []byte(madeUpClean)
	ctx := context.Background()
	if _, err := z.svc.Update(ctx, owner, z.review.ReviewID, Input{SponsorCode: jsonText(madeUpCode)}); err != nil {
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
	if got, _ := z.entries(t, z.get(owner, "?draftVersion=1")); got != "01_noodle.png=noodle,02_front.jpg=front,03_side.webp=side" {
		t.Fatalf("without a code there is no 00_ file: %s", got)
	}
	w.check(t)
}

/*
sponsored makes a made-up sponsored review (madeUpCode) with two photos and generates its first
draft. The fake writer makes a sponsorBanner of its own at the end, in the old banner shape; the
server drops it and puts the review's code on top.
*/
func sponsored(t *testing.T, e env) Review {
	t.Helper()
	ctx := context.Background()
	r := create(t, e, "Y")
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes), part("noodle.png", pngBytes))); err != nil {
		t.Fatal(err)
	}
	e.gen.draft = `{"title":"지어낸 후기","blocks":[{"type":"text","html":"<p>가게 앞 풍경을 길게 이야기하는 첫 문단입니다</p>"},
		{"type":"image","file":"01_front.jpg"},{"type":"text","html":"<p>가상 국수 그릇이 넓고 하얬어요. 국물 색도 맑았어요</p>"},
		{"type":"image","file":"02_noodle.png"},{"type":"text","html":"<p>가상 국수 면발이 가지런하고 고명이 가득 올라갔어요</p>"},
		{"type":"text","html":"<p>가상 국수는 넓은 하얀 그릇에 담겨 나왔고 위에 올린 고명이 색을 나눠 가지런히 놓여 있어서 사진으로 봐도 정갈했어요. 한 상에 같이 놓으니 담음새가 깔끔해서 처음 받았을 때 기분이 좋았어요. 둘이 나눠 먹기에도 모자라지 않아 보였고 천천히 하나씩 맛보며 끝까지 비웠어요. 다음에 오면 꼭 다시 시키고 싶은 메뉴였어요.</p>"},
		{"type":"sponsorBanner","sponsorId":"x","bannerFile":"00_x.png"}]}`
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	return r
}

func TestASponsoredDraftOpensWithTheCodeAlone(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := sponsored(t, e)
	d, err := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, b := range d.Blocks {
		if b.Type == blocks.TypeSponsorBanner {
			n++
		}
	}
	if d.Blocks[0].Code != madeUpClean || n != 1 || d.Blocks[1].HTML != "<p>가게 앞 풍경을 길게 이야기하는 첫 문단입니다</p>" || !d.Report.Passed {
		t.Fatalf("draft = %+v", d.Blocks)
	}
}
