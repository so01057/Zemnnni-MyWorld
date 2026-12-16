package styleguide

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/analyze"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

/*
The prompts are constants in code. They describe the task only: no real post, title or blog
appears here, because this repository is public. The posts reach the model at run time.
*/

// batchSystem asks for one batch's writing traits as JSON.
const batchSystem = `너는 한국어 블로그 글의 문체를 분석하는 편집자다. 한 사람이 쓴 음식점 리뷰 글 여러 개를 받는다.
글은 블록 순서대로 적혀 있다. [사진 N장]은 사진이 놓인 자리, [빈 줄]은 빈 문단이다. 사진 내용은 볼 수 없다.

이 글들에 공통으로 보이는 말투와 구성 특징을 JSON 객체 하나로만 답한다. 설명이나 코드 블록 표시는 붙이지 않는다.
키는 다음과 같다. 값은 모두 한국어 문자열 배열이고, 각 항목은 짧은 관찰 한 줄이다. 짧은 표현 예시는 따옴표로 넣어도 되지만 글을 길게 옮겨 적지는 않는다.
{
  "structure": 글의 처음부터 끝까지 구성 순서(도입, 위치·영업 정보, 메뉴, 맛 평가, 마무리 등),
  "expressions": 자주 쓰는 표현·감탄·접속 표현,
  "endings": 자주 쓰는 종결어미와 말투(존댓말·반말, 문장 길이),
  "emoji": 이모지 쓰는 위치와 빈도,
  "lineBreaks": 줄바꿈·빈 줄·문단 길이 습관,
  "photos": 사진을 놓는 위치와 사진 사이 글의 양,
  "alignment": 정렬·굵게·글자색·형광 같은 강조 습관,
  "avoid": 이 사람이 쓰지 않는 표현이나 말투,
  "notes": 그 밖에 눈에 띄는 점
}`

// finalSystem asks for the guide itself.
const finalSystem = `너는 한 블로그 주인의 음식점 리뷰 말투를 정리하는 편집자다. 이 가이드는 나중에 다른 작가가 주인 대신 리뷰 초안을 쓸 때 기준으로 쓴다.
글 묶음마다 뽑은 특징(JSON)과 전체 수치를 받는다. 여러 묶음에 되풀이되는 특징을 우선하고, 한 묶음에만 보인 것은 약하게 다룬다. 수치와 맞지 않는 관찰은 수치를 따른다.

마크다운으로 답한다. 아래 여섯 절을 이 순서와 제목 그대로 쓰고, 다른 절이나 머리말은 쓰지 않는다. 수치 요약 절은 쓰지 않는다(서버가 붙인다).
## 글 구성 순서
## 자주 쓰는 표현과 종결어미
## 이모지와 줄바꿈 습관
## 사진 배치 패턴
## 정렬·강조 습관
## 쓰지 않는 표현

각 절은 작가가 바로 따를 수 있는 짧은 지시문 목록으로 쓴다. 표현 예시는 짧게 따옴표로 넣는다.
"이모지와 줄바꿈 습관" 절에는 다음 원칙을 그대로 적는다: 최근 글의 이모지 습관은 따르되 과하지 않은 수준까지만 쓴다. 수치에서 이모지가 늘어난 달이 보이면 그 전후 차이를 함께 적는다.`

// Headings are the guide's fixed sections, in order. The last one is written by the server.
var Headings = []string{
	"## 글 구성 순서",
	"## 자주 쓰는 표현과 종결어미",
	"## 이모지와 줄바꿈 습관",
	"## 사진 배치 패턴",
	"## 정렬·강조 습관",
	"## 쓰지 않는 표현",
	NumbersHeading,
}

// NumbersHeading is the section the server fills from analyze.
const NumbersHeading = "## 수치 요약"

// missingSection fills a section the model left out, for the owner to write.
const missingSection = "(모델이 이 절을 쓰지 않았습니다. 직접 채워 주세요.)"

// RenderPost is renderPost for other features: the draft writer shows similar past posts the
// same way the style guide batches saw them.
func RenderPost(n int, p post.Post) string { return renderPost(n, p) }

