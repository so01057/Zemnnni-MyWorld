package analyze

import (
	"reflect"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

func day(y int, m time.Month, d int) *time.Time {
	t := time.Date(y, m, d, 12, 0, 0, 0, post.KST)
	return &t
}

func text(ps ...post.Paragraph) post.Block { return post.Block{Type: post.BlockText, Paragraphs: ps} }

func para(t string) post.Paragraph { return post.Paragraph{Text: t} }

func image() post.Block { return post.Block{Type: post.BlockImage, Src: "https://example.test/a.jpg"} }

/* Made-up posts: an older plain one, and newer ones with emoji. */
func samplePosts() []post.Post {
	return []post.Post{
		{LogNo: "1", PublishedAt: day(2024, 1, 10), Blocks: []post.Block{
			text(para("오늘은 가상 식당에 갔어요."), post.Paragraph{Text: "정말 맛있었어요!", Align: "center", Bold: []string{"정말"}, FontSizes: []string{"fs19"}}),
			image(),
			text(para("국물이 진했어요."), para("")),
			image(),
		}},
		{LogNo: "2", PublishedAt: day(2024, 3, 2), Blocks: []post.Block{
			image(),
			text(post.Paragraph{Text: "분위기가 좋아요 😊😊", Align: "center", Colored: true}, post.Paragraph{Text: "또 올게요~ 👍", Align: "center", Highlight: true}),
			{Type: post.BlockImageGroup, Srcs: []string{"a", "b"}},
		}},
		{LogNo: "3", PublishedAt: day(2024, 3, 20), Blocks: []post.Block{
			{Type: post.BlockLegacy, Text: "옛 글이에요 😀\n\n가격은 3.5만원이었어요"},
		}},
		{LogNo: "4", Blocks: []post.Block{text(para("날짜 없는 글이에요."))}},
	}
}

func TestAnalyzeOverall(t *testing.T) {
	r := Analyze(samplePosts(), 5)
	o := r.Overall
	if o.Posts != 4 || o.Paragraphs != 8 || o.Sentences != 8 {
		t.Fatalf("counts = posts %d, paragraphs %d, sentences %d", o.Posts, o.Paragraphs, o.Sentences)
	}
	if !reflect.DeepEqual(o.Endings2[0], Count{Value: "어요", Count: 4}) {
		t.Fatalf("endings2 = %+v", o.Endings2)
	}
	if o.Endings3[0] != (Count{Value: "었어요", Count: 2}) {
		t.Fatalf("endings3 = %+v", o.Endings3)
	}
	if o.Emoji.Total != 4 || o.Emoji.PerPost != 1 || o.Emoji.PerParagraph != 0.5 || o.Emoji.Top[0] != (Count{Value: "😊", Count: 2}) {
		t.Fatalf("emoji = %+v", o.Emoji)
	}
	if o.Style.Paragraphs != 6 || o.Style.Align["center"] != 0.5 || o.Style.Align["left"] != 0.5 ||
		o.Style.Bold != 0.1667 || o.Style.Colored != 0.1667 || o.Style.Highlight != 0.1667 {
		t.Fatalf("style = %+v", o.Style)
	}
	if !reflect.DeepEqual(o.Style.FontSizes, []Count{{Value: "fs19", Count: 1}}) {
		t.Fatalf("font sizes = %+v", o.Style.FontSizes)
	}
	/* Gaps: post 1 has one line between its two images, post 2 has two. */
	if o.LinesBetweenImages.Samples != 2 || o.LinesBetweenImages.Mean != 1.5 || o.LinesBetweenImages.Buckets[1].Count != 1 || o.LinesBetweenImages.Buckets[2].Count != 1 {
		t.Fatalf("gaps = %+v", o.LinesBetweenImages)
	}
	if o.Blocks.Total != 9 || o.Blocks.ImageBlockRatio != 0.4444 || o.Blocks.ImagesPerPost != 1.25 {
		t.Fatalf("blocks = %+v", o.Blocks)
	}
	if !reflect.DeepEqual(o.Blocks.FirstBlock, []Count{{"text", 2}, {"image", 1}, {"legacy", 1}}) {
		t.Fatalf("first block = %+v", o.Blocks.FirstBlock)
	}
	if o.ParagraphLength.Samples != 8 || o.ParagraphLength.Buckets[0].Count+o.ParagraphLength.Buckets[1].Count != 8 {
		t.Fatalf("paragraph length = %+v", o.ParagraphLength)
	}
}

func TestAnalyzeByMonthAndEmojiShift(t *testing.T) {
	r := Analyze(samplePosts(), 0)
	var months []string
	for _, m := range r.Months {
		months = append(months, m.Month)
	}
	if !reflect.DeepEqual(months, []string{"2024-01", "2024-03", UnknownMonth}) {
		t.Fatalf("months = %v", months)
	}
	if r.Months[0].Emoji.Total != 0 || r.Months[1].Emoji.Total != 4 || r.Months[1].Posts != 2 {
		t.Fatalf("monthly emoji = %+v / %+v", r.Months[0].Emoji, r.Months[1].Emoji)
	}
	if r.EmojiShift == nil || *r.EmojiShift != (Shift{Month: "2024-03", Before: 0, After: 1}) {
		t.Fatalf("shift = %+v", r.EmojiShift)
	}
}

func TestAnalyzeNoPosts(t *testing.T) {
	r := Analyze(nil, 0)
	if r.Overall.Posts != 0 || r.EmojiShift != nil || len(r.Months) != 0 || r.Overall.Emoji.PerPost != 0 {
		t.Fatalf("empty report = %+v", r)
	}
}

func TestSentencesAndEndings(t *testing.T) {
	got := sentences("가격은 3.5만원이었어요. 진짜요?! 또 갈래요~~ 끝")
	want := []string{"가격은 3.5만원이었어요", "진짜요", "또 갈래요", "끝"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sentences = %q", got)
	}
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"맛있었어요 😊", 2, "어요"},
		{"맛있었어요^^", 3, "었어요"},
		{"끝", 2, ""},
		{"아 네", 3, ""},
	}
	for _, c := range cases {
		if got := ending(c.in, c.n); got != c.want {
			t.Errorf("ending(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

func TestEmojiIn(t *testing.T) {
	if got := emojiIn("좋아요 ❤️ ⭐ 😊👍🏻 ㅎㅎ ^^"); !reflect.DeepEqual(got, []string{"❤", "⭐", "😊", "👍"}) {
		t.Fatalf("emoji = %q", got)
	}
}

func TestDistribution(t *testing.T) {
	d := distribution([]int{1, 2, 3, 4, 100}, paragraphBuckets)
	if d.Mean != 22 || d.Median != 3 || d.P90 != 61.6 || d.Max != 100 || d.Buckets[0].Count != 4 || d.Buckets[4].Count != 1 {
		t.Fatalf("distribution = %+v", d)
	}
}
