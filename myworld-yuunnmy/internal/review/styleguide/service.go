// Package styleguide builds the blog owner's writing style guide from the collected posts: the
// posts are summarized in batches by the default model, then the strong model merges the batch
// summaries and the analyze numbers into a fixed-section markdown guide. The owner edits a DRAFT
// and approves one version, which later drafting prompts will read.
package styleguide

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/analyze"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

// Guide statuses. One guide at most is APPROVED; approving another moves it to SUPERSEDED.
const (
	StatusDraft      = "DRAFT"
	StatusApproved   = "APPROVED"
	StatusSuperseded = "SUPERSEDED"
)

// Run statuses.
const (
	RunRunning = "RUNNING"
	RunDone    = "DONE"
	RunFailed  = "FAILED"
)

// Features as recorded in yu_llm_call.
const (
	FeatureBatch = "review.styleguide.batch"
	FeatureFinal = "review.styleguide.final"
)

// Defaults and bounds of a generation.
const (
	DefaultBatchSize = 10
	MaxBatchSize     = 30
	DefaultMaxPosts  = 100
	MaxMaxPosts      = 500
	batchMaxTokens   = 4000
	finalMaxTokens   = 16000
	maxContent       = 200000
	runsShown        = 20
)

// Errors with the REVIEW codes.
var (
	ErrGuideNotFound = &response.Error{Status: http.StatusNotFound, Code: "REVIEW004", Detail: "없는 스타일 가이드 버전입니다."}
	ErrNoPosts       = &response.Error{Status: http.StatusBadRequest, Code: "REVIEW005", Detail: "조건에 맞는 수집한 글이 없습니다."}
	ErrRunning       = &response.Error{Status: http.StatusConflict, Code: "REVIEW006", Detail: "이미 스타일 가이드를 만들고 있습니다."}
	ErrNotDraft      = &response.Error{Status: http.StatusConflict, Code: "REVIEW007", Detail: "DRAFT 상태인 가이드만 고칠 수 있습니다."}
	ErrNoCallsLeft   = &response.Error{Status: http.StatusTooManyRequests, Code: "REVIEW008",
		Detail: "오늘 남은 Claude 호출 수가 이번 생성에 필요한 수보다 적습니다. 글 수(maxPosts)를 줄이거나 내일 다시 시도해 주세요."}
)

// Generator is the Claude call layer. *llm.Client is the real one.
type Generator interface {
	Ready() error
	Generate(ctx context.Context, req llm.Request) (llm.Result, error)
	Usage(ctx context.Context) (llm.Usage, error)
	Model() string
	StrongModel() string
}

// Store is the database side. Repository implements it.
type Store interface {
	Posts(ctx context.Context, f Filter) ([]post.Post, error)
	StartRun(ctx context.Context, id string, f Filter, actor string) (Run, error)
	UpdateRun(ctx context.Context, id string, posts, batches, done int) error
	FinishRun(ctx context.Context, id, status string, version *int, message *string) error
	Runs(ctx context.Context, limit int) ([]Run, error)
	SaveGuide(ctx context.Context, g Guide, actor string) (int, error)
	Guides(ctx context.Context) ([]Guide, error)
	Guide(ctx context.Context, version int) (*Guide, error)
	UpdateContent(ctx context.Context, version int, content, actor string) (*Guide, error)
	Approve(ctx context.Context, version int, actor string) (*Guide, error)
}

// Filter picks the posts of one generation. Sources empty means every source but GEMINI.
type Filter struct {
	From      string   `json:"from,omitempty"`
	To        string   `json:"to,omitempty"`
	Sources   []string `json:"sources"`
	BatchSize int      `json:"batchSize"`
	MaxPosts  int      `json:"maxPosts"`
	/* from and to as times: [from, to+1 day), Korea time. Not stored. */
	fromAt *time.Time
	toAt   *time.Time
}

// Run is one generation.
type Run struct {
	RunID        string     `json:"runId"`
	Status       string     `json:"status"`
	StartedAt    time.Time  `json:"startedAt"`
	FinishedAt   *time.Time `json:"finishedAt"`
	Filter       Filter     `json:"postFilter"`
	PostCount    int        `json:"postCount"`
	BatchCount   int        `json:"batchCount"`
	DoneBatches  int        `json:"doneBatches"`
	GuideVersion *int       `json:"guideVersion"`
	Error        *string    `json:"error"`
}

// Guide is one version of the style guide.
type Guide struct {
	Version          int             `json:"version"`
	Status           string          `json:"status"`
	Content          string          `json:"content,omitempty"`
	BatchSummaries   json.RawMessage `json:"batchSummaries,omitempty"`
	Stats            json.RawMessage `json:"stats,omitempty"`
	BasedOnPostCount int             `json:"basedOnPostCount"`
	Filter           Filter          `json:"postFilter"`
	ApprovedAt       *time.Time      `json:"approvedAt"`
	CreatedAt        time.Time       `json:"createdAt"`
	ModifiedAt       time.Time       `json:"modifiedAt"`
}

