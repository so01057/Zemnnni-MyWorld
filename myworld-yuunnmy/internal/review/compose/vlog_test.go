package compose

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* vlogBrief is a made-up day: a harbour and a café, four photos, no dish. */
func vlogBrief() blocks.Brief {
	b := brief(false)
	b.PostType, b.StoreName, b.Category = blocks.PostVlog, "가상 항구에서 보낸 하루", "일상"
	b.Points = []string{"바람이 셌다", "친구 둘과 걸었다", "카페 창가에 오래 앉아 있었다"}
	b.Places = []blocks.Place{{Name: "지어낸 항구", RoadAddress: "지어낸시 가상구 지어낸로 12"}, {Name: "가상 카페", RoadAddress: "지어낸시 가상구 허구길 3"}}
	photo := func(file, kind, note string, hour, minute int) blocks.Photo {
		at := time.Date(2026, 5, 17, hour, minute, 0, 0, time.UTC)
		return blocks.Photo{File: file, JPEG: []byte{1}, TakenAt: &at,
			Seen: &blocks.PhotoInsight{Kind: kind, Score: 4, Confidence: 0.4, Note: note}}
	}
	b.Photos = []blocks.Photo{
		photo("01_a.jpg", blocks.KindExterior, "흐린 하늘 아래 방파제를 걷는 일행의 뒷모습", 10, 5),
		photo("02_b.jpg", blocks.KindExterior, "바람에 흔들리는 깃발과 묶인 배", 10, 20),
		photo("03_c.jpg", blocks.KindInterior, "창가 자리에 비친 오후 빛", 14, 10),
		photo("04_d.jpg", blocks.KindFood, "김이 오르는 잔을 든 손", 14, 15),
	}
	b.Plan, b.PlanNote = b.BuildPlan()
	return b
}

const vlogDraft = `{"title":"바람 불던 날의 항구","blocks":[{"type":"text","html":"<p>방파제 위로 바람이 셌어요. 앞서 걷는 뒷모습만 따라갔어요</p>"},` +
	`{"type":"imageGroup","files":["01_a.jpg","02_b.jpg"]},{"type":"text","html":"<p>깃발이 쉬지 않고 흔들렸어요</p>"},{"type":"place","name":"지어낸 항구"},` +
	`{"type":"text","html":"<p>골목을 나와 창가에 앉았어요. 빛이 길게 들어왔어요</p>"},{"type":"image","file":"03_c.jpg"},` +
	`{"type":"text","html":"<p>잔을 감싸 쥐고 김이 오르는 걸 보며 한참을 앉아 있었어요</p>"},{"type":"image","file":"04_d.jpg"}],"tags":["지어낸시맛집","가상항구"]}`

func TestAVlogIsWrittenWithoutDishes(t *testing.T) {
	b := vlogBrief()
	s := &script{answers: map[string][]string{writer.FeatureWrite: {vlogDraft}, editor.FeatureReview: {pass()}}}
	res := run(t, s, b)
	if got := strings.Join(s.features(), " "); got != writer.FeatureWrite+" "+editor.FeatureReview {
		t.Fatalf("calls = %s (no dish to fill, nothing to fix): %+v", got, res.Report.Remaining)
	}
	if !res.Report.Passed || len(res.Report.MissingMenus) != 0 {
		t.Fatalf("report = %+v", res.Report)
	}
	for _, f := range res.Report.Checks {
		if strings.Contains(f.Code, "MENU") || f.Code == blocks.CheckPriceSource {
			t.Errorf("%s is no check of a day without dishes", f.Code)
		}
	}
	var cards []string
	for i, x := range res.Doc.Blocks {
		if x.Type == blocks.TypePlace {
			cards = append(cards, fmt.Sprintf("%d %s %s", i, x.Name, x.Address))
		}
	}
	if want := fmt.Sprintf("[3 지어낸 항구 지어낸시 가상구 지어낸로 12 %d 가상 카페 지어낸시 가상구 허구길 3]", len(res.Doc.Blocks)-1); fmt.Sprint(cards) != want {
		t.Fatalf("cards = %v, want %s", cards, want)
	}
	for _, x := range res.Tags {
		if strings.Contains(x, "맛집") {
			t.Errorf("tag %s", x)
		}
	}
	w, e := s.reqs[0], s.reqs[1]
	if w.WebSearch != 3 {
		t.Errorf("a vlog with places may search 3 times in all, got %d", w.WebSearch)
	}
	for _, no := range []string{"MENU_DEPTH", "## 시킨 메뉴", "맛집 리뷰"} {
		if strings.Contains(w.System+w.Prompt+e.System+e.Prompt, no) {
			t.Errorf("a vlog's prompts say %q", no)
		}
	}
}

