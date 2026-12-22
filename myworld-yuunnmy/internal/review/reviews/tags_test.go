package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* field is the field of a 400 answer, failing the test on any other error. */
func field(t *testing.T, err error, name string) {
	t.Helper()
	var re *response.Error
	if !errors.As(err, &re) || re.Code != "COMMON400" || re.Fields[name] == "" {
		t.Fatalf("err = %v, want 400 COMMON400 errors.%s", err, name)
	}
}

/* twoPhotos is a made-up review with two photos and its first generated draft, which uses only the first. */
func twoPhotos(t *testing.T, e env) (Review, []Photo) {
	t.Helper()
	ctx := context.Background()
	r := create(t, e, "N")
	ps, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes), part("noodle.png", pngBytes)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	return r, ps
}

func TestAGeneratedDraftHasTagsAndNoCover(t *testing.T) {
	e := newEnv(t)
	r, _ := twoPhotos(t, e)
	d, err := e.svc.Draft(context.Background(), owner, r.ReviewID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"지어낸식당", "가상국수"}; !slices.Equal(d.Tags, want) || d.CoverPhotoID != nil {
		t.Fatalf("tags = %q, cover = %v; want %q and no cover", d.Tags, d.CoverPhotoID, want)
	}
	raw, _ := json.Marshal(d)
	if !strings.Contains(string(raw), `"coverPhotoId":null`) || !strings.Contains(string(raw), `"tags":[`) {
		t.Fatalf("the view always has both keys: %s", raw)
	}
	for _, b := range d.Blocks {
		if strings.Contains(b.HTML, "#") {
			t.Fatalf("tags are no block: %+v", d.Blocks)
		}
	}
}

/*
A PUT without the keys keeps tags and cover, so an older screen clears neither. With them it sets
the owner's tags (cleaned, 0 to 20) and a cover among the photos the edited blocks use; anything
else is 400 on that field. An edit that takes the cover photo out clears the cover, and so does
deleting the photo.
*/
func TestPutSetsTagsAndCover(t *testing.T) {
	e := newEnv(t)
	r, ps := twoPhotos(t, e)
	ctx := context.Background()
	front, noodle := ps[0].PhotoID, ps[1].PhotoID
	d, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	put := func(in DraftInput) (Draft, error) {
		if in.Title == "" {
			in.Title = d.Title
		}
		if in.Blocks == nil {
			in.Blocks = d.Blocks
		}
		return e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, in)
	}
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }

	got, err := put(DraftInput{Tags: raw(`["#지어낸 국수", "가상구맛집", "지어낸국수"]`), CoverPhotoID: raw(`"` + front + `"`)})
	if err != nil || !slices.Equal(got.Tags, []string{"지어낸국수", "가상구맛집"}) || got.CoverPhotoID == nil || *got.CoverPhotoID != front {
		t.Fatalf("put = %q %v, %v", got.Tags, got.CoverPhotoID, err)
	}
	got, err = put(DraftInput{Title: "고친 제목"})
	if err != nil || got.Title != "고친 제목" || !slices.Equal(got.Tags, []string{"지어낸국수", "가상구맛집"}) || got.CoverPhotoID == nil {
		t.Fatalf("no keys keep both: %q %v, %v", got.Tags, got.CoverPhotoID, err)
	}

	many := make([]string, blocks.MaxTags+1)
	for i := range many {
		many[i] = "태그" + string(rune('가'+i))
	}
	tooMany, _ := json.Marshal(many)
	for _, bad := range []string{`["가"]`, `["#"]`, `"지어낸"`, `[1]`, string(tooMany)} {
		_, err := put(DraftInput{Tags: raw(bad)})
		field(t, err, "tags")
	}
	for _, bad := range []string{`"` + noodle + `"`, `"01JNOPHOTO0000000000000000"`, `3`} {
		_, err := put(DraftInput{CoverPhotoID: raw(bad)})
		field(t, err, "coverPhotoId")
	}
	if got, _ = e.svc.Draft(ctx, owner, r.ReviewID, 1); got.CoverPhotoID == nil || *got.CoverPhotoID != front || len(got.Tags) != 2 {
		t.Fatalf("a refused PUT changes nothing: %q %v", got.Tags, got.CoverPhotoID)
	}

	got, err = put(DraftInput{Tags: raw(`[]`)})
	if err != nil || got.Tags == nil || len(got.Tags) != 0 {
		t.Fatalf("[] clears the tags: %#v, %v", got.Tags, err)
	}
	if got, err = put(DraftInput{Tags: raw(`null`), CoverPhotoID: raw(`null`)}); err != nil || len(got.Tags) != 0 || got.CoverPhotoID != nil {
		t.Fatalf("null clears both: %q %v, %v", got.Tags, got.CoverPhotoID, err)
	}

	withNoodle := append(slices.Clone(d.Blocks), blocks.Block{Type: blocks.TypeImage, File: ps[1].FileName},
		blocks.Block{Type: blocks.TypeText, HTML: "<p>가상 국수 면이 가늘었어요</p>"})
	if got, err = put(DraftInput{Blocks: withNoodle, CoverPhotoID: raw(`"` + noodle + `"`)}); err != nil || got.CoverPhotoID == nil || *got.CoverPhotoID != noodle {
		t.Fatalf("a photo the edit puts in can be the cover: %v, %v", got.CoverPhotoID, err)
	}
	if got, err = put(DraftInput{Blocks: d.Blocks}); err != nil || got.CoverPhotoID != nil {
		t.Fatalf("an edit that takes the cover photo out clears it: %v, %v", got.CoverPhotoID, err)
	}

	if _, err = put(DraftInput{CoverPhotoID: raw(`"` + front + `"`)}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DeletePhoto(ctx, owner, r.ReviewID, front); err != nil {
		t.Fatal(err)
	}
	if got, _ = e.svc.Draft(ctx, owner, r.ReviewID, 1); got.CoverPhotoID != nil {
		t.Fatalf("deleting the cover photo clears the cover: %v", got.CoverPhotoID)
	}
}