// Service holds the rules of the style guide API.
type Service struct {
	store Store
	llm   Generator
	base  context.Context
	wg    sync.WaitGroup
}

// NewService builds the service. base is the server's lifetime: a generation in the background
// stops when it ends.
func NewService(base context.Context, store Store, gen Generator) *Service {
	return &Service{store: store, llm: gen, base: base}
}

// StartInput is the optional POST body.
type StartInput struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Source    string `json:"source"`
	BatchSize int    `json:"batchSize"`
	MaxPosts  int    `json:"maxPosts"`
}

func (in StartInput) filter() (Filter, error) {
	f := Filter{From: strings.TrimSpace(in.From), To: strings.TrimSpace(in.To), BatchSize: in.BatchSize, MaxPosts: in.MaxPosts}
	fields := map[string]string{}
	var err error
	if f.fromAt, err = parseDay(f.From); err != nil {
		fields["from"] = "yyyy-MM-dd 형식으로 넣어 주세요."
	}
	if f.toAt, err = parseDay(f.To); err != nil {
		fields["to"] = "yyyy-MM-dd 형식으로 넣어 주세요."
	} else if f.toAt != nil {
		next := f.toAt.AddDate(0, 0, 1)
		f.toAt = &next
	}
	switch src := strings.ToUpper(strings.TrimSpace(in.Source)); {
	case src == "":
		f.Sources = []string{post.SourceOriginal, post.SourcePipeline, post.SourceUnknown}
	case post.ValidSource(src):
		f.Sources = []string{src}
	default:
		fields["source"] = "ORIGINAL, GEMINI, PIPELINE, UNKNOWN 중 하나를 넣거나 비워 두세요."
	}
	if f.BatchSize == 0 {
		f.BatchSize = DefaultBatchSize
	}
	if f.BatchSize < 1 || f.BatchSize > MaxBatchSize {
		fields["batchSize"] = fmt.Sprintf("1부터 %d 사이로 넣어 주세요.", MaxBatchSize)
	}
	if f.MaxPosts == 0 {
		f.MaxPosts = DefaultMaxPosts
	}
	if f.MaxPosts < 1 || f.MaxPosts > MaxMaxPosts {
		fields["maxPosts"] = fmt.Sprintf("1부터 %d 사이로 넣어 주세요.", MaxMaxPosts)
	}
	if len(fields) > 0 {
		return f, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.", Fields: fields}
	}
	return f, nil
}

// Start picks the posts, checks Claude can be called and today's calls are enough, and starts a
// generation in the background. It returns the RUNNING run. A mode that cannot call Claude
// answers 503 LLM002 here and creates no run.
func (s *Service) Start(ctx context.Context, in StartInput, actor string) (Run, error) {
	f, err := in.filter()
	if err != nil {
		return Run{}, err
	}
	if err := s.llm.Ready(); err != nil {
		return Run{}, err
	}
	posts, err := s.store.Posts(ctx, f)
	if err != nil {
		return Run{}, err
	}
	if len(posts) == 0 {
		return Run{}, ErrNoPosts
	}
	batches := split(posts, f.BatchSize)
	u, err := s.llm.Usage(ctx)
	if err != nil {
		return Run{}, err
	}
	if u.Remaining < len(batches)+1 {
		return Run{}, ErrNoCallsLeft
	}
	run, err := s.store.StartRun(ctx, ids.NewULID(), f, actor)
	if errors.Is(err, errRunning) {
		return Run{}, ErrRunning
	}
	if err != nil {
		return Run{}, err
	}
	slog.InfoContext(ctx, "[Service] 스타일 가이드 생성 시작", "runId", run.RunID, "posts", len(posts), "batches", len(batches))
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.generate(run.RunID, f, posts, batches, actor)
	}()
	return run, nil
}

// Wait blocks until background generations end. Tests and shutdown use it.
func (s *Service) Wait() { s.wg.Wait() }

/* generate runs the batches and the merge, saves the guide, and always closes the run. */
func (s *Service) generate(runID string, f Filter, posts []post.Post, batches [][]post.Post, actor string) {
	ctx := s.base
	version, err := s.build(ctx, runID, f, posts, batches, actor)
	status := RunDone
	var message *string
	var vp *int
	if err != nil {
		status = RunFailed
		m := truncate(err.Error(), 1000)
		message = &m
		slog.WarnContext(ctx, "[Service] 스타일 가이드 생성 실패", "runId", runID, "err", m)
	} else {
		vp = &version
	}
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.store.FinishRun(closeCtx, runID, status, vp, message); err != nil {
		slog.ErrorContext(ctx, "[Service] 생성 종료 기록 실패", "runId", runID, "err", err)
		return
	}
	slog.InfoContext(ctx, "[Service] 스타일 가이드 생성 끝", "runId", runID, "status", status, "version", vp)
}