/*
renderPost writes one post as the batch prompt sees it: text, block order, and where photos are.
Photo addresses and link addresses are left out on purpose; they say nothing about the writing.
*/
func renderPost(n int, p post.Post) string {
	var b strings.Builder
	month := "날짜 모름"
	if p.PublishedAt != nil {
		month = p.PublishedAt.In(post.KST).Format("2006-01")
	}
	fmt.Fprintf(&b, "=== 글 %d (%s, %s) ===\n제목: %s\n", n, month, p.Source, oneLine(p.Title))
	for _, blk := range p.Blocks {
		switch blk.Type {
		case post.BlockText:
			for _, para := range blk.Paragraphs {
				b.WriteString(renderParagraph(para))
				b.WriteByte('\n')
			}
		case post.BlockImage:
			b.WriteString("[사진 1장]")
			writeCaption(&b, blk.Caption)
		case post.BlockImageGroup, post.BlockImageStrip:
			fmt.Fprintf(&b, "[사진 %d장 묶음]", len(blk.Srcs))
			writeCaption(&b, blk.Caption)
		case post.BlockQuotation:
			fmt.Fprintf(&b, "[인용] %s\n", oneLine(blk.Text))
		case post.BlockHeading:
			fmt.Fprintf(&b, "[소제목] %s\n", oneLine(blk.Text))
		case post.BlockDivider:
			b.WriteString("[구분선]\n")
		case post.BlockPlace:
			b.WriteString("[장소 정보]\n")
		case post.BlockSticker:
			b.WriteString("[스티커]\n")
		case post.BlockLink:
			b.WriteString("[링크]\n")
		case post.BlockVideo:
			b.WriteString("[동영상]\n")
		case post.BlockLegacy:
			b.WriteString(strings.TrimSpace(blk.Text))
			b.WriteByte('\n')
			if blk.ImageCount > 0 {
				fmt.Fprintf(&b, "[사진 %d장, 구에디터라 위치 모름]\n", blk.ImageCount)
			}
		default:
			b.WriteString("[기타 블록]\n")
		}
	}
	return b.String()
}

func writeCaption(b *strings.Builder, caption string) {
	if c := oneLine(caption); c != "" {
		b.WriteString(" 설명: " + c)
	}
	b.WriteByte('\n')
}

func renderParagraph(p post.Paragraph) string {
	text := strings.TrimSpace(p.Text)
	if text == "" {
		return "[빈 줄]"
	}
	var marks []string
	switch p.Align {
	case "center":
		marks = append(marks, "가운데")
	case "right":
		marks = append(marks, "오른쪽")
	}
	if len(p.Bold) > 0 {
		marks = append(marks, "굵게: "+strings.Join(p.Bold, ", "))
	}
	if p.Colored {
		marks = append(marks, "글자색")
	}
	if p.Highlight {
		marks = append(marks, "형광")
	}
	if len(marks) == 0 {
		return text
	}
	return text + " {" + strings.Join(marks, " / ") + "}"
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// batchPrompt is the user message of one batch.
func batchPrompt(n, total int, posts []post.Post, first int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "묶음 %d/%d, 글 %d개.\n\n", n, total, len(posts))
	for i, p := range posts {
		b.WriteString(renderPost(first+i, p))
		b.WriteByte('\n')
	}
	return b.String()
}

// BatchSummary is one batch's traits as the model wrote them, with where they came from.
type BatchSummary struct {
	Batch   int             `json:"batch"`
	Posts   int             `json:"posts"`
	Months  string          `json:"months"`
	Model   string          `json:"model"`
	Backend string          `json:"backend"`
	Summary json.RawMessage `json:"summary"`
}

/*
summaryJSON keeps the model's JSON object. A reply with a code fence or a sentence around it is
cut to the outermost braces; a reply with no valid object is kept as {"raw": text} so the merge
still sees it.
*/
func summaryJSON(text string) json.RawMessage {
	s := strings.TrimSpace(text)
	if i, j := strings.Index(s, "{"), strings.LastIndex(s, "}"); i >= 0 && j > i {
		if c := s[i : j+1]; json.Valid([]byte(c)) {
			return json.RawMessage(c)
		}
	}
	raw, _ := json.Marshal(map[string]string{"raw": s})
	return raw
}

// numbers is what the merge reads of analyze: the parts that describe habits, not every bucket.
type numbers struct {
	Posts              int                `json:"posts"`
	Paragraphs         int                `json:"paragraphs"`
	Endings2           []analyze.Count    `json:"endings2"`
	Endings3           []analyze.Count    `json:"endings3"`
	EmojiPerPost       float64            `json:"emojiPerPost"`
	EmojiPerParagraph  float64            `json:"emojiPerParagraph"`
	TopEmoji           []analyze.Count    `json:"topEmoji"`
	ParagraphLength    [3]float64         `json:"paragraphLengthMeanMedianP90"`
	LinesBetweenImages [2]float64         `json:"linesBetweenImagesMeanMedian"`
	Align              map[string]float64 `json:"align"`
	Bold               float64            `json:"bold"`
	Colored            float64            `json:"colored"`
	Highlight          float64            `json:"highlight"`
	FirstBlock         []analyze.Count    `json:"firstBlock"`
	ImagesPerPost      float64            `json:"imagesPerPost"`
	EmojiByMonth       map[string]float64 `json:"emojiPerParagraphByMonth"`
	EmojiShift         *analyze.Shift     `json:"emojiShift"`
}

