package reviews

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* A made-up single-colour PNG header: enough bytes to pass for a banner, nothing real. */
var bannerBytes = append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}, []byte("지어낸 단색 배너")...)

const bannerKey = "sponsors/sponsor-1/banner-01TEST"

/* withSponsors adds an active sponsor with a banner and a link, and an inactive one with neither. */
func withSponsors(t *testing.T, e env) {
	t.Helper()
	ct, size := "image/png", int64(len(bannerBytes))
	e.store.sponsors["sponsor-1"] = &SponsorInfo{SponsorID: "sponsor-1", Name: "지어낸협찬", LinkURL: str("https://example.test/sponsor"),
		SponsorText: str("지어낸 협찬처 문구"), ActiveYn: "Y", BannerObjectKey: str(bannerKey), BannerContentType: &ct, BannerSize: &size}
	e.store.sponsors["sponsor-off"] = &SponsorInfo{SponsorID: "sponsor-off", Name: "쉬는협찬", ActiveYn: "N"}
	if err := e.files.Put(context.Background(), bannerKey, ct, bannerBytes); err != nil {
		t.Fatal(err)
	}
}

func raw(s string) json.RawMessage { return json.RawMessage(s) }

func TestSponsorIDOnlyOnASponsoredReviewAndOnlyActive(t *testing.T) {
	e := newEnv(t)
	withSponsors(t, e)
	ctx := context.Background()
	base := func(yn string, id json.RawMessage) Input {
		return Input{StoreName: str("지어낸 식당"), Points: &[]string{"가상 국수"}, Menus: &[]blocks.Menu{{Name: "가상 국수"}},
			ConceptID: str("concept-v2"), SponsoredYn: str(yn), SponsorID: id}
	}
	for name, in := range map[string]Input{
		"not sponsored":  base("N", raw(`"sponsor-1"`)),
		"inactive":       base("Y", raw(`"sponsor-off"`)),
		"unknown":        base("Y", raw(`"sponsor-none"`)),
		"not a string":   base("Y", raw(`12`)),
		"no sponsoredYn": {StoreName: str("가"), Points: &[]string{"가"}, Menus: &[]blocks.Menu{{Name: "가"}}, ConceptID: str("concept-v2"), SponsorID: raw(`"sponsor-1"`)},
	} {
		if _, err := e.svc.Create(ctx, owner, in); code(t, err) != "COMMON400" {
			t.Fatalf("%s: err = %v, want COMMON400", name, err)
		}
	}
	r, err := e.svc.Create(ctx, owner, base("Y", raw(`"sponsor-1"`)))
	if err != nil || r.SponsorID == nil || *r.SponsorID != "sponsor-1" {
		t.Fatalf("create = %+v %v", r, err)
	}
	/* The admin turns the sponsor off: the review keeps it, but cannot pick it again. */
	e.store.sponsors["sponsor-1"].ActiveYn = "N"
	if got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{StoreName: str("새 이름")}); err != nil || *got.SponsorID != "sponsor-1" {
		t.Fatalf("an edit that does not pick keeps the sponsor: %+v %v", got, err)
	}
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorID: raw(`"sponsor-1"`)}); code(t, err) != "COMMON400" {
		t.Fatal("picking an inactive sponsor must be 400")
	}
	e.store.sponsors["sponsor-1"].ActiveYn = "Y"
	if got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorID: raw(`null`)}); err != nil || got.SponsorID != nil {
		t.Fatalf("null clears: %+v %v", got, err)
	}
	if got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorID: raw(`"sponsor-1"`)}); err != nil || *got.SponsorID != "sponsor-1" {
		t.Fatalf("pick again: %+v %v", got, err)
	}
	if got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsoredYn: str("N")}); err != nil || got.SponsorID != nil {
		t.Fatalf("turning sponsored off drops the sponsor: %+v %v", got, err)
	}
}

func TestNoticeComesFromTheReviewThenTheSponsor(t *testing.T) {
	sp := &SponsorInfo{SponsorText: str(" 협찬처 문구 ")}
	cases := []struct {
		review *string
		x      *SponsorInfo
		want   string
	}{
		{str("리뷰 문구"), sp, "리뷰 문구"},
		{nil, sp, "협찬처 문구"},
		{str(" "), sp, "협찬처 문구"},
		{nil, &SponsorInfo{}, blocks.DefaultSponsorText},
		{nil, nil, blocks.DefaultSponsorText},
	}
	for i, tc := range cases {
		if got := notice(&Review{SponsorText: tc.review}, tc.x); got != tc.want {
			t.Fatalf("%d: notice = %q, want %q", i, got, tc.want)
		}
	}
}

