package reviews

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/vision"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* Made-up vlog bodies: no real topic, place or address. */
const (
	harborJSON = `{"name":"지어낸 항구","roadAddress":"지어낸시 가상구 지어낸로 12"}`
	cafeJSON   = `{"name":"가상 카페","roadAddress":"지어낸시 가상구 허구길 3"}`
	branchJSON = `{"name":"가상 카페","address":"지어낸시 허구구 가상동 7-1"}`
)

func vlogBody(extra string) string {
	return `{"postType":"VLOG","storeName":"가상 항구에서 보낸 하루","points":["바람이 셌다"],"conceptId":"concept-v2"` + extra + `}`
}

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var re *response.Error
	if !errors.As(err, &re) {
		t.Fatalf("err = %v, want a response error", err)
	}
	return re.Fields
}

func TestPostTypeOnCreate(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	old := create(t, e, "N")
	if old.PostType != blocks.PostReview || old.Places == nil || len(old.Places) != 0 {
		t.Fatalf("a request without postType is a store review: %+v", old)
	}
	var many []string
	for i := range MaxPlaces + 1 {
		many = append(many, fmt.Sprintf(`{"name":"가상 장소 %d"}`, i))
	}
	for name, c := range map[string]struct {
		body, field string
	}{
		"no place, no dish":        {vlogBody(""), ""},
		"none said":                {vlogBody(`,"place":null,"places":null,"menus":[]`), ""},
		"three, two of one name":   {vlogBody(`,"places":[` + harborJSON + `,` + cafeJSON + `,` + branchJSON + `]`), ""},
		"ten":                      {vlogBody(`,"places":[` + strings.Join(many[:MaxPlaces], ",") + `]`), ""},
		"eleven":                   {vlogBody(`,"places":[` + strings.Join(many, ",") + `]`), "places"},
		"the same place twice":     {vlogBody(`,"places":[` + cafeJSON + `,` + harborJSON + `,` + cafeJSON + `]`), "places"},
		"a null place":             {vlogBody(`,"places":[null]`), "places"},
		"a place without a name":   {vlogBody(`,"places":[{"name":" "}]`), "places"},
		"places that are no list":  {vlogBody(`,"places":` + harborJSON), "places"},
		"place on a vlog":          {vlogBody(`,"place":` + harborJSON), "place"},
		"places on a store review": {`{"storeName":"지어낸 식당","points":["a"],"menus":[{"name":"가상 국수"}],"conceptId":"concept-v2","places":[` + harborJSON + `]}`, "places"},
		"a store review's no dish": {`{"postType":"REVIEW","storeName":"지어낸 식당","points":["a"],"conceptId":"concept-v2"}`, "menus"},
		"a vlog without a topic":   {`{"postType":"VLOG","points":["a"],"conceptId":"concept-v2"}`, "storeName"},
		"an unknown type":          {`{"postType":"vlog","storeName":"a","points":["a"],"menus":[{"name":"b"}],"conceptId":"concept-v2"}`, "postType"},
		"twenty-one dishes":        {vlogBody(`,"menus":[` + strings.TrimSuffix(strings.Repeat(`{"name":"a"},`, 21), ",") + `]`), "menus"},
	} {
		r, _, err := e.svc.Create(ctx, owner, bodyOf(t, c.body))
		if c.field == "" {
			if err != nil || r.PostType != blocks.PostVlog || r.Place != nil || r.Places == nil || r.Menus == nil {
				t.Errorf("%s: %+v, %v", name, r, err)
			}
			continue
		}
		if err == nil || fieldsOf(t, err)[c.field] == "" {
			t.Errorf("%s: err = %v, want 400 on %s", name, err, c.field)
		}
	}
	_, _, err := e.svc.Create(ctx, owner, bodyOf(t, `{"postType":"VLOG","points":["a"],"conceptId":"concept-v2"}`))
	if msg := fieldsOf(t, err)["storeName"]; !strings.Contains(msg, "주제") {
		t.Errorf("a vlog's topic is asked for in its words: %q", msg)
	}
}