func numbersOf(r analyze.Report) numbers {
	o := r.Overall
	n := numbers{Posts: o.Posts, Paragraphs: o.Paragraphs, Endings2: head(o.Endings2, 10), Endings3: head(o.Endings3, 10),
		EmojiPerPost: o.Emoji.PerPost, EmojiPerParagraph: o.Emoji.PerParagraph, TopEmoji: head(o.Emoji.Top, 10),
		ParagraphLength:    [3]float64{o.ParagraphLength.Mean, o.ParagraphLength.Median, o.ParagraphLength.P90},
		LinesBetweenImages: [2]float64{o.LinesBetweenImages.Mean, o.LinesBetweenImages.Median},
		Align:              o.Style.Align, Bold: o.Style.Bold, Colored: o.Style.Colored, Highlight: o.Style.Highlight,
		FirstBlock: head(o.Blocks.FirstBlock, 5), ImagesPerPost: o.Blocks.ImagesPerPost,
		EmojiByMonth: map[string]float64{}, EmojiShift: r.EmojiShift}
	for _, m := range r.Months {
		n.EmojiByMonth[m.Month] = m.Emoji.PerParagraph
	}
	return n
}

func head(c []analyze.Count, n int) []analyze.Count {
	if len(c) > n {
		return c[:n]
	}
	return c
}

// finalPrompt is the user message of the merge.
func finalPrompt(summaries []BatchSummary, r analyze.Report) string {
	s, _ := json.MarshalIndent(summaries, "", "  ")
	n, _ := json.MarshalIndent(numbersOf(r), "", "  ")
	return fmt.Sprintf("글 %d개를 %d묶음으로 나눠 뽑은 특징과 전체 수치다.\n\n# 묶음별 특징\n%s\n\n# 수치(analyze)\n%s\n",
		r.Overall.Posts, len(summaries), s, n)
}

/*
assemble turns the model's markdown into the guide: the six sections in the fixed order (a
missing one gets a placeholder, anything outside them is dropped), then the numbers section
written here from analyze, so its numbers are exactly the measured ones.
*/
func assemble(text string, r analyze.Report) string {
	sections := map[string]string{}
	current := ""
	var body strings.Builder
	flush := func() {
		if current != "" {
			sections[current] = strings.TrimSpace(body.String())
		}
		body.Reset()
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if h := strings.TrimSpace(line); strings.HasPrefix(h, "## ") {
			flush()
			current = ""
			for _, want := range Headings {
				if normalizeHeading(h) == normalizeHeading(want) {
					current = want
				}
			}
			continue
		}
		if current != "" {
			body.WriteString(line + "\n")
		}
	}
	flush()
	var out strings.Builder
	for _, h := range Headings[:len(Headings)-1] {
		s := sections[h]
		if s == "" {
			s = missingSection
		}
		out.WriteString(h + "\n\n" + s + "\n\n")
	}
	out.WriteString(numbersSection(r))
	return out.String()
}

func normalizeHeading(h string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(h, "·", " ")), " ")
}

func numbersSection(r analyze.Report) string {
	o := r.Overall
	var b strings.Builder
	b.WriteString(NumbersHeading + "\n\n")
	fmt.Fprintf(&b, "- 대상 글 %d개, 문단 %d개, 문장 %d개\n", o.Posts, o.Paragraphs, o.Sentences)
	fmt.Fprintf(&b, "- 종결어미(끝 2글자): %s\n", counts(o.Endings2, 10))
	fmt.Fprintf(&b, "- 종결어미(끝 3글자): %s\n", counts(o.Endings3, 10))
	fmt.Fprintf(&b, "- 이모지: 글당 %s개, 문단당 %s개. 많이 쓴 것: %s\n", num(o.Emoji.PerPost), num(o.Emoji.PerParagraph), counts(o.Emoji.Top, 10))
	if s := r.EmojiShift; s != nil {
		fmt.Fprintf(&b, "- 이모지 변화: %s부터 문단당 %s → %s\n", s.Month, num(s.Before), num(s.After))
	}
	fmt.Fprintf(&b, "- 문단 길이(글자): 평균 %s, 중앙값 %s, 상위 10%% %s\n", num(o.ParagraphLength.Mean), num(o.ParagraphLength.Median), num(o.ParagraphLength.P90))
	fmt.Fprintf(&b, "- 사진 사이 글 줄 수: 평균 %s, 중앙값 %s\n", num(o.LinesBetweenImages.Mean), num(o.LinesBetweenImages.Median))
	fmt.Fprintf(&b, "- 정렬: %s. 굵게 %s, 글자색 %s, 형광 %s\n", shares(o.Style.Align), pct(o.Style.Bold), pct(o.Style.Colored), pct(o.Style.Highlight))
	fmt.Fprintf(&b, "- 첫 블록: %s. 사진 블록 비율 %s, 글당 사진 %s장\n", counts(o.Blocks.FirstBlock, 5), pct(o.Blocks.ImageBlockRatio), num(o.Blocks.ImagesPerPost))
	return b.String()
}

func counts(c []analyze.Count, n int) string {
	if len(c) == 0 {
		return "없음"
	}
	parts := make([]string, 0, n)
	for _, x := range head(c, n) {
		parts = append(parts, fmt.Sprintf("%s %d", x.Value, x.Count))
	}
	return strings.Join(parts, ", ")
}

func shares(m map[string]float64) string {
	if len(m) == 0 {
		return "없음"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+" "+pct(m[k]))
	}
	return strings.Join(parts, ", ")
}

func num(x float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", x), "0"), ".")
}

func pct(x float64) string { return num(x*100) + "%" }