/* sponsored makes a sponsored review that picked sponsor-1, with two photos, and generates its first draft. */
func sponsored(t *testing.T, e env) Review {
	t.Helper()
	ctx := context.Background()
	withSponsors(t, e)
	r := create(t, e, "Y")
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{SponsorID: raw(`"sponsor-1"`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes), part("noodle.png", pngBytes))); err != nil {
		t.Fatal(err)
	}
	/* The fake writer makes a banner of its own at the end; the server drops it and puts the real one on top. */
	e.gen.draft = `{"title":"지어낸 후기","blocks":[{"type":"text","html":"<p>가게 앞 풍경을 길게 이야기하는 첫 문단입니다</p>"},
		{"type":"image","file":"01_front.jpg"},{"type":"text","html":"<p>가상 국수 그릇이 넓고 하얬어요. 국물 색도 맑았어요</p>"},
		{"type":"image","file":"02_noodle.png"},{"type":"text","html":"<p>가상 국수 면발이 가지런하고 고명이 가득 올라갔어요</p>"},
		{"type":"sponsorBanner","sponsorId":"x","bannerFile":"00_x.png"}]}`
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	return r
}

func TestADraftOpensWithTheSponsorBannerAndNotice(t *testing.T) {
	e := newEnv(t)
	r := sponsored(t, e)
	ctx := context.Background()
	d, err := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := blocks.Block{Type: blocks.TypeSponsorBanner, SponsorID: "sponsor-1", Name: "지어낸협찬", LinkURL: "https://example.test/sponsor",
		BannerFile: "00_협찬배너.png"}
	if len(d.Blocks) != 7 || d.Blocks[0] != want || d.Blocks[1] != blocks.SponsorBlock("지어낸 협찬처 문구", "https://example.test/sponsor") {
		t.Fatalf("draft = %+v", d.Blocks)
	}
	for _, b := range d.Blocks[2:] {
		if b.Type == blocks.TypeSponsorBanner {
			t.Fatalf("the writer's banner must go: %+v", d.Blocks)
		}
	}
	if !strings.Contains(e.gen.reqs[0].Prompt, "협찬처 배너(sponsorBanner 블록)도 서버가") {
		t.Fatal("the writer must be told the server puts the banner")
	}

	/* The owner drags the banner to the end: it goes back on top. */
	moved := append(append([]blocks.Block{}, d.Blocks[1:]...), d.Blocks[0])
	got, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: d.Title, Blocks: moved})
	if err != nil || got.Blocks[0] != want || len(got.Blocks) != 7 {
		t.Fatalf("edited = %+v %v", got.Blocks, err)
	}
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); err != nil {
		t.Fatal(err)
	}

	x, err := e.svc.Export(ctx, owner, r.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	if !x.SponsorInDraft || x.SponsorText == nil || *x.SponsorText != "지어낸 협찬처 문구" || x.Sponsor == nil || x.Sponsor.Name != "지어낸협찬" ||
		*x.Sponsor.LinkURL != "https://example.test/sponsor" {
		t.Fatalf("export sponsor = %+v %+v", x, x.Sponsor)
	}
	if len(x.Photos) != 3 || x.Photos[0].FileName != "00_협찬배너.png" || x.Photos[0].PhotoID != "" || x.Photos[0].SHA256 != hexSum(bannerBytes) ||
		x.Photos[0].ByteSize != int64(len(bannerBytes)) || x.Photos[0].URL != "/api/v1/yuunnmy/review/sponsors/sponsor-1/banner" ||
		x.Photos[1].FileName != "01_front.jpg" {
		t.Fatalf("export photos = %+v", x.Photos)
	}
}

func TestPhotosZipPutsTheBannerFirst(t *testing.T) {
	z := newZipEnv(t)
	withSponsors(t, z.env)
	z.data["banner"] = bannerBytes
	ctx := context.Background()
	if _, err := z.svc.Update(ctx, owner, z.review.ReviewID, Input{SponsoredYn: str("Y"), SponsorID: raw(`"sponsor-1"`)}); err != nil {
		t.Fatal(err)
	}
	z.draft(DraftDraft, "image:02_noodle.png")
	got, missing := z.entries(t, z.get(owner, "?draftVersion=1"))
	if got != "00_협찬배너.png=banner,01_noodle.png=noodle,02_front.jpg=front,03_side.webp=side" || missing != "" {
		t.Fatalf("zip = %s %q", got, missing)
	}
	if _, err := z.svc.Update(ctx, owner, z.review.ReviewID, Input{SponsoredYn: str("N")}); err != nil {
		t.Fatal(err)
	}
	if got, _ := z.entries(t, z.get(owner, "?draftVersion=1")); strings.Contains(got, "00_") {
		t.Fatalf("a review that is not sponsored has no banner: %s", got)
	}
}

func TestSponsorWithoutBannerHasNoBannerAnywhere(t *testing.T) {
	e := newEnv(t)
	withSponsors(t, e)
	x := e.store.sponsors["sponsor-1"]
	x.BannerObjectKey, x.BannerContentType, x.BannerSize, x.LinkURL = nil, nil, nil, nil
	r := confirmed(t, e, "Y")
	ctx := context.Background()
	d, _ := e.store.ConfirmedDraft(ctx, r.ReviewID)
	if d.Blocks[0] != blocks.SponsorBlock(blocks.DefaultSponsorText, "") {
		t.Fatalf("a review without a sponsor opens with the notice: %+v", d.Blocks[0])
	}
	out, err := e.svc.Export(ctx, owner, r.ReviewID)
	if err != nil || out.Sponsor != nil || len(out.Photos) != 2 || !out.SponsorInDraft {
		t.Fatalf("export = %+v %v", out, err)
	}
}
