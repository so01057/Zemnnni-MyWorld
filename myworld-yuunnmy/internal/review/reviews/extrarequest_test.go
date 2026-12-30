package reviews

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* madeUpRequest is a made-up extra request: no real shop or fact. */
const madeUpRequest = "주차 되는지 찾아서 한 줄 넣어줘\r\n웨이팅 팁 강조"

/* jsonString is s as a JSON string, line breaks escaped. */
func jsonString(s string) json.RawMessage {
	b, _ := json.Marshal(s)
	return b
}

func TestExtraRequestOnPostAndPatch(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	base := func(x json.RawMessage) Input {
		return Input{StoreName: str("지어낸 식당"), Points: &[]string{"가상 국수"}, Menus: &[]blocks.Menu{{Name: "가상 국수"}},
			ConceptID: str("concept-v2"), ExtraRequest: x}
	}
	for name, x := range map[string]json.RawMessage{
		"not a string": raw(`{"text":"x"}`),
		"a number":     raw(`3`),
		"too long":     jsonString(strings.Repeat("가", MaxExtraRequest+1)),
	} {
		if _, _, err := e.svc.Create(ctx, owner, base(x)); code(t, err) != "COMMON400" {
			t.Fatalf("%s: err = %v, want COMMON400", name, err)
		}
	}
	if r, _, err := e.svc.Create(ctx, owner, base(jsonString(strings.Repeat("가", MaxExtraRequest)))); err != nil || len([]rune(*r.ExtraRequest)) != MaxExtraRequest {
		t.Fatalf("%d characters fit: %v", MaxExtraRequest, err)
	}
	if r, _, err := e.svc.Create(ctx, owner, base(nil)); err != nil || r.ExtraRequest != nil {
		t.Fatalf("no key, no request: %+v %v", r.ExtraRequest, err)
	}
	r, _, err := e.svc.Create(ctx, owner, base(jsonString("  "+madeUpRequest+"\n ")))
	if err != nil || r.ExtraRequest == nil || *r.ExtraRequest != "주차 되는지 찾아서 한 줄 넣어줘\n웨이팅 팁 강조" {
		t.Fatalf("create keeps the trimmed request: %+v %v", r.ExtraRequest, err)
	}
	if out, _ := json.Marshal(r); !strings.Contains(string(out), `"extraRequest":"주차 되는지`) {
		t.Fatalf("the review answers extraRequest: %s", out)
	}
	got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{StoreName: str("새 이름")})
	if err != nil || got.ExtraRequest == nil || *got.ExtraRequest != *r.ExtraRequest {
		t.Fatalf("no key keeps it: %+v %v", got.ExtraRequest, err)
	}
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{ExtraRequest: raw(`["x"]`)}); code(t, err) != "COMMON400" {
		t.Fatalf("PATCH refuses a non-string: %v", err)
	}
	if got, err = e.svc.Update(ctx, owner, r.ReviewID, Input{ExtraRequest: jsonString("다른 지어낸 요청")}); err != nil || *got.ExtraRequest != "다른 지어낸 요청" {
		t.Fatalf("a string replaces it: %+v %v", got.ExtraRequest, err)
	}
	for _, clear := range []json.RawMessage{raw(`null`), jsonString(""), jsonString(" \n ")} {
		if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{ExtraRequest: jsonString("다시 지어낸 요청")}); err != nil {
			t.Fatal(err)
		}
		if got, err = e.svc.Update(ctx, owner, r.ReviewID, Input{ExtraRequest: clear}); err != nil || got.ExtraRequest != nil {
			t.Fatalf("%s clears it: %+v %v", clear, got.ExtraRequest, err)
		}
	}
	e.store.reviews[r.ReviewID].Status = StatusConfirmed
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{ExtraRequest: jsonString("확정 뒤 요청")}); code(t, err) != "REVIEW012" {
		t.Fatalf("a confirmed review keeps its request: %v", err)
	}
}

func TestDraftCarriesTheExtraRequest(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := create(t, e, "N")
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{Location: str("지어낸동"), ExtraRequest: jsonString(madeUpRequest)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes))); err != nil {
		t.Fatal(err)
	}
	e.gen.review = strings.TrimSuffix(pass, "}") + `,"extraRequest":{"applied":true,"note":"지어낸 반영"}}`
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	var wrote, edited bool
	for _, q := range e.gen.reqs {
		has := strings.Contains(q.Prompt, "# 주인의 추가 요청\n") || strings.Contains(q.Prompt, "# 주인의 추가 요청 (")
		switch q.Feature {
		case writer.FeatureWrite:
			wrote = has && strings.Contains(q.Prompt, "> 주차 되는지 찾아서 한 줄 넣어줘\n> 웨이팅 팁 강조\n") && q.WebSearch == writer.WebSearches
		case editor.FeatureReview:
			edited = has
		}
	}
	if !wrote || !edited {
		t.Fatalf("writer %v, editor %v: %+v", wrote, edited, e.gen.reqs)
	}
	d, err := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if x := d.Report.ExtraRequest; x == nil || !x.Applied || x.Note != "지어낸 반영" {
		t.Fatalf("editor_report.extraRequest = %+v", x)
	}
}

func TestFeedbackCarriesTheExtraRequestSetAfterTheDraft(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	ctx := context.Background()
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{Location: str("지어낸동"), ExtraRequest: jsonString(madeUpRequest)}); err != nil {
		t.Fatal(err)
	}
	e.gen.draft, e.gen.reqs = rewrittenDraft, nil
	e.gen.review = strings.TrimSuffix(pass, "}") + `,"extraRequest":{"applied":true,"note":"지어낸 반영"}}`
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	var wrote, edited bool
	for _, q := range e.gen.reqs {
		has := strings.Contains(q.Prompt, "# 주인의 추가 요청 (") && strings.Contains(q.Prompt, "> 웨이팅 팁 강조\n")
		switch q.Feature {
		case writer.FeatureFeedback:
			wrote = has && strings.Index(q.Prompt, "# 주인의 추가 요청") < strings.Index(q.Prompt, "# 주인 의견") && q.WebSearch == writer.WebSearches
		case editor.FeatureReview:
			edited = has
		}
	}
	if !wrote || !edited {
		t.Fatalf("feedback writer %v, editor %v: %+v", wrote, edited, e.gen.reqs)
	}
	v2, err := e.svc.Draft(ctx, owner, r.ReviewID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if x := v2.Report.ExtraRequest; x == nil || !x.Applied || x.Note != "지어낸 반영" || v2.Report.OwnerFeedback == nil {
		t.Fatalf("v2 extraRequest = %+v, ownerFeedback = %+v", x, v2.Report.OwnerFeedback)
	}
}
