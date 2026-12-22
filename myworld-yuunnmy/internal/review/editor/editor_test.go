package editor

import (
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

func TestParseNeedsEveryItemAndNeverPassesAnIssue(t *testing.T) {
	r, err := Parse("```json\n" + `{"items":[{"item":1,"pass":true},{"item":2,"pass":true,"issues":["2번 블록: 포인트에 없는 가격"]},` +
		`{"item":3,"pass":true,"issues":[" "]},{"item":4,"pass":false},{"item":5,"pass":true},{"item":9,"pass":false}]}` + "\n```")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Items) != 5 || r.Items[1].Pass || !r.Items[2].Pass || r.Items[3].Pass || r.Passed() || r.Items[0].Name != Checklist[0] {
		t.Fatalf("review = %+v", r)
	}
	if is := r.Issues(); len(is) != 1 || !strings.HasPrefix(is[0], "[2. 근거 없는 사실이 있는가]") {
		t.Fatalf("issues = %q", is)
	}
	if _, err := Parse(`{"items":[{"item":1,"pass":true}]}`); err == nil {
		t.Fatal("missing items must fail")
	}
	if _, err := Parse("검수했습니다"); err == nil {
		t.Fatal("no JSON must fail")
	}
}

func TestEditorSeesTheTagsAndChecksThem(t *testing.T) {
	b := blocks.Brief{StoreName: "지어낸 식당", Photos: []blocks.Photo{{File: "01_a.jpg", Menu: "지어낸 짬뽕탕"}}}
	p, err := Prompt(b, blocks.Document{Title: "t", Blocks: []blocks.Block{{Type: blocks.TypeImage, File: "01_a.jpg"}}}, nil, nil)
	if err != nil || !strings.Contains(p, "1 (파일 이름 01_a.jpg) 메뉴: 지어낸 짬뽕탕(사람이 지정)") {
		t.Fatalf("prompt = %s, %v", p, err)
	}
	if s := System(blocks.Concept{}); !strings.Contains(s, "사람이 메뉴를 지정한 사진") {
		t.Fatalf("system = %s", s)
	}
}

func TestStyleIssuesReadAsBlockProblemAndFix(t *testing.T) {
	r, err := Parse(`{"items":[{"item":1,"pass":true,"issues":[]},{"item":2,"pass":true,"issues":[]},` +
		`{"item":3,"pass":false,"issues":[{"block":"4번 블록","problem":"'지어낸 문장' 줄이 가이드 길이를 넘음","fix":"가이드 줄 길이로 끊기"}]},` +
		`{"item":4,"pass":false,"issues":[{"block":"2·5번 블록","problem":" 같은 말머리로  시작 ","fix":"말머리를 달리하기"},` +
		`{"problem":"과장 감탄 연발"},"7번 블록: 뜻 없는 마무리 문장",{"fix":"방향만"},{}, 3]},` +
		`{"item":5,"pass":true,"issues":[]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	got := r.Issues()
	want := []string{
		"[3. 말투 가이드·컨셉·글 구성과 어긋나는가] 4번 블록: '지어낸 문장' 줄이 가이드 길이를 넘음" + IssueFix + "가이드 줄 길이로 끊기",
		"[4. AI식 상투 표현이 있는가] 2·5번 블록: 같은 말머리로 시작" + IssueFix + "말머리를 달리하기",
		"[4. AI식 상투 표현이 있는가] 과장 감탄 연발",
		"[4. AI식 상투 표현이 있는가] 7번 블록: 뜻 없는 마무리 문장",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") || r.Items[2].Pass || r.Items[3].Pass {
		t.Fatalf("issues =\n%s", strings.Join(got, "\n"))
	}
}

func TestEditorAsksForPinnedStyleIssuesAndSeesTheEarlierOnes(t *testing.T) {
	s := System(blocks.Concept{})
	for _, part := range []string{writer.ClicheKinds, `"problem"`, `"fix"`, "막연한 지적은 쓰지 않는다", "취향 차이는 지적하지 않고 실패로 보지 않는다", "검수할 때마다 바꾸지 않는다",
		FixRewriteRule, "지우기만 하라고 쓰지 않고", "합쳐 200자 이상"} {
		if !strings.Contains(s, part) {
			t.Fatalf("system misses %q:\n%s", part, s)
		}
	}
	if strings.Contains(s, "%!") {
		t.Fatalf("system has a broken verb:\n%s", s)
	}
	doc := blocks.Document{Title: "t", Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 글</p>"}}}
	p, err := Prompt(blocks.Brief{StoreName: "지어낸 식당"}, doc, nil, []string{"[4. AI식 상투 표현이 있는가] 1번 블록: 지어낸 지적"})
	if err != nil || !strings.Contains(p, "# 앞 검수에서 작가에게 고치라고 한 지적") || !strings.Contains(p, "- [4. AI식 상투 표현이 있는가] 1번 블록: 지어낸 지적") ||
		!strings.Contains(p, "무엇이 여전히 문제인지") {
		t.Fatalf("prompt = %s, %v", p, err)
	}
	if _, draft, _ := strings.Cut(p, "# 검수할 초안"); strings.Contains(draft, "지어낸 지적") {
		t.Fatalf("the earlier issues go before the draft, so the draft section is only the draft:\n%s", p)
	}
}
