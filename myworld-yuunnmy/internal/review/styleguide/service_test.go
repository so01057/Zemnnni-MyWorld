package styleguide

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

/* fakeLLM answers batches with JSON and the merge with markdown, and records every request. */
type fakeLLM struct {
	mu        sync.Mutex
	reqs      []llm.Request
	remaining int
	failAt    int
	final     string
	gate      chan struct{}
	notReady  error
}

func (f *fakeLLM) Ready() error { return f.notReady }

func (f *fakeLLM) Generate(_ context.Context, req llm.Request) (llm.Result, error) {
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, req)
	if f.failAt > 0 && len(f.reqs) == f.failAt {
		return llm.Result{}, &llm.CallError{Backend: llm.BackendAPI, Status: 400, Type: "invalid_request_error", Message: "bad"}
	}
	if req.Feature == FeatureBatch {
		return llm.Result{Text: "```json\n{\"endings\":[\"해요체\"]}\n```", Backend: llm.BackendAPI, Model: req.Model}, nil
	}
	return llm.Result{Text: f.final, Backend: llm.BackendCLI, Model: req.Model}, nil
}

func (f *fakeLLM) Usage(context.Context) (llm.Usage, error) {
	return llm.Usage{Remaining: f.remaining}, nil
}
func (f *fakeLLM) Model() string       { return "model-small" }
func (f *fakeLLM) StrongModel() string { return "model-strong" }

func (f *fakeLLM) requests() []llm.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]llm.Request(nil), f.reqs...)
}

/* memStore keeps runs and guides in memory, with the one-RUNNING rule. */
type memStore struct {
	mu         sync.Mutex
	posts      []post.Post
	lastFilter Filter
	runs       []Run
	guides     []Guide
}

func (s *memStore) Posts(_ context.Context, f Filter) ([]post.Post, error) {
	s.lastFilter = f
	var out []post.Post
	for _, p := range s.posts {
		if slices.Contains(f.Sources, p.Source) {
			out = append(out, p)
		}
	}
	return out[:min(len(out), f.MaxPosts)], nil
}

func (s *memStore) StartRun(_ context.Context, id string, f Filter, _ string) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.runs {
		if r.Status == RunRunning {
			return Run{}, errRunning
		}
	}
	r := Run{RunID: id, Status: RunRunning, Filter: f}
	s.runs = append(s.runs, r)
	return r, nil
}

func (s *memStore) run(id string) *Run {
	for i := range s.runs {
		if s.runs[i].RunID == id {
			return &s.runs[i]
		}
	}
	return nil
}

func (s *memStore) UpdateRun(_ context.Context, id string, posts, batches, done int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.run(id)
	r.PostCount, r.BatchCount, r.DoneBatches = posts, batches, done
	return nil
}

func (s *memStore) FinishRun(_ context.Context, id, status string, version *int, message *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.run(id)
	r.Status, r.GuideVersion, r.Error = status, version, message
	return nil
}

func (s *memStore) Runs(context.Context, int) ([]Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Run(nil), s.runs...), nil
}

func (s *memStore) SaveGuide(_ context.Context, g Guide, _ string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g.Version = len(s.guides) + 1
	s.guides = append(s.guides, g)
	return g.Version, nil
}

func (s *memStore) Guides(context.Context) ([]Guide, error) { return s.guides, nil }

func (s *memStore) Guide(_ context.Context, v int) (*Guide, error) {
	if v < 1 || v > len(s.guides) {
		return nil, nil
	}
	return &s.guides[v-1], nil
}

func (s *memStore) UpdateContent(_ context.Context, v int, content, _ string) (*Guide, error) {
	g, _ := s.Guide(context.Background(), v)
	if g == nil {
		return nil, ErrGuideNotFound
	}
	if g.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	g.Content = content
	return g, nil
}

