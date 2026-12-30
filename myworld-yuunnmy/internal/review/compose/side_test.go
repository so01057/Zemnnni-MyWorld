package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* sideBrief is plannedBrief with a made-up side dish photo uploaded last. */
func sideBrief() blocks.Brief {
	b := plannedBrief()
	b.Photos = append(b.Photos, blocks.Photo{File: "06_f.jpg", JPEG: []byte{6},
		Seen: &blocks.PhotoInsight{Kind: blocks.KindSide, Score: 4, Confidence: 0.9, Note: "나물 세 접시"}})
	b.Plan, b.PlanNote = blocks.BuildPlan(b.Photos, b.Menus)
	return b
}

/* The parts of a made-up draft of sideBrief, one for each slot of its plan and the last words. */
var (
	partFront = textBlock("가게 앞 간판이 밝아서 멀리서도 보였어요") + `,{"type":"image","file":"02_b.jpg"}`
	partBoard = textBlock("메뉴판은 벽에 크게 붙어 있었어요") + `,{"type":"image","file":"05_e.jpg"},` +
		`{"type":"text","html":"` + strings.ReplaceAll(listHTML, `"`, `\"`) + `"}`
	partSide     = textBlock("기본 반찬으로 나물 세 접시가 먼저 나왔어요") + `,{"type":"image","file":"06_f.jpg"}`
	partNoodle   = textBlock("지어낸 국수는 9,000원이고 국물이 맑았어요") + `,{"type":"image","file":"03_c.jpg"},` + textBlock(deep("지어낸 국수"))
	partDumpling = textBlock("지어낸 만두는 7,000원, 주름이 촘촘했어요") + `,{"type":"image","file":"01_a.jpg"},` + textBlock(deep("지어낸 만두"))
	partEnd      = textBlock("다음에도 또 오고 싶은 곳이었어요 정말 좋았어요")

	sideFirstDraft = draftWith("", partFront, partBoard, partSide, partNoodle, partDumpling, partEnd)
	sideLastDraft  = draftWith("", partFront, partBoard, partNoodle, partDumpling, partSide, partEnd)
)

const (
	sideFirst = "02_b.jpg,05_e.jpg,06_f.jpg,03_c.jpg,01_a.jpg"
	sideLast  = "02_b.jpg,05_e.jpg,03_c.jpg,01_a.jpg,06_f.jpg"
)

/* draftWith is a made-up draft of parts, with more its other fields. */
func draftWith(more string, parts ...string) string {
	return `{"title":"지어낸 식당 후기",` + more + `"blocks":[` + strings.Join(parts, ",") + `],"webFacts":[]}`
}

func photosOf(d blocks.Document) string {
	var out []string
	for _, x := range d.Blocks {
		if blocks.IsPhoto(x.Type) {
			out = append(out, x.File)
		}
	}
	return strings.Join(out, ",")
}

func TestADraftWithTheSideDishesLastIsPutRight(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureWrite: {sideLastDraft}, writer.FeatureRevise: {sideFirstDraft}, editor.FeatureReview: {pass()}}}
	res := run(t, s, sideBrief())
	if got := photosOf(res.Doc); got != sideFirst {
		t.Fatalf("photos = %s, want %s", got, sideFirst)
	}
	if fixes := strings.Join(res.Report.Plan.Fixes, "\n"); !strings.Contains(fixes, "(작가 순서 1→2→4→5→3)") {
		t.Fatalf("fixes = %q", fixes)
	}
	if h := res.Report.History[0]; !strings.Contains(strings.Join(h.FailedChecks, ","), blocks.CheckPhotoPlanText) {
		t.Fatalf("the words left behind must be sent back: %+v", h)
	}
	if !strings.Contains(s.reqs[0].Prompt, `칸 3 밑반찬 · 사진 블록 {"type":"image","file":"06_f.jpg"}`) {
		t.Fatalf("writer prompt:\n%s", s.reqs[0].Prompt)
	}
	if !res.Report.Passed || res.Report.Rounds != 1 {
		t.Fatalf("report = %+v", res.Report)
	}
}

