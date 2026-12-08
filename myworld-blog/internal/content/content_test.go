package content

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

const sample = "---\r\n" +
	"title: 첫 글\r\n" +
	"slug: first-post\r\n" +
	"date: 2026-12-08\r\n" +
	"category: go-study\r\n" +
	"tags: [Go, go, ' chi ']\r\n" +
	"series: go-intro\r\n" +
	"seriesOrder: 1\r\n" +
	"pr: 30\r\n" +
	"---\r\n" +
	"\r\n" +
	"본문\r\n"

func TestParseReadsFrontmatter(t *testing.T) {
	p, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "첫 글" || p.Slug != "first-post" || p.Category != "go-study" {
		t.Fatalf("unexpected post: %+v", p)
	}
	if p.PublishDate.Format("2006-01-02") != "2026-12-08" {
		t.Fatalf("date = %v", p.PublishDate)
	}
	if strings.Join(p.Tags, ",") != "go,chi" {
		t.Fatalf("tags = %v", p.Tags)
	}
	if p.Series != "go-intro" || p.SeriesOrder != 1 || p.PRNumber != 30 {
		t.Fatalf("series/pr = %+v", p)
	}
	if p.BodySource != "본문\n" || p.ReadingMinutes != 1 || len(p.BodyHash) != 64 {
		t.Fatalf("body = %q minutes=%d hash=%q", p.BodySource, p.ReadingMinutes, p.BodyHash)
	}
}

func TestParseRejectsBadFrontmatter(t *testing.T) {
	cases := map[string]string{
		"no frontmatter": "본문",
		"not closed":     "---\ntitle: a\n",
		"missing fields": "---\ntitle: a\n---\n",
		"bad date":       "---\ntitle: a\nslug: a\ndate: 2026/12/08\ncategory: c\n---\n",
	}
	for name, raw := range cases {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestPlainUnwrapsDirectives(t *testing.T) {
	source := strings.Join([]string{
		"# 제목",
		"",
		":::callout{type=warn}",
		"첫 줄",
		"",
		"둘째 줄",
		":::",
		"",
		"::::tabs",
		":::tab{label=\"Java\"}",
		"자바 코드",
		":::",
		":::tab{label='Go'}",
		"고 코드",
		":::",
		"::::",
		"",
		"버전 :badge[Go 1.25]{tone=info} 사용",
		"",
		"```md",
		":::callout{type=tip}",
		"코드 안은 그대로",
		":::",
		"```",
	}, "\n")
	want := strings.Join([]string{
		"# 제목",
		"",
		"> **주의:** 첫 줄",
		">",
		"> 둘째 줄",
		"",
		"#### Java",
		"자바 코드",
		"#### Go",
		"고 코드",
		"",
		"버전 **Go 1.25** 사용",
		"",
		"```md",
		":::callout{type=tip}",
		"코드 안은 그대로",
		":::",
		"```",
		"",
	}, "\n")
	if got := Plain(source); got != want {
		t.Fatalf("Plain mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestPlainUnknownCalloutTypeFallsBackToNote(t *testing.T) {
	got := Plain(":::callout\n내용\n:::\n")
	if got != "> **참고:** 내용\n" {
		t.Fatalf("got %q", got)
	}
}

func TestLoadPostsChecksPathAndSlug(t *testing.T) {
	good := fstest.MapFS{"2026/12/first-post/index.md": {Data: []byte(sample)}}
	posts, err := LoadPosts(good)
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 1 || posts[0].Dir != "2026/12/first-post" {
		t.Fatalf("posts = %+v", posts)
	}

	wrongSlug := fstest.MapFS{"2026/12/other/index.md": {Data: []byte(sample)}}
	if _, err := LoadPosts(wrongSlug); err == nil {
		t.Fatal("expected slug/folder mismatch error")
	}
	wrongPath := fstest.MapFS{"drafts/first-post/index.md": {Data: []byte(sample)}}
	if _, err := LoadPosts(wrongPath); err == nil {
		t.Fatal("expected path error")
	}
}

func TestRepositoryPostsLoad(t *testing.T) {
	posts, err := LoadPosts(os.DirFS("../../../blog/posts"))
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) == 0 {
		t.Fatal("expected the posts in blog/posts")
	}
	for _, p := range posts {
		if strings.Contains(outsideFences(p.BodyPlain), "\n:::") {
			t.Errorf("%s: plain markdown still has a directive", p.Slug)
		}
	}
}

// outsideFences drops fenced code blocks: a post may show directive syntax as an example.
func outsideFences(md string) string {
	var b strings.Builder
	inFence := false
	for _, line := range strings.Split(md, "\n") {
		if fence.MatchString(line) {
			inFence = !inFence
			continue
		}
		if !inFence {
			b.WriteString(line + "\n")
		}
	}
	return b.String()
}
