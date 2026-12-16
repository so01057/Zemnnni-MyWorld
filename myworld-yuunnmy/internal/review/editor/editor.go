// Package editor is the draft editor-in-chief: it reads a draft against a fixed five-item
// checklist and answers pass or a list of issues per item. It never rewrites; the writer fixes
// what it points out. It uses the strong model. The prompt describes the task only.
package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

// FeatureReview is the editor's call in yu_llm_call.
const FeatureReview = "review.draft.edit"

const maxTokens = 4000

// Checklist is the fixed list, in order. Item numbers start at 1.
var Checklist = []string{
	"협찬 문구가 본문 맨 위에 있는가",
	"메모에 없는 사실이 있는가",
	"말투 가이드와 어긋나는가",
	"AI식 상투 표현이 있는가",
	"허용하지 않은 서식이 있는가",
}

// Generator is the Claude call layer.
type Generator interface {
	Generate(ctx context.Context, req llm.Request) (llm.Result, error)
}

// Editor reviews drafts with one model.
type Editor struct {
	gen   Generator
	model string
}

// New builds an editor that calls model (the strong model).
func New(gen Generator, model string) *Editor { return &Editor{gen: gen, model: model} }

// Item is one checklist item's verdict.
type Item struct {
	Item   int      `json:"item"`
	Name   string   `json:"name"`
	Pass   bool     `json:"pass"`
	Issues []string `json:"issues"`
}

// Review is the editor's answer on one draft.
type Review struct {
	Items   []Item `json:"items"`
	Model   string `json:"model"`
	Backend string `json:"backend"`
}

// Passed reports whether every item passed.
func (r Review) Passed() bool {
	for _, i := range r.Items {
		if !i.Pass {
			return false
		}
	}
	return true
}

// Issues lists every issue as one line with its item, for the writer.
func (r Review) Issues() []string {
	var out []string
	for _, i := range r.Items {
		for _, x := range i.Issues {
			out = append(out, fmt.Sprintf("[%d. %s] %s", i.Item, i.Name, x))
		}
	}
	return out
}

// Check reviews doc. checks are the server's own results, given so the editor does not spend
// words on what the server already decided.
func (e *Editor) Check(ctx context.Context, b blocks.Brief, doc blocks.Document, checks []blocks.Finding) (Review, error) {
	p, err := Prompt(b, doc, checks)
	if err != nil {
		return Review{}, err
	}
	res, err := e.gen.Generate(ctx, llm.Request{Feature: FeatureReview, System: System(), Prompt: p, Model: e.model, MaxTokens: maxTokens})
	if err != nil {
		return Review{}, err
	}
	r, err := Parse(res.Text)
	if err != nil {
		return Review{}, fmt.Errorf("편집장 답을 읽지 못함: %w", err)
	}
	r.Model, r.Backend = res.Model, res.Backend
	return r, nil
}