func TestPostTypeChanges(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := create(t, e, "N")
	patch := func(body string) (Review, error) { return e.svc.Update(ctx, owner, r.ReviewID, bodyOf(t, body)) }
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("a.jpg", jpegBytes))); err != nil {
		t.Fatal(err)
	}
	photo := e.store.photos[r.ReviewID][0].PhotoID
	if err := e.store.SaveAnalysis(ctx, r.ReviewID, photo, vision.Analysis{Kind: "food"}); err != nil {
		t.Fatal(err)
	}
	if _, err := patch(`{"place":` + harborJSON + `}`); err != nil {
		t.Fatal(err)
	}
	if got, err := patch(`{"postType":"REVIEW"}`); err != nil || got.Photos[0].Analysis == nil || got.Place == nil {
		t.Fatalf("the same type changes nothing: %+v, %v", got, err)
	}
	got, err := patch(`{"postType":"VLOG"}`)
	if err != nil || got.PostType != blocks.PostVlog || got.Place != nil || len(got.Places) != 1 || got.Places[0].Name != "지어낸 항구" {
		t.Fatalf("to a vlog: %+v, %v", got, err)
	}
	if got.Photos[0].Analysis != nil {
		t.Error("the photos are read again for the new type")
	}
	if got, err = patch(`{"places":[` + harborJSON + `,` + cafeJSON + `],"menus":[]}`); err != nil || len(got.Places) != 2 || len(got.Menus) != 0 {
		t.Fatalf("two places, no dish: %+v, %v", got, err)
	}
	if got, err = patch(`{"storeName":"새 주제"}`); err != nil || len(got.Places) != 2 {
		t.Fatalf("no key keeps the places: %+v, %v", got, err)
	}
	if _, err = patch(`{"postType":"REVIEW","menus":[{"name":"가상 국수"}]}`); code(t, err) != "REVIEW047" {
		t.Fatalf("two places do not fit a store review: %v", err)
	}
	if _, err = patch(`{"places":[` + cafeJSON + `]}`); err != nil {
		t.Fatal(err)
	}
	if _, err = patch(`{"postType":"REVIEW"}`); fieldsOf(t, err)["menus"] == "" {
		t.Fatalf("a store review needs a dish: %v", err)
	}
	if got, err = patch(`{"postType":"REVIEW","menus":[{"name":"가상 국수"}]}`); err != nil || got.Place == nil || got.Place.Name != "가상 카페" || len(got.Places) != 0 {
		t.Fatalf("back to a store review: %+v, %v", got, err)
	}

	e.store.reviews[r.ReviewID].DraftingYn = "Y"
	if _, err = patch(`{"postType":"VLOG"}`); !errors.Is(err, ErrPostTypeDrafting) {
		t.Fatalf("while drafting: %v", err)
	}
	e.store.reviews[r.ReviewID].DraftingYn = "N"
	d := draftOnce(t, e, r.ReviewID)
	if _, err = patch(`{"postType":"VLOG"}`); !errors.Is(err, ErrPostTypeDrafted) {
		t.Fatalf("with a draft: %v", err)
	}
	if _, err = patch(`{"postType":"REVIEW","storeName":"새 이름"}`); err != nil {
		t.Fatalf("saying the same type with a draft is fine: %v", err)
	}
	if _, err := e.svc.DeleteDraft(ctx, owner, r.ReviewID, d.Version); err != nil {
		t.Fatal(err)
	}
	if _, err = patch(`{"postType":"VLOG"}`); err != nil {
		t.Fatalf("after its only draft was deleted: %v", err)
	}
}

/* exifJPEG is madeUpJPEG with an Exif segment: taken at the given time, at a made-up spot north 11 degrees 22 minutes 33. */
func exifJPEG(taken string) []byte {
	be := binary.BigEndian
	u16 := func(b []byte, vs ...uint16) []byte {
		for _, v := range vs {
			b = be.AppendUint16(b, v)
		}
		return b
	}
	entry := func(b []byte, tag, kind uint16, n, v uint32) []byte {
		return be.AppendUint32(be.AppendUint32(u16(b, tag, kind), n), v)
	}
	b := be.AppendUint32(u16([]byte("MM"), 42), 8)
	b = u16(b, 2)
	b = entry(b, 0x8769, 4, 1, 38)
	b = entry(b, 0x8825, 4, 1, 56)
	b = be.AppendUint32(b, 0)
	b = entry(u16(b, 1), 0x9003, 2, 20, 98)
	b = be.AppendUint32(b, 0)
	b = entry(u16(b, 1), 2, 5, 3, 74)
	b = be.AppendUint32(b, 0)
	for _, v := range []uint32{11, 1, 22, 1, 33, 1} {
		b = be.AppendUint32(b, v)
	}
	b = append(b, taken+"\x00"...)
	seg := append([]byte("Exif\x00\x00"), b...)
	img := madeUpJPEG(1600, 1200)
	out := append([]byte{}, img[:2]...)
	out = u16(append(out, 0xFF, 0xE1), uint16(len(seg)+2))
	return append(append(out, seg...), img[2:]...)
}

/* sceneAnswer is a made-up reading of the photos as scenes of a day. */
func sceneAnswer(ids ...string) string {
	var xs []string
	for i, id := range ids {
		xs = append(xs, fmt.Sprintf(`{"id":"%s","kind":"other","menu":null,"confidence":0.3,"score":4,"note":"장면 %d"}`, id, i+1))
	}
	return `{"photos":[` + strings.Join(xs, ",") + `]}`
}