func (s *memStore) Approve(_ context.Context, v int, _ string) (*Guide, error) {
	g, _ := s.Guide(context.Background(), v)
	if g == nil {
		return nil, ErrGuideNotFound
	}
	g.Status = StatusApproved
	return g, nil
}

func day(y, m, d int) *time.Time {
	t := time.Date(y, time.Month(m), d, 12, 0, 0, 0, post.KST)
	return &t
}

/* madeUp builds n made-up posts, newest first like the repository returns them. */
func madeUp(n int, source string) []post.Post {
	out := make([]post.Post, 0, n)
	for i := n; i >= 1; i-- {
		out = append(out, post.Post{LogNo: fmt.Sprint(1000 + i), Title: fmt.Sprintf("가상 식당 %d", i), Source: source,
			PublishedAt: day(2024, 1+i%12, 1+i%27), Editor: post.EditorSmartEditorOne,
			Blocks: []post.Block{
				{Type: post.BlockText, Paragraphs: []post.Paragraph{{Text: "안녕하세요 😀", Align: "center"}, {Text: ""}, {Text: "맛있어요!", Bold: []string{"맛있어요"}}}},
				{Type: post.BlockImageGroup, Srcs: []string{"https://img.example.test/a.jpg", "https://img.example.test/b.jpg"}},
				{Type: post.BlockLink, Title: "링크", URL: "https://example.test/x"},
				{Type: post.BlockText, Paragraphs: []post.Paragraph{{Text: "또 올게요"}}},
			}})
	}
	return out
}

const goodFinal = `여기 가이드입니다.
## 글 구성 순서
- 인사로 시작한다
## 자주 쓰는 표현과 종결어미
- "~해요"
## 이모지와 줄바꿈 습관
- 최근 글의 이모지 습관은 따르되 과하지 않은 수준까지만 쓴다.
## 사진 배치 패턴
- 사진 두 장씩
## 정렬 · 강조 습관
- 가운데 정렬
## 수치 요약
- 모델이 지어낸 숫자 999
`