/* The owner's two writing rules reach the writer and the editor of a vlog, and a made-up distance goes back to be fixed. */
func TestAVlogKeepsTheOwnersWritingRules(t *testing.T) {
	far := strings.Replace(vlogDraft, "골목을 나와", "역에서 300m 떨어진", 1)
	s := &script{answers: map[string][]string{writer.FeatureWrite: {far}, writer.FeatureRevise: {vlogDraft}, editor.FeatureReview: {pass(), pass()}}}
	res := run(t, s, vlogBrief())
	if got := strings.Join(s.features(), " "); got != writer.FeatureWrite+" "+editor.FeatureReview+" "+writer.FeatureRevise+" "+editor.FeatureReview || !res.Report.Passed {
		t.Errorf("calls = %s, remaining %v", got, res.Report.Remaining)
	}
	for _, r := range s.reqs[:2] {
		for _, want := range []string{"걸어서 몇 분", "미터·킬로미터 거리", "실제로 걷거나 움직인 거리", "포스터·안내문·간판 글씨·식기"} {
			if !strings.Contains(r.System, want) {
				t.Errorf("%s does not say %q", r.Feature, want)
			}
		}
	}
}

func TestAVlogWithoutPlacesDoesNotSearch(t *testing.T) {
	b := vlogBrief()
	b.Places = nil
	b.ExtraRequest = "바람 이야기를 더"
	s := &script{answers: map[string][]string{writer.FeatureWrite: {vlogDraft}, editor.FeatureReview: {pass()}}}
	res := run(t, s, b)
	if s.reqs[0].WebSearch != 0 {
		t.Errorf("searches = %d", s.reqs[0].WebSearch)
	}
	for _, x := range res.Doc.Blocks {
		if x.Type == blocks.TypePlace {
			t.Errorf("a card without a place: %+v", x)
		}
	}
}

/* A dish the owner gave must be named once, but never gets the store review's own filling call. */
func TestAVlogNamesTheDishesItWasGiven(t *testing.T) {
	b := vlogBrief()
	b.Menus = []blocks.Menu{{Name: "지어낸 라떼"}}
	fixed := strings.Replace(vlogDraft, "잔을 감싸", "지어낸 라떼 잔을 감싸", 1)
	s := &script{answers: map[string][]string{writer.FeatureWrite: {vlogDraft}, writer.FeatureRevise: {fixed}, editor.FeatureReview: {pass()}}}
	res := run(t, s, b)
	for _, f := range s.features() {
		if f == writer.FeatureMenus {
			t.Errorf("a vlog has no dish filling call: %v", s.features())
		}
	}
	if !res.Report.Passed {
		t.Errorf("remaining = %v", res.Report.Remaining)
	}
}

func TestAVlogIsRewrittenFromFeedback(t *testing.T) {
	b := vlogBrief()
	b.SponsorCode = madeUpCode
	base, err := writer.Parse(vlogDraft)
	if err != nil {
		t.Fatal(err)
	}
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {strings.TrimSuffix(vlogDraft, "}") + `,"feedbackNote":"고침"}`}, editor.FeatureReview: {pass()}}}
	res, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "e", 0), b, base, Report{}, FeedbackRun{FromVersion: 1, LatestVersion: 1, Feedback: "바람 이야기를 더"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Doc.Blocks[0].Type != blocks.TypeSponsorBanner {
		t.Errorf("the sponsor code stays on top: %+v", res.Doc.Blocks[0])
	}
	if strings.Contains(s.reqs[0].Prompt+s.reqs[0].System, "시킨 메뉴 목록에 없는 가격") {
		t.Error("the store review's feedback rules are in a vlog's prompt")
	}
}

/* mixedBrief is vlogBrief with two photos nobody knows the time of among the four. */
func mixedBrief() blocks.Brief {
	b := vlogBrief()
	unknown := func(file, kind, note string) blocks.Photo {
		return blocks.Photo{File: file, JPEG: []byte{1}, Seen: &blocks.PhotoInsight{Kind: kind, Score: 4, Confidence: 0.4, Note: note}}
	}
	b.Photos = append(b.Photos, unknown("05_e.jpg", blocks.KindExterior, "난간에 부딪혀 튀어 오르는 물결"), unknown("06_f.jpg", blocks.KindInterior, "창가 자리에 놓인 빈 의자"))
	b.Plan, b.PlanNote = b.BuildPlan()
	return b
}

/* mixedDraft puts the wave of 05_e by the harbour and the chair of 06_f in the café, not last as planned. */
const mixedDraft = `{"title":"바람 불던 날의 항구","blocks":[{"type":"text","html":"<p>방파제 위로 바람이 셌어요. 앞서 걷는 뒷모습만 따라갔어요</p>"},` +
	`{"type":"imageGroup","files":["01_a.jpg","02_b.jpg"]},{"type":"text","html":"<p>물결이 난간에 부딪혀 하얗게 튀어 올랐어요</p>"},{"type":"image","file":"05_e.jpg"},{"type":"place","name":"지어낸 항구"},` +
	`{"type":"text","html":"<p>골목을 나와 창가에 앉았어요. 빛이 길게 들어왔어요</p>"},{"type":"image","file":"03_c.jpg"},{"type":"text","html":"<p>맞은편 의자는 비어 있었어요. 그대로 두고 앉았어요</p>"},` +
	`{"type":"image","file":"06_f.jpg"},{"type":"text","html":"<p>잔을 감싸 쥐고 김이 오르는 걸 보며 한참을 앉아 있었어요</p>"},{"type":"image","file":"04_d.jpg"},{"type":"place","name":"가상 카페"}]}`