func (s *Service) build(ctx context.Context, runID string, f Filter, posts []post.Post, batches [][]post.Post, actor string) (int, error) {
	if err := s.store.UpdateRun(ctx, runID, len(posts), len(batches), 0); err != nil {
		return 0, err
	}
	summaries := make([]BatchSummary, 0, len(batches))
	first := 1
	for i, b := range batches {
		res, err := s.llm.Generate(ctx, llm.Request{Feature: FeatureBatch, System: batchSystem,
			Prompt: batchPrompt(i+1, len(batches), b, first), Model: s.llm.Model(), MaxTokens: batchMaxTokens})
		if err != nil {
			return 0, fmt.Errorf("묶음 %d/%d: %w", i+1, len(batches), err)
		}
		summaries = append(summaries, BatchSummary{Batch: i + 1, Posts: len(b), Months: monthRange(b), Model: res.Model,
			Backend: res.Backend, Summary: summaryJSON(res.Text)})
		first += len(b)
		if err := s.store.UpdateRun(ctx, runID, len(posts), len(batches), i+1); err != nil {
			slog.WarnContext(ctx, "[Service] 진행 저장 실패", "runId", runID, "err", err)
		}
	}
	report := analyze.Analyze(posts, analyze.DefaultTopN)
	res, err := s.llm.Generate(ctx, llm.Request{Feature: FeatureFinal, System: finalSystem,
		Prompt: finalPrompt(summaries, report), Model: s.llm.StrongModel(), MaxTokens: finalMaxTokens})
	if err != nil {
		return 0, fmt.Errorf("합치기: %w", err)
	}
	bs, err := json.Marshal(summaries)
	if err != nil {
		return 0, err
	}
	st, err := json.Marshal(report)
	if err != nil {
		return 0, err
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return s.store.SaveGuide(saveCtx, Guide{Status: StatusDraft, Content: assemble(res.Text, report), BatchSummaries: bs,
		Stats: st, BasedOnPostCount: len(posts), Filter: f}, actor)
}

/*
split orders the picked posts by date, oldest first, so each batch covers one stretch of time,
and cuts them into batches of size n.
*/
func split(posts []post.Post, n int) [][]post.Post {
	sorted := append([]post.Post(nil), posts...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i].PublishedAt, sorted[j].PublishedAt
		switch {
		case a == nil:
			return false
		case b == nil:
			return true
		}
		return a.Before(*b)
	})
	var out [][]post.Post
	for len(sorted) > 0 {
		k := min(n, len(sorted))
		out = append(out, sorted[:k])
		sorted = sorted[k:]
	}
	return out
}

func monthRange(posts []post.Post) string {
	var months []string
	for _, p := range posts {
		if p.PublishedAt != nil {
			months = append(months, p.PublishedAt.In(post.KST).Format("2006-01"))
		}
	}
	if len(months) == 0 {
		return ""
	}
	sort.Strings(months)
	if months[0] == months[len(months)-1] {
		return months[0]
	}
	return months[0] + "~" + months[len(months)-1]
}

// Runs lists the latest generations.
func (s *Service) Runs(ctx context.Context) ([]Run, error) {
	return s.store.Runs(ctx, runsShown)
}

// Guides lists every version without the content, newest first.
func (s *Service) Guides(ctx context.Context) ([]Guide, error) {
	return s.store.Guides(ctx)
}

// Guide returns one version with everything.
func (s *Service) Guide(ctx context.Context, version int) (Guide, error) {
	g, err := s.store.Guide(ctx, version)
	if err != nil {
		return Guide{}, err
	}
	if g == nil {
		return Guide{}, ErrGuideNotFound
	}
	return *g, nil
}

// ContentInput is the PUT body.
type ContentInput struct {
	Content string `json:"content"`
}

// UpdateContent replaces a DRAFT's content with the owner's edit.
func (s *Service) UpdateContent(ctx context.Context, version int, in ContentInput, actor string) (Guide, error) {
	c := strings.TrimSpace(in.Content)
	if c == "" || utf8.RuneCountInString(c) > maxContent {
		return Guide{}, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.",
			Fields: map[string]string{"content": fmt.Sprintf("1자부터 %d자 사이로 넣어 주세요.", maxContent)}}
	}
	g, err := s.store.UpdateContent(ctx, version, c+"\n", actor)
	if err != nil {
		return Guide{}, err
	}
	slog.InfoContext(ctx, "[Service] 스타일 가이드 수정", "version", version)
	return *g, nil
}

// Approve makes one version the APPROVED guide. The one approved before becomes SUPERSEDED and
// keeps its approved_at. Approving the APPROVED version again changes nothing.
func (s *Service) Approve(ctx context.Context, version int, actor string) (Guide, error) {
	g, err := s.store.Approve(ctx, version, actor)
	if err != nil {
		return Guide{}, err
	}
	slog.InfoContext(ctx, "[Service] 스타일 가이드 승인", "version", version)
	return *g, nil
}

func parseDay(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, post.KST)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
