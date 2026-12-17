// Package writer is the draft writer: from the approved style guide, the owner's memo, the photo
// order and similar past posts it writes a review draft in the block format, and later fixes
// only what the editor pointed out. It uses the default model. The prompts are constants that
// describe the task only: no real post, blog or memo appears in this public repository.
package writer

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

// Features as recorded in yu_llm_call.
const (
	FeatureWrite  = "review.draft.write"
	FeatureRevise = "review.draft.revise"
)

const maxTokens = 8000

// Generator is the Claude call layer.
type Generator interface {
	Generate(ctx context.Context, req llm.Request) (llm.Result, error)
}

// Writer writes and fixes drafts with one model.
type Writer struct {
	gen   Generator
	model string
}

// New builds a writer that calls model (the default model).
func New(gen Generator, model string) *Writer { return &Writer{gen: gen, model: model} }

// Output is a draft and the call that wrote it.
type Output struct {
	Doc     blocks.Document
	Model   string
	Backend string
}

// Write writes the first draft.
func (w *Writer) Write(ctx context.Context, b blocks.Brief) (Output, error) {
	return w.call(ctx, FeatureWrite, Prompt(b))
}

// Revise fixes the issues in doc and leaves the rest alone.
func (w *Writer) Revise(ctx context.Context, b blocks.Brief, doc blocks.Document, issues []string) (Output, error) {
	p, err := RevisePrompt(b, doc, issues)
	if err != nil {
		return Output{}, err
	}
	return w.call(ctx, FeatureRevise, p)
}

func (w *Writer) call(ctx context.Context, feature, prompt string) (Output, error) {
	res, err := w.gen.Generate(ctx, llm.Request{Feature: feature, System: System(), Prompt: prompt, Model: w.model, MaxTokens: maxTokens})
	if err != nil {
		return Output{}, err
	}
	doc, err := Parse(res.Text)
	if err != nil {
		return Output{}, fmt.Errorf("작가 답을 읽지 못함: %w", err)
	}
	return Output{Doc: doc, Model: res.Model, Backend: res.Backend}, nil
}

// Parse reads the writer's answer as a draft.
func Parse(text string) (blocks.Document, error) {
	raw, err := blocks.ExtractJSON(text)
	if err != nil {
		return blocks.Document{}, err
	}
	var d blocks.Document
	if err := json.Unmarshal(raw, &d); err != nil {
		return blocks.Document{}, err
	}
	if len(d.Blocks) == 0 {
		return blocks.Document{}, fmt.Errorf("블록이 없음")
	}
	return d, nil
}

const systemText = `너는 한 블로그 주인 대신 음식점 리뷰 초안을 쓰는 작가다. 주인의 말투 가이드를 따르고, 주인이 남긴 메모와 사진 정보만으로 쓴다.

반드시 지킬 것:
1. 사실은 메모에 있는 것만 쓴다. 메모에 없는 맛, 식감, 양, 가격, 웨이팅, 위치, 영업시간, 주차, 직원 응대, 분위기는 짐작하거나 지어내지 않는다. 메모에 없으면 그 이야기를 아예 쓰지 않는다. 지어낸 맛 표현은 거짓 리뷰가 된다.
2. 사진은 이미지를 볼 수 없다. 사진 설명(캡션)과 메모에 있는 내용만 사진 주변 글에 쓴다.
3. 사진 블록은 주어진 파일 이름을 그대로 쓰고, 사진마다 한 번씩, 주어진 순서대로 모두 넣는다.
4. 협찬 문구는 쓰지 않는다. 서버가 본문 맨 위에 넣는다.
5. 말투, 구성, 이모지, 줄바꿈, 정렬·강조는 말투 가이드를 따른다. 비슷한 과거 글은 말투 참고용이고, 그 글의 사실(가게, 메뉴, 맛)을 가져오지 않는다.
6. "총평하자면", "결론적으로", "~의 정석", "입안 가득 퍼지는" 같은 AI식 상투 표현을 쓰지 않는다.

답은 아래 모양의 JSON 객체 하나만 쓴다. 설명이나 코드 블록 표시는 붙이지 않는다.
{"title": "글 제목", "blocks": [블록, ...]}
블록 종류:
- {"type": "text", "html": "<p>...</p>"}: 글. html에는 %s 만 쓴다. 다른 태그·속성·스타일은 서버가 지운다.
- {"type": "image", "file": "01_파일이름.jpg"}: 사진
- {"type": "quote", "text": "..."}: 인용구(짧은 한 줄)
- {"type": "heading", "text": "..."}: 소제목(짧은 한 줄)
- {"type": "divider"}: 구분선
지도(장소)와 스티커는 넣지 않는다. 주인이 직접 넣는다.`

