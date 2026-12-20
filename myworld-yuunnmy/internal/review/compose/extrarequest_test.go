package compose

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* madeUpRequest is a made-up extra request: no real shop or fact. */
const madeUpRequest = "주차 되는지 찾아서 한 줄 넣어줘\n  웨이팅 팁   강조  "

/* passWith is the editor passing every item with this verdict on the extra request. */
func passWith(applied bool, note string) string {
	v, _ := json.Marshal(map[string]any{"applied": applied, "note": note})
	return strings.TrimSuffix(pass(), "}") + `,"extraRequest":` + string(v) + `}`
}

func requestBrief(location string) blocks.Brief {
	b := brief(false)
	b.Location = location
	b.ExtraRequest = madeUpRequest
	return b
}

func TestExtraRequestGoesToTheWriterAndTheEditor(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureWrite: {goodDraft},
		editor.FeatureReview: {passWith(true, "주차 안내를  한 줄 넣었어요.")}},
		web: llm.Result{WebSearches: 2, Sources: []llm.Source{{URL: "https://example.com/p"}}}}
	res := run(t, s, requestBrief("지어낸동"))
	w, e := s.reqs[0], s.reqs[1]
	for _, want := range []string{"# 주인의 추가 요청", "> 주차 되는지 찾아서 한 줄 넣어줘\n> 웨이팅 팁 강조\n", "규칙이 이긴다", "상세 주소",
		"마크다운 기호", "시킨 메뉴 목록에 없는 가격", "협찬 코드를 맨 위가 아닌 자리", "사람이 메뉴를 지정한 사진", "지어내지 말고 그 내용을 뺀다",
		"검색은 이 답 전체에서 3번까지다"} {
		if !strings.Contains(w.Prompt, want) {
			t.Fatalf("writer prompt lacks %q:\n%s", want, w.Prompt)
		}
	}
	if strings.Index(w.Prompt, "# 주인의 추가 요청") < strings.Index(w.Prompt, "## 협찬") {
		t.Fatalf("the request is an instruction after the data section, not data in it:\n%s", w.Prompt)
	}
	if w.WebSearch != writer.WebSearches || writer.WebSearches != 3 {
		t.Fatalf("the request shares the call's search cap: %d", w.WebSearch)
	}
	for _, want := range []string{"# 주인의 추가 요청", "> 웨이팅 팁 강조\n", "따르지 않은 것이 맞다", `"applied"`, "extraRequest"} {
		if !strings.Contains(e.Prompt, want) {
			t.Fatalf("editor prompt lacks %q:\n%s", want, e.Prompt)
		}
	}
	x := res.Report.ExtraRequest
	if x == nil || !x.Applied || x.Note != "주차 안내를 한 줄 넣었어요." {
		t.Fatalf("extraRequest = %+v", x)
	}
	raw, _ := json.Marshal(res.Report)
	if !strings.Contains(string(raw), `"extraRequest":{"applied":true,"note":"주차 안내를 한 줄 넣었어요."}`) {
		t.Fatalf("editor_report json = %s", raw)
	}
}

func TestNoExtraRequestNoSectionNoReport(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureWrite: {goodDraft}, editor.FeatureReview: {passWith(true, "지어낸 판단")}}}
	b := brief(false)
	b.Location = "지어낸동"
	res := run(t, s, b)
	for _, r := range s.reqs {
		if strings.Contains(r.Prompt, "추가 요청") {
			t.Fatalf("%s: no request, no section:\n%s", r.Feature, r.Prompt)
		}
	}
	raw, _ := json.Marshal(res.Report)
	if res.Report.ExtraRequest != nil || strings.Contains(string(raw), "extraRequest") {
		t.Fatalf("no request, no extraRequest: %s", raw)
	}
}