/*
A version made from feedback keeps its base's tags and cover when the feedback is not about tags and
the rewrite still uses the cover photo; a rewrite that drops the photo has no cover.
*/
func TestAFeedbackVersionInheritsTagsAndCover(t *testing.T) {
	e := newEnv(t)
	r, ps := twoPhotos(t, e)
	ctx := context.Background()
	d, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if _, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: d.Title, Blocks: d.Blocks,
		Tags: json.RawMessage(`["지어낸국수","주인태그"]`), CoverPhotoID: json.RawMessage(`"` + ps[0].PhotoID + `"`)}); err != nil {
		t.Fatal(err)
	}
	e.gen.draft = rewrittenDraft
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	v2, err := e.svc.Draft(ctx, owner, r.ReviewID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(v2.Tags, []string{"지어낸국수", "주인태그"}) || v2.CoverPhotoID == nil || *v2.CoverPhotoID != ps[0].PhotoID {
		t.Fatalf("v2 tags = %q, cover = %v", v2.Tags, v2.CoverPhotoID)
	}
	if p := e.gen.reqs[len(e.gen.reqs)-1]; !strings.Contains(strings.Join(promptsOf(e), "\n"), "#지어낸국수 #주인태그") {
		t.Fatalf("the writer sees the tags it starts from: %s", p.Prompt)
	}

	e.gen.draft = `{"title":"사진 없는 후기","blocks":[{"type":"text","html":"<p>가상 국수 국물이 맑았어요</p>"}],"tags":["#새 태그"],"feedbackNote":"태그를 바꿨어요."}`
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 2, FeedbackInput{Feedback: "태그를 새 태그로 바꿔 줘"}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	v3, err := e.svc.Draft(ctx, owner, r.ReviewID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(v3.Tags) == 0 || v3.Tags[0] != "새태그" || v3.CoverPhotoID != nil {
		t.Fatalf("v3 tags = %q, cover = %v", v3.Tags, v3.CoverPhotoID)
	}
}

func promptsOf(e env) []string {
	var out []string
	for _, r := range e.gen.reqs {
		out = append(out, r.Prompt)
	}
	return out
}

/*
The export carries the tags and the cover's file name, and with tags its blocks end with one
centred line of hashtags; the saved draft has no such block. A draft without tags exports as before.
*/
func TestExportCarriesTagsAndCover(t *testing.T) {
	e := newEnv(t)
	r, ps := twoPhotos(t, e)
	ctx := context.Background()
	d, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if _, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: d.Title, Blocks: d.Blocks,
		Tags: json.RawMessage(`["지어낸국수","가상구맛집"]`), CoverPhotoID: json.RawMessage(`"` + ps[0].PhotoID + `"`)}); err != nil {
		t.Fatal(err)
	}
	saved, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); err != nil {
		t.Fatal(err)
	}
	out, err := e.svc.Export(ctx, owner, r.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(out.Draft.Tags, []string{"지어낸국수", "가상구맛집"}) || out.Draft.CoverFile == nil || *out.Draft.CoverFile != ps[0].FileName {
		t.Fatalf("export tags = %q, cover = %v", out.Draft.Tags, out.Draft.CoverFile)
	}
	n := len(out.Draft.Blocks)
	if n != len(saved.Blocks)+1 || out.Draft.Blocks[n-1].Type != blocks.TypeText ||
		out.Draft.Blocks[n-1].HTML != `<p style="text-align:center">#지어낸국수 #가상구맛집</p>` {
		t.Fatalf("export blocks end = %+v", out.Draft.Blocks[n-1])
	}
	if again, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1); len(again.Blocks) != len(saved.Blocks) {
		t.Fatal("the saved draft gets no tags block")
	}
	raw, _ := json.Marshal(out.Draft)
	if !strings.Contains(string(raw), `"coverFile":"`+ps[0].FileName+`"`) {
		t.Fatalf("export draft = %s", raw)
	}

	old := newEnv(t)
	r2 := confirmed(t, old, "N")
	old.store.mu.Lock()
	old.store.drafts[r2.ReviewID][0].Tags = nil
	old.store.mu.Unlock()
	out, err = old.svc.Export(ctx, owner, r2.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(out.Draft)
	if out.Draft.Tags == nil || len(out.Draft.Tags) != 0 || out.Draft.CoverFile != nil || out.Draft.CoverZipFile != nil || !strings.Contains(string(raw), `"tags":[],"coverFile":null,"coverZipFile":null`) {
		t.Fatalf("an old draft exports no tags and no cover: %s", raw)
	}
	for _, b := range out.Draft.Blocks {
		if strings.Contains(b.HTML, "#") {
			t.Fatalf("no tags, no tags block: %+v", out.Draft.Blocks)
		}
	}
}