/* The writer, the editor and a rewrite read the same order, plan or no plan; a vlog reads none of it. */
func TestTheOrderRuleIsTheSameEverywhereButInAVlog(t *testing.T) {
	c := blocks.Concept{}
	if !strings.Contains(writer.OrderRule, "외관 → 매장 내부 → 메뉴판 → 밑반찬 → 시킨 메뉴") ||
		!strings.Contains(writer.OrderRule, "말투 가이드의 글 구성과 포스팅 컨셉보다") {
		t.Fatalf("order rule = %s", writer.OrderRule)
	}
	answers := func(first string) *script {
		return &script{answers: map[string][]string{first: {goodDraft}, writer.FeatureRevise: {goodDraft}, writer.FeatureMenus: {goodDraft},
			editor.FeatureReview: {pass()}}}
	}
	s := answers(writer.FeatureFeedback)
	if _, err := runFeedback(s, fivePhotos(), Report{}); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]string{"writer": writer.System(c, 0), "editor": editor.System(c), "rewrite": s.reqs[0].System + s.reqs[0].Prompt} {
		if !strings.Contains(p, writer.OrderRule) {
			t.Errorf("%s lacks the order rule", name)
		}
	}
	v := answers(writer.FeatureWrite)
	run(t, v, vlogBrief())
	for _, r := range v.reqs {
		if p := r.System + r.Prompt; strings.Contains(p, writer.OrderRule) || strings.Contains(p, blocks.KindSide) {
			t.Errorf("%s of a vlog reads the store order:\n%s", r.Feature, p)
		}
	}
}

func feedbackOn(t *testing.T, s *script, base string, prev Report, fb FeedbackRun) Result {
	t.Helper()
	d, err := writer.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	res, err := RunFeedback(context.Background(), writer.New(s, "m", 0), editor.New(s, "m", 0), sideBrief(), d, prev, fb)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

/* feedbackScript answers a feedback run: the rewrite, then fix for every fix. */
func feedbackScript(rewrite, fix string) *script {
	return &script{answers: map[string][]string{writer.FeatureFeedback: {rewrite}, writer.FeatureRevise: {fix},
		editor.FeatureReview: {passFeedback(true, "지어낸 판단")}}}
}

/*
A rewrite of an old draft takes the new order. A feedback that asks for another order wins, and the
next version keeps it though its feedback says nothing of the order.
*/
func TestAFeedbackTakesTheOrderAndTheOwnersOrderWins(t *testing.T) {
	res := feedbackOn(t, feedbackScript(sideLastDraft, sideFirstDraft), sideLastDraft, Report{},
		FeedbackRun{FromVersion: 1, LatestVersion: 1, Feedback: "말투를 부드럽게"})
	if got := photosOf(res.Doc); got != sideFirst || res.Report.OwnerFeedback.SlotOrder != nil {
		t.Fatalf("photos = %s, order = %v", got, res.Report.OwnerFeedback.SlotOrder)
	}

	asked := draftWith(`"slotOrder":["외관","메뉴판","지어낸 국수","지어낸 만두","밑반찬"],`, partFront, partBoard, partNoodle, partDumpling, partSide, partEnd)
	res = feedbackOn(t, feedbackScript(asked, sideLastDraft), sideFirstDraft, Report{},
		FeedbackRun{FromVersion: 1, LatestVersion: 1, Feedback: "밑반찬은 맨 뒤로"})
	kept := res.Report.OwnerFeedback.SlotOrder
	if got := photosOf(res.Doc); got != sideLast || strings.Join(kept, ",") != "외관,메뉴판,지어낸 국수,지어낸 만두,밑반찬" || !res.Report.Passed {
		t.Fatalf("photos = %s, order = %v, checks = %+v", got, kept, res.Report.Checks)
	}

	res = feedbackOn(t, feedbackScript(sideFirstDraft, sideLastDraft), sideLastDraft, Report{},
		FeedbackRun{FromVersion: 2, LatestVersion: 2, Feedback: "말투를 부드럽게", SlotOrder: kept})
	if got := photosOf(res.Doc); got != sideLast || len(res.Report.OwnerFeedback.SlotOrder) != 5 {
		t.Fatalf("the next version must keep the owner's order: %s, %v", got, res.Report.OwnerFeedback.SlotOrder)
	}
}

/* A draft the owner edited keeps its order, and the writer is told so. */
func TestAnEditedDraftKeepsItsSideDishesWhereTheOwnerPutThem(t *testing.T) {
	s := feedbackScript(sideLastDraft, sideLastDraft)
	res := feedbackOn(t, s, sideLastDraft, Report{EditedByOwner: true}, FeedbackRun{FromVersion: 1, LatestVersion: 1, Feedback: "말투를 부드럽게"})
	if got := photosOf(res.Doc); got != sideLast {
		t.Fatalf("photos = %s, want the owner's %s", got, sideLast)
	}
	if !strings.Contains(s.reqs[0].Prompt, "주인이 직접 고친 초안이다") {
		t.Fatalf("prompt:\n%s", s.reqs[0].Prompt)
	}
}