/* A photo without a time stays where the writer put it, and the writer, the editor and the fix all know which ones may move. */
func TestAPhotoWithoutATimeStaysWhereTheStoryIs(t *testing.T) {
	b := mixedBrief()
	s := &script{answers: map[string][]string{writer.FeatureWrite: {mixedDraft}, writer.FeatureRevise: {`{"edits":[]}`}, editor.FeatureReview: {inventedFact(), pass()}}}
	res := run(t, s, b)
	var files []string
	for _, x := range res.Doc.Blocks {
		files = append(files, blocks.PhotoFiles(x)...)
	}
	if got := strings.Join(files, " "); got != "01_a.jpg 02_b.jpg 05_e.jpg 03_c.jpg 06_f.jpg 04_d.jpg" || len(res.Report.Plan.Fixes) != 0 || !res.Report.Passed {
		t.Fatalf("photos = %s, fixes %v, remaining %v", got, res.Report.Plan.Fixes, res.Report.Remaining)
	}
	for _, r := range s.reqs {
		if n := strings.Count(r.Prompt, " · "+writer.FloatingMark+" · 사진 블록"); n != 2 {
			t.Errorf("%s: %d slots may move, want 2", r.Feature, n)
		}
	}
	for _, r := range s.reqs[:2] {
		for _, want := range []string{writer.FloatingMark, "다음 사진은", "되짚는 요약", "포인트에 적힌 때·장소"} {
			if !strings.Contains(r.System, want) {
				t.Errorf("%s does not say %q", r.Feature, want)
			}
		}
	}
}

/* Only a plan with slots that may move lets a fix move them; the owner's own places and their feedback keep every photo. */
func TestOnlyFloatingPhotosMayMoveInAFix(t *testing.T) {
	const may = "사진 블록은 이야기에 맞는 자리로 옮겨도 된다"
	for name, c := range map[string]struct {
		brief func() blocks.Brief
		keep  bool
		want  bool
	}{"mixed": {mixedBrief, false, true}, "every time": {vlogBrief, false, false}, "placed by the owner": {mixedBrief, true, false}} {
		b := c.brief()
		b.KeepPhotos = c.keep
		p, err := writer.RevisePrompt(b, blocks.Document{Title: "t"}, []string{"3번 지적"})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(p, may) != c.want || strings.Contains(p, "사진 블록의 순서는 찍은 순서이니 그대로 둔다") == c.want || strings.Contains(p, "%!") {
			t.Errorf("%s: a fix may move photos: %v, want %v", name, !c.want, c.want)
		}
		b.OwnerFeedback = []string{"바람 이야기를 더"}
		if p, err = writer.FeedbackPrompt(b, blocks.Document{Title: "t"}); err != nil || strings.Contains(p, may) || !strings.Contains(p, "사진 블록의 순서는 찍은 순서이니 그대로 둔다") {
			t.Errorf("%s: the feedback rules changed (%v)", name, err)
		}
	}
}

/* With no time at all the upload order holds, and the writer is told the times are unknown. */
func TestADayWithoutTimesKeepsTheUploadOrder(t *testing.T) {
	b := vlogBrief()
	for i := range b.Photos {
		b.Photos[i].TakenAt = nil
	}
	b.Plan, b.PlanNote = b.BuildPlan()
	p := writer.Prompt(b)
	if strings.Contains(p, writer.FloatingMark) || strings.Count(p, " · "+writer.UnknownTime+" · 사진 블록") != len(b.Plan.Slots) {
		t.Errorf("prompt = %s", p)
	}
	b.Plan = nil
	if p = writer.Prompt(b); strings.Count(p, "찍은 때: 모름") != len(b.Photos) {
		t.Errorf("the list without a plan = %s", p)
	}
}

/* TestVlogPromptText writes the whole prompts of a made-up day, some photos without a time, to VLOG_PROMPT_OUT, for people to read. */
func TestVlogPromptText(t *testing.T) {
	path := os.Getenv("VLOG_PROMPT_OUT")
	if path == "" {
		t.Skip("VLOG_PROMPT_OUT is not set")
	}
	s := &script{answers: map[string][]string{writer.FeatureWrite: {mixedDraft}, writer.FeatureRevise: {`{"edits":[]}`}, editor.FeatureReview: {inventedFact(), pass()}}}
	run(t, s, mixedBrief())
	var out strings.Builder
	for _, r := range s.reqs[:3] {
		fmt.Fprintf(&out, "===== %s: system\n%s\n\n===== %s: prompt\n%s\n\n", r.Feature, r.System, r.Feature, r.Prompt)
	}
	if err := os.WriteFile(path, []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