func TestExtraRequestWithoutSearch(t *testing.T) {
	for name, c := range map[string]struct {
		location string
		backend  string
		search   int
		prompt   string
		note     string
	}{
		"no location": {location: "", backend: llm.BackendAPI, search: 0, prompt: writer.ExtraRequestNoSearch, note: ExtraRequestNoPlace},
		"cli":         {location: "지어낸동", backend: llm.BackendCLI, search: writer.WebSearches, prompt: "3번까지다", note: ExtraRequestCLI},
	} {
		s := &script{answers: map[string][]string{writer.FeatureWrite: {goodDraft}, editor.FeatureReview: {passWith(false, "주차 정보를 찾지 못해 뺐어요.")}},
			backend: c.backend}
		res := run(t, s, requestBrief(c.location))
		if s.reqs[0].WebSearch != c.search || !strings.Contains(s.reqs[0].Prompt, c.prompt) {
			t.Fatalf("%s: search %d, prompt:\n%s", name, s.reqs[0].WebSearch, s.reqs[0].Prompt)
		}
		x := res.Report.ExtraRequest
		if x == nil || x.Applied || x.Note != "주차 정보를 찾지 못해 뺐어요. "+c.note {
			t.Fatalf("%s: extraRequest = %+v", name, x)
		}
	}
}

func TestExtraRequestVerdictMissingAndLastRoundWins(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureWrite: {inventedDraft}, writer.FeatureRevise: {goodDraft},
		editor.FeatureReview: {inventedFact(), pass()}}}
	res := run(t, s, requestBrief("지어낸동"))
	if x := res.Report.ExtraRequest; x == nil || x.Applied || x.Note != ExtraRequestMissing {
		t.Fatalf("no verdict = %+v", x)
	}
	if strings.Contains(s.reqs[2].Prompt, "# 주인의 추가 요청") {
		t.Fatalf("a fix only fixes what was pointed out:\n%s", s.reqs[2].Prompt)
	}
	s = &script{answers: map[string][]string{writer.FeatureWrite: {inventedDraft}, writer.FeatureRevise: {goodDraft},
		editor.FeatureReview: {strings.TrimSuffix(inventedFact(), "}") + `,"extraRequest":{"applied":false,"note":"첫 판단"}}`,
			passWith(true, "마지막 판단")}}}
	res = run(t, s, requestBrief("지어낸동"))
	if x := res.Report.ExtraRequest; x == nil || !x.Applied || x.Note != "마지막 판단" {
		t.Fatalf("the last review's verdict stays: %+v", x)
	}
}

func TestFeedbackCarriesTheExtraRequest(t *testing.T) {
	s := &script{answers: map[string][]string{writer.FeatureFeedback: {feedbackDraft}, editor.FeatureReview: {passWith(true, "지어낸 판단")}},
		web: llm.Result{WebSearches: 1, Sources: []llm.Source{{URL: "https://example.com/b"}}}}
	res, err := runFeedback(s, requestBrief("지어낸동"), Report{})
	if err != nil {
		t.Fatal(err)
	}
	p := s.reqs[0].Prompt
	if !strings.Contains(p, "> 주차 되는지 찾아서 한 줄 넣어줘") || strings.Index(p, "# 주인의 추가 요청") > strings.Index(p, "# 주인 의견") {
		t.Fatalf("feedback prompt:\n%s", p)
	}
	if s.reqs[0].WebSearch != writer.WebSearches || res.Report.ExtraRequest == nil || !res.Report.ExtraRequest.Applied {
		t.Fatalf("search %d, extraRequest %+v", s.reqs[0].WebSearch, res.Report.ExtraRequest)
	}
}

func TestEditorParsesTheVerdict(t *testing.T) {
	for raw, want := range map[string]*editor.ExtraVerdict{
		passWith(false, " 뺀 것\n있음 "): {Applied: false, Note: "뺀 것 있음"},
		pass():                       nil,
		strings.TrimSuffix(pass(), "}") + `,"extraRequest":{"note":"x"}}`:    nil,
		strings.TrimSuffix(pass(), "}") + `,"extraRequest":"applied"}`:       nil,
		strings.TrimSuffix(pass(), "}") + `,"extraRequest":{"applied":"y"}}`: nil,
	} {
		r, err := editor.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if (want == nil) != (r.ExtraRequest == nil) || (want != nil && *want != *r.ExtraRequest) {
			t.Fatalf("%s: verdict = %+v", raw, r.ExtraRequest)
		}
	}
}