func TestGenerateBatchesMergesAndSaves(t *testing.T) {
	store := &memStore{posts: append(madeUp(23, post.SourceOriginal), madeUp(3, post.SourceGemini)...)}
	gen := &fakeLLM{remaining: 50, final: goodFinal}
	svc := NewService(context.Background(), store, gen)
	run, err := svc.Start(context.Background(), StartInput{}, "admin")
	if err != nil || run.Status != RunRunning {
		t.Fatalf("start = %+v, %v", run, err)
	}
	svc.Wait()

	if f := store.lastFilter; !slices.Equal(f.Sources, []string{"ORIGINAL", "PIPELINE", "UNKNOWN"}) || f.BatchSize != 10 || f.MaxPosts != 100 {
		t.Fatalf("default filter = %+v", f)
	}
	reqs := gen.requests()
	if len(reqs) != 4 {
		t.Fatalf("23 posts in batches of 10 make 3 batch calls and 1 merge, got %d", len(reqs))
	}
	for i, r := range reqs[:3] {
		if r.Feature != FeatureBatch || r.Model != "model-small" || r.System != batchSystem {
			t.Fatalf("batch %d = %+v", i, r)
		}
		if strings.Contains(r.Prompt, "http") || strings.Contains(r.Prompt, "example.test") {
			t.Fatalf("batch prompt must not carry photo or link addresses:\n%s", r.Prompt)
		}
	}
	if !strings.Contains(reqs[0].Prompt, "묶음 1/3, 글 10개") || !strings.Contains(reqs[2].Prompt, "묶음 3/3, 글 3개") ||
		!strings.Contains(reqs[2].Prompt, "=== 글 23 ") {
		t.Fatalf("batches are not cut 10/10/3 with running numbers:\n%s", reqs[2].Prompt)
	}
	final := reqs[3]
	if final.Feature != FeatureFinal || final.Model != "model-strong" || !strings.Contains(final.Prompt, `"endings"`) ||
		!strings.Contains(final.Prompt, "emojiPerParagraph") {
		t.Fatalf("final = %+v", final)
	}

	if len(store.guides) != 1 {
		t.Fatalf("guides = %+v", store.guides)
	}
	g := store.guides[0]
	if g.Status != StatusDraft || g.BasedOnPostCount != 23 {
		t.Fatalf("guide = %+v", g)
	}
	last := -1
	for _, h := range Headings {
		i := strings.Index(g.Content, h+"\n")
		if i < 0 || i < last {
			t.Fatalf("heading %q missing or out of order:\n%s", h, g.Content)
		}
		last = i
	}
	if strings.Contains(g.Content, "999") || strings.Contains(g.Content, "여기 가이드입니다") {
		t.Fatalf("the model's own numbers and preamble must be dropped:\n%s", g.Content)
	}
	if !strings.Contains(g.Content, "## 쓰지 않는 표현\n\n"+missingSection) {
		t.Fatalf("a missing section gets the placeholder:\n%s", g.Content)
	}
	if !strings.Contains(g.Content, "- 대상 글 23개") || !strings.Contains(g.Content, "과하지 않은 수준") {
		t.Fatalf("numbers section or emoji principle missing:\n%s", g.Content)
	}
	var summaries []BatchSummary
	if err := json.Unmarshal(g.BatchSummaries, &summaries); err != nil || len(summaries) != 3 ||
		string(summaries[0].Summary) != `{"endings":["해요체"]}` || summaries[2].Posts != 3 {
		t.Fatalf("summaries = %s, %v", g.BatchSummaries, err)
	}
	var stats struct {
		Overall struct {
			Posts int `json:"posts"`
		} `json:"overall"`
	}
	if err := json.Unmarshal(g.Stats, &stats); err != nil || stats.Overall.Posts != 23 {
		t.Fatalf("stats = %s", g.Stats)
	}
	r := store.runs[0]
	if r.Status != RunDone || r.GuideVersion == nil || *r.GuideVersion != 1 || r.DoneBatches != 3 || r.BatchCount != 3 || r.PostCount != 23 {
		t.Fatalf("run = %+v", r)
	}
}

func TestStartRefusals(t *testing.T) {
	store := &memStore{posts: madeUp(5, post.SourceOriginal)}
	gen := &fakeLLM{remaining: 1, final: goodFinal}
	svc := NewService(context.Background(), store, gen)
	var re *response.Error

	/* 5 posts in one batch need 2 calls. */
	if _, err := svc.Start(context.Background(), StartInput{}, "admin"); !errors.As(err, &re) || re.Code != "REVIEW008" {
		t.Fatalf("too few calls = %v", err)
	}
	if _, err := svc.Start(context.Background(), StartInput{Source: "gemini"}, "admin"); !errors.As(err, &re) || re.Code != "REVIEW005" {
		t.Fatalf("no posts = %v", err)
	}
	_, err := svc.Start(context.Background(), StartInput{From: "2024/01/01", Source: "AI", BatchSize: 31, MaxPosts: 501}, "admin")
	if !errors.As(err, &re) || re.Code != "COMMON400" || len(re.Fields) != 4 {
		t.Fatalf("bad input = %+v", err)
	}

	/* A mode that cannot call Claude is refused before any run exists. */
	gen.remaining = 50
	gen.notReady = llm.ErrNoAPIKey
	if _, err := svc.Start(context.Background(), StartInput{}, "admin"); !errors.As(err, &re) || re.Code != "LLM002" || re.Status != 503 {
		t.Fatalf("not ready = %v", err)
	}
	if runs, _ := store.Runs(context.Background(), 10); len(runs) != 0 {
		t.Fatalf("a refused start must create no run: %+v", runs)
	}
	gen.notReady = nil

	gen.gate = make(chan struct{})
	if _, err := svc.Start(context.Background(), StartInput{}, "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Start(context.Background(), StartInput{}, "admin"); !errors.As(err, &re) || re.Code != "REVIEW006" {
		t.Fatalf("second start = %v", err)
	}
	close(gen.gate)
	svc.Wait()
}