// System is the writer's system prompt, with the allowed HTML from blocks.Allowed.
func System() string { return fmt.Sprintf(systemText, blocks.AllowedText()) }

// Prompt is the first draft's request.
func Prompt(b blocks.Brief) string {
	var s strings.Builder
	s.WriteString("# 말투 가이드\n")
	s.WriteString(strings.TrimSpace(b.Guide))
	s.WriteString("\n\n")
	writeFacts(&s, b)
	if len(b.Examples) > 0 {
		s.WriteString("# 비슷한 과거 글 (말투 참고용, 사실은 가져오지 않는다)\n")
		for _, e := range b.Examples {
			s.WriteString(strings.TrimSpace(e))
			s.WriteString("\n\n")
		}
	}
	s.WriteString("위 메모와 사진만으로 리뷰 초안을 JSON으로 써 주세요.")
	return s.String()
}

/* writeFacts writes the memo, the photos and the sponsor line: the only facts a draft may use. */
func writeFacts(s *strings.Builder, b blocks.Brief) {
	s.WriteString("# 메모 (사실은 여기 있는 것만 쓴다)\n")
	fmt.Fprintf(s, "- 가게 이름: %s\n", oneLine(b.StoreName))
	for _, m := range b.Memo {
		if v := strings.TrimSpace(m.Value); v != "" {
			fmt.Fprintf(s, "- %s: %s\n", m.Label, strings.ReplaceAll(v, "\n", " / "))
		}
	}
	s.WriteString("\n# 사진 (이 순서대로, 파일 이름 그대로)\n")
	for i, p := range b.Photos {
		fmt.Fprintf(s, "%d. %s", i+1, p.File)
		if c := oneLine(p.Caption); c != "" {
			fmt.Fprintf(s, " — 설명: %s", c)
		}
		s.WriteByte('\n')
	}
	if b.Sponsored {
		fmt.Fprintf(s, "\n# 협찬\n협찬 글이다. 서버가 맨 위에 \"%s\"를 넣으니 이 문구는 쓰지 않는다.\n", b.SponsorNotice())
	} else {
		s.WriteString("\n# 협찬\n협찬 글이 아니다. 협찬·제공 이야기를 쓰지 않는다.\n")
	}
	s.WriteByte('\n')
}

// RevisePrompt asks for a fix of the listed issues only.
func RevisePrompt(b blocks.Brief, doc blocks.Document, issues []string) (string, error) {
	cur, err := blocks.PromptJSON(doc)
	if err != nil {
		return "", err
	}
	var s strings.Builder
	s.WriteString("# 말투 가이드\n")
	s.WriteString(strings.TrimSpace(b.Guide))
	s.WriteString("\n\n")
	writeFacts(&s, b)
	s.WriteString("# 지금 초안 (블록 번호는 1부터)\n")
	s.WriteString(cur)
	s.WriteString("\n\n# 편집장 지적\n")
	for _, i := range issues {
		fmt.Fprintf(&s, "- %s\n", oneLine(i))
	}
	s.WriteString("\n지적된 부분만 고치고 나머지 블록은 글자 하나 바꾸지 않는다. 메모에 없는 사실을 지우라는 지적이면 그 내용을 지우고 새 사실로 채우지 않는다. 고친 초안 전체를 같은 JSON 모양으로 답한다.")
	return s.String(), nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