// Parse reads the editor's answer. Every checklist item must be there; an item with issues never
// passes.
func Parse(text string) (Review, error) {
	raw, err := blocks.ExtractJSON(text)
	if err != nil {
		return Review{}, err
	}
	var in struct {
		Items []struct {
			Item   int      `json:"item"`
			Pass   bool     `json:"pass"`
			Issues []string `json:"issues"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return Review{}, err
	}
	got := map[int]Item{}
	for _, x := range in.Items {
		if x.Item < 1 || x.Item > len(Checklist) {
			continue
		}
		issues := []string{}
		for _, s := range x.Issues {
			if s = strings.TrimSpace(s); s != "" {
				issues = append(issues, s)
			}
		}
		got[x.Item] = Item{Item: x.Item, Name: Checklist[x.Item-1], Pass: x.Pass && len(issues) == 0, Issues: issues}
	}
	r := Review{}
	for n := 1; n <= len(Checklist); n++ {
		it, ok := got[n]
		if !ok {
			return Review{}, fmt.Errorf("체크리스트 %d번 항목이 없음", n)
		}
		r.Items = append(r.Items, it)
	}
	return r, nil
}

const systemText = `너는 블로그 리뷰 초안을 검수하는 편집장이다. 글을 다시 쓰지 않는다. 체크리스트로 문제만 짚는다.

체크리스트(번호 고정):
1. 협찬 문구가 본문 맨 위에 있는가: 협찬 글이면 첫 블록이 협찬 문구여야 한다. 협찬 글이 아닌데 협찬·제공 이야기가 있으면 지적한다.
2. 메모에 없는 사실이 있는가: 맛, 식감, 양, 가격, 웨이팅, 위치, 영업시간, 주차, 직원 응대, 분위기 등 메모와 사진 설명에 없는 사실은 모두 지적한다. 가장 중요한 항목이다.
3. 말투 가이드와 어긋나는가: 구성, 종결어미, 이모지, 줄바꿈, 정렬·강조, 쓰지 않는 표현.
4. AI식 상투 표현이 있는가: "총평하자면", "결론적으로", "~의 정석", "입안 가득 퍼지는", 과한 감탄, 같은 틀의 문장 반복.
5. 허용하지 않은 서식이 있는가: text 블록의 html에는 %s 만 쓸 수 있다. 지도·스티커 블록은 없어야 한다.

서버가 미리 검사한 결과도 함께 준다. 그 항목은 다시 따지지 않아도 된다.

답은 아래 모양의 JSON 객체 하나만 쓴다. 설명이나 코드 블록 표시는 붙이지 않는다. 다섯 항목을 모두 넣는다.
{"items": [{"item": 1, "pass": true, "issues": []}, {"item": 2, "pass": false, "issues": ["3번 블록: 메모에 없는 '웨이팅 30분'"]}, ...]}
지적은 블록 번호(1부터)와 무엇이 문제인지 한 줄로 쓴다. 고친 문장을 대신 써 주지 않는다.`

// System is the editor's system prompt, with the allowed HTML from blocks.Allowed.
func System() string { return fmt.Sprintf(systemText, blocks.AllowedText()) }

// Prompt is the request for one draft.
func Prompt(b blocks.Brief, doc blocks.Document, checks []blocks.Finding) (string, error) {
	cur, err := blocks.PromptJSON(doc)
	if err != nil {
		return "", err
	}
	var s strings.Builder
	s.WriteString("# 말투 가이드\n")
	s.WriteString(strings.TrimSpace(b.Guide))
	s.WriteString("\n\n# 메모 (사실은 이것만 허용)\n")
	fmt.Fprintf(&s, "- 가게 이름: %s\n", strings.Join(strings.Fields(b.StoreName), " "))
	for _, m := range b.Memo {
		if v := strings.TrimSpace(m.Value); v != "" {
			fmt.Fprintf(&s, "- %s: %s\n", m.Label, strings.ReplaceAll(v, "\n", " / "))
		}
	}
	s.WriteString("\n# 사진\n")
	for i, p := range b.Photos {
		fmt.Fprintf(&s, "%d. %s", i+1, p.File)
		if c := strings.Join(strings.Fields(p.Caption), " "); c != "" {
			fmt.Fprintf(&s, " — 설명: %s", c)
		}
		s.WriteByte('\n')
	}
	if b.Sponsored {
		fmt.Fprintf(&s, "\n# 협찬\n협찬 글이다. 첫 블록은 \"%s\"여야 한다.\n", b.SponsorNotice())
	} else {
		s.WriteString("\n# 협찬\n협찬 글이 아니다.\n")
	}
	s.WriteString("\n# 서버 검사 결과\n")
	for _, c := range checks {
		state := "통과"
		if !c.Pass {
			state = "문제: " + strings.Join(c.Issues, " / ")
		}
		fmt.Fprintf(&s, "- %s: %s\n", c.Name, state)
	}
	s.WriteString("\n# 검수할 초안 (블록 번호는 1부터)\n")
	s.WriteString(cur)
	s.WriteString("\n\n체크리스트 다섯 항목을 JSON으로 답해 주세요.")
	return s.String(), nil
}