/*
When the draft shows the photos in another order than they were uploaded (here only the second, the
cover), coverFile stays the export name (export.photos and the blocks) and coverZipFile is the same
photo's name in photos.zip, where it is first.
*/
func TestExportCoverZipFileFollowsTheZip(t *testing.T) {
	e := newEnv(t)
	r, ps := twoPhotos(t, e)
	ctx := context.Background()
	d, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	swap := map[string]string{ps[0].FileName: ps[1].FileName, ps[1].FileName: ps[0].FileName}
	reordered := slices.Clone(d.Blocks)
	for i, b := range reordered {
		if b.File != "" {
			if to, ok := swap[b.File]; ok {
				reordered[i].File = to
			}
		}
		if len(b.Files) > 0 {
			reordered[i].Files = slices.Clone(b.Files)
			for j, f := range b.Files {
				if to, ok := swap[f]; ok {
					reordered[i].Files[j] = to
				}
			}
		}
	}
	if _, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: d.Title, Blocks: reordered,
		CoverPhotoID: json.RawMessage(`"` + ps[1].PhotoID + `"`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); err != nil {
		t.Fatal(err)
	}
	out, err := e.svc.Export(ctx, owner, r.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	zip, err := e.svc.PhotosZip(ctx, owner, r.ReviewID, 0)
	if err != nil {
		t.Fatal(err)
	}
	var exportName, zipName string
	for _, p := range out.Photos {
		if p.PhotoID == ps[1].PhotoID {
			exportName = p.FileName
		}
	}
	for _, z := range zip {
		if z.PhotoID == ps[1].PhotoID {
			zipName = z.Name
		}
	}
	if zip[0].PhotoID != ps[1].PhotoID || exportName == zipName {
		t.Fatalf("the draft shows only the second photo, so it comes first: zip %q, export %q", zipName, exportName)
	}
	if out.Draft.CoverFile == nil || *out.Draft.CoverFile != exportName {
		t.Fatalf("coverFile = %v, want the export name %q", out.Draft.CoverFile, exportName)
	}
	if out.Draft.CoverZipFile == nil || *out.Draft.CoverZipFile != zipName {
		t.Fatalf("coverZipFile = %v, want the zip name %q", out.Draft.CoverZipFile, zipName)
	}
	raw, _ := json.Marshal(out.Draft)
	if !strings.Contains(string(raw), `"coverZipFile":"`+zipName+`"`) {
		t.Fatalf("export draft = %s", raw)
	}
}