func TestFailedCallFailsTheRun(t *testing.T) {
	store := &memStore{posts: madeUp(15, post.SourceOriginal)}
	gen := &fakeLLM{remaining: 50, failAt: 2, final: goodFinal}
	svc := NewService(context.Background(), store, gen)
	if _, err := svc.Start(context.Background(), StartInput{}, "admin"); err != nil {
		t.Fatal(err)
	}
	svc.Wait()
	r := store.runs[0]
	if r.Status != RunFailed || r.Error == nil || !strings.Contains(*r.Error, "묶음 2/2") || len(store.guides) != 0 || r.DoneBatches != 1 {
		t.Fatalf("run = %+v", r)
	}
}

func TestSplitOrdersByDate(t *testing.T) {
	posts := []post.Post{{LogNo: "c", PublishedAt: day(2024, 3, 1)}, {LogNo: "x"}, {LogNo: "a", PublishedAt: day(2023, 1, 1)},
		{LogNo: "b", PublishedAt: day(2023, 6, 1)}}
	got := split(posts, 3)
	if len(got) != 2 || got[0][0].LogNo != "a" || got[0][2].LogNo != "c" || got[1][0].LogNo != "x" {
		t.Fatalf("split = %+v", got)
	}
	if monthRange(got[0]) != "2023-01~2024-03" {
		t.Fatalf("months = %q", monthRange(got[0]))
	}
}

func TestRenderPostMarksLayoutWithoutAddresses(t *testing.T) {
	p := madeUp(1, post.SourceOriginal)[0]
	p.Blocks = append(p.Blocks, post.Block{Type: post.BlockImage, Src: "https://img.example.test/c.jpg", Caption: "메뉴판"},
		post.Block{Type: post.BlockLegacy, Text: "옛 글", ImageCount: 2})
	got := renderPost(7, p)
	for _, want := range []string{"=== 글 7 (", "ORIGINAL", "안녕하세요 😀 {가운데}", "[빈 줄]", "맛있어요! {굵게: 맛있어요}",
		"[사진 2장 묶음]", "[링크]", "[사진 1장] 설명: 메뉴판", "[사진 2장, 구에디터라 위치 모름]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("render misses %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "http") {
		t.Fatalf("render carries an address:\n%s", got)
	}
}

func TestSummaryJSON(t *testing.T) {
	for in, want := range map[string]string{
		"```json\n{\"a\":1}\n```": `{"a":1}`,
		"요약: {\"a\":[1]} 끝":       `{"a":[1]}`,
		"JSON이 아님":                `{"raw":"JSON이 아님"}`,
	} {
		if got := string(summaryJSON(in)); got != want {
			t.Fatalf("summaryJSON(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestUpdateContentValidates(t *testing.T) {
	store := &memStore{guides: []Guide{{Version: 1, Status: StatusDraft}, {Version: 2, Status: StatusApproved}}}
	svc := NewService(context.Background(), store, &fakeLLM{})
	var re *response.Error
	if _, err := svc.UpdateContent(context.Background(), 1, ContentInput{Content: "  "}, "admin"); !errors.As(err, &re) || re.Code != "COMMON400" {
		t.Fatalf("empty = %v", err)
	}
	if g, err := svc.UpdateContent(context.Background(), 1, ContentInput{Content: "## 고친 글\n"}, "admin"); err != nil || g.Content != "## 고친 글\n" {
		t.Fatalf("edit = %+v, %v", g, err)
	}
	if _, err := svc.UpdateContent(context.Background(), 2, ContentInput{Content: "x"}, "admin"); !errors.Is(err, ErrNotDraft) {
		t.Fatalf("approved = %v", err)
	}
	if _, err := svc.Guide(context.Background(), 9); !errors.Is(err, ErrGuideNotFound) {
		t.Fatalf("missing = %v", err)
	}
}