/*
The whole way of a vlog with no dish: upload, the times read, the analysis for a vlog, the draft in
the order taken with a card per place, feedback, confirm and export. Nothing answered or logged
holds where a photo was taken.
*/
func TestAVlogFromUploadToExport(t *testing.T) {
	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)

	e := newEnv(t)
	ctx := context.Background()
	in := bodyOf(t, vlogBody(`,"places":[`+harborJSON+`,`+cafeJSON+`]`))
	in.SponsorCode = jsonText(madeUpCode)
	r, _, err := e.svc.Create(ctx, owner, in)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("late.jpg", exifJPEG("2026:05:17 18:00:00")),
		part("early.jpg", exifJPEG("2026:05:17 09:00:00")), part("zero.jpg", exifJPEG("0000:00:00 00:00:00"))))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range ps {
		ids = append(ids, p.PhotoID)
	}
	if ps[0].TakenAt == nil || ps[0].TakenAt.Hour() != 18 || ps[1].TakenAt == nil || ps[2].TakenAt != nil {
		t.Fatalf("taken at = %v %v %v", ps[0].TakenAt, ps[1].TakenAt, ps[2].TakenAt)
	}
	e.gen.analysis = sceneAnswer(ids...)
	e.gen.draft = `{"title":"바람 불던 날","blocks":[{"type":"text","html":"<p>방파제를 따라 걸었어요</p>"},{"type":"image","file":"02_early.jpg"},` +
		`{"type":"place","name":"지어낸 항구"},{"type":"text","html":"<p>해가 기울 무렵 창가에 앉아 길게 들어오는 빛을 한참 바라봤어요</p>"},{"type":"image","file":"01_late.jpg"},{"type":"text","html":"<p>바람이 셌던 날이에요. 물결이 난간까지 튀어 올라 한 걸음 물러섰어요</p>"},{"type":"image","file":"03_zero.jpg"}],` +
		`"feedbackNote":"고침"}`
	d := draftOnce(t, e, r.ReviewID)

	w := e.gen.first(writer.FeatureWrite)
	early, late := strings.LastIndex(w.Prompt, "02_early.jpg"), strings.LastIndex(w.Prompt, "01_late.jpg")
	if early < 0 || late < early || !strings.Contains(w.Prompt, "09:00") {
		t.Errorf("the writer gets the day in order (early at %d, late at %d):\n%s", early, late, w.Prompt)
	}
	if len(w.Images) != 3 || !strings.Contains(w.Images[0].Label, "02_early.jpg") {
		t.Errorf("images = %d", len(w.Images))
	}
	if !strings.Contains(e.gen.first(vision.FeatureAnalyze).System, "그날의 장면") {
		t.Error("the photos are read as scenes")
	}
	if e.gen.count(vision.FeatureMenuboard) != 0 {
		t.Error("a vlog reads no menu board")
	}
	var types []string
	for _, b := range d.Blocks {
		types = append(types, b.Type+b.Name)
	}
	want := "sponsorBanner text image place지어낸 항구 text image text image place가상 카페"
	if got := strings.Join(types, " "); got != want || !d.Report.Passed {
		t.Fatalf("blocks = %s, want %s; remaining %v", got, want, d.Report.Remaining)
	}

	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: "바람 이야기를 더"}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	edited := append([]blocks.Block{d.Blocks[8]}, d.Blocks[1:8]...)
	d, err = e.svc.UpdateDraft(ctx, owner, r.ReviewID, 2, DraftInput{Title: "고친 제목", Blocks: edited})
	if err != nil {
		t.Fatal(err)
	}
	if d.Blocks[1].Name != "가상 카페" || d.Blocks[4].Name != "지어낸 항구" {
		t.Fatalf("the owner's cards stay where they put them: %+v", d.Blocks)
	}
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 2); err != nil {
		t.Fatal(err)
	}
	x, err := e.svc.Export(ctx, owner, r.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(x)
	for _, want := range []string{`"postType":"VLOG"`, `"place":null`, `"menus":[]`, `"places":[{"name":"지어낸 항구"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("no %s in the export: %s", want, raw)
		}
	}
	got, _ := e.svc.Get(ctx, owner, r.ReviewID)
	review, _ := json.Marshal(got)
	for _, no := range []string{"gps", "latitude", "2026:05:17"} {
		if strings.Contains(strings.ToLower(string(raw)+string(review)+logs.String()), strings.ToLower(no)) {
			t.Errorf("%s is answered or logged", no)
		}
	}
	for _, want := range []string{`"takenAt":"2026-05-17T18:00:00"`, `"takenAt":null`} {
		if !strings.Contains(string(review), want) {
			t.Errorf("no %s in the review: %s", want, review)
		}
	}
	if s := string(raw) + logs.String(); strings.Contains(s, "takenAt") || strings.Contains(s, "2026-05-17T") {
		t.Error("the export or a log holds when a photo was taken")
	}
	if _, err := e.svc.DeleteReview(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
}

/* An analysis a run made for the old type may land after the type changed; the draft reads the photo again. */
func TestAnAnalysisOfTheOtherTypeIsNotUsed(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r, _, err := e.svc.Create(ctx, owner, bodyOf(t, vlogBody("")))
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("a.jpg", madeUpJPEG(1600, 1200))))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.SaveAnalysis(ctx, r.ReviewID, ps[0].PhotoID, vision.Analysis{Kind: "food", Score: 5, Note: "면이 굵음"}); err != nil {
		t.Fatal(err)
	}
	draftOnce(t, e, r.ReviewID)
	if e.gen.count(vision.FeatureAnalyze) != 1 {
		t.Errorf("analysis calls = %d", e.gen.count(vision.FeatureAnalyze))
	}
	if strings.Contains(e.gen.first(writer.FeatureWrite).Prompt, "면이 굵음") {
		t.Error("the store review's reading reached a vlog's writer")
	}
}

/*
A store review turned into a vlog keeps its category and location saved, but the vlog's screen shows
neither, so no draft uses them: not the writer, the editor, the tags or the choice of past posts, for
a first draft and one made from feedback. Turned back, the store review uses both again.
*/
func TestAVlogDoesNotUseWhatItsScreenHides(t *testing.T) {
	const category, location = "숨은분류", "숨은동네"
	e := newEnv(t)
	ctx := context.Background()
	e.store.posts = []post.Post{{LogNo: "1", CategoryNo: "다른분류"}, {LogNo: "2", CategoryNo: category}, {LogNo: "3", CategoryNo: category}}
	r := create(t, e, "N")
	patch := func(body string) Review {
		t.Helper()
		got, err := e.svc.Update(ctx, owner, r.ReviewID, bodyOf(t, body))
		if err != nil {
			t.Fatal(err)
		}
		if got.Category == nil || *got.Category != category || got.Location == nil || *got.Location != location {
			t.Fatalf("both stay saved: category %v, location %v", got.Category, got.Location)
		}
		return got
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", madeUpJPEG(1600, 1200)))); err != nil {
		t.Fatal(err)
	}
	/* used is whether the calls made since the last look, or the draft's tags, hold the category and the location. */
	used := func(d Draft, feature string) (cat, loc bool) {
		t.Helper()
		if e.gen.count(feature) == 0 || e.gen.count(editor.FeatureReview) == 0 {
			t.Fatal("the writer and the editor must both be asked")
		}
		all := strings.Join(d.Tags, " ")
		for _, q := range e.gen.reqs {
			all += q.System + q.Prompt
		}
		e.gen.reqs = nil
		return strings.Contains(all, category), strings.Contains(all, location)
	}
	examples := func() string { return e.gen.first(writer.FeatureWrite).Prompt }

	patch(`{"postType":"VLOG","category":"` + category + `","location":"` + location + `"}`)
	d := draftOnce(t, e, r.ReviewID)
	if !strings.Contains(examples(), "=== 글 1 ===") {
		t.Error("a vlog picks its past posts from every category")
	}
	if cat, loc := used(d, writer.FeatureWrite); cat || loc {
		t.Errorf("a vlog's first draft uses category %v, location %v", cat, loc)
	}
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: "바람 이야기를 더"}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	d, err := e.svc.Draft(ctx, owner, r.ReviewID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if cat, loc := used(d, writer.FeatureFeedback); cat || loc {
		t.Errorf("a vlog's draft from feedback uses category %v, location %v", cat, loc)
	}

	for v := 1; v <= 2; v++ {
		if _, err := e.svc.DeleteDraft(ctx, owner, r.ReviewID, v); err != nil {
			t.Fatal(err)
		}
	}
	patch(`{"postType":"REVIEW"}`)
	d = draftOnce(t, e, r.ReviewID)
	if strings.Contains(examples(), "=== 글 1 ===") {
		t.Error("a store review picks its past posts from its category")
	}
	if cat, loc := used(d, writer.FeatureWrite); !cat || !loc {
		t.Errorf("back to a store review: category %v, location %v", cat, loc)
	}
}

func TestAVlogsNotificationsSaySo(t *testing.T) {
	s := draftSubject{reviewID: "01JTESTREVIEWNOTIFY0000001", owner: "user-test", storeName: "가상 항구에서 보낸 하루", postType: blocks.PostVlog}
	if ev := draftDoneEvent(s, 1); ev.Title != "vlog 초안이 완성됐어요" || ev.Body != s.storeName {
		t.Errorf("done = %q %q", ev.Title, ev.Body)
	}
	if ev := draftFailedEvent(s); ev.Title != "vlog 초안을 만들지 못했어요" {
		t.Errorf("failed = %q", ev.Title)
	}
}
