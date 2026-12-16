package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/analyze"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/collect"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

// Errors with the REVIEW codes the admin screen reads.
var (
	ErrNoBlogID = &response.Error{Status: http.StatusBadRequest, Code: "REVIEW001",
		Detail: "YUUNNMY_NAVER_BLOG_ID가 비어 있어 수집할 수 없습니다. 서비스 환경변수에 블로그 아이디를 넣어 주세요."}
	ErrAlreadyRunning = &response.Error{Status: http.StatusConflict, Code: "REVIEW002", Detail: "이미 수집이 돌고 있습니다."}
	ErrPostNotFound   = &response.Error{Status: http.StatusNotFound, Code: "REVIEW003", Detail: "수집한 글에 없는 logNo입니다."}
)

// maxLimit bounds the limit of one run.
const maxLimit = 10000

// runsShown is how many runs the runs list returns.
const runsShown = 50

// Store is the database side the service uses. Repository implements it.
type Store interface {
	collect.Store
	StartRun(ctx context.Context, id string, limit *int, actor string) (runRow, error)
	UpdateRunCounts(ctx context.Context, id string, n, skipped, failed int) error
	FinishRun(ctx context.Context, id, status string, n, skipped, failed int, message *string) error
	Runs(ctx context.Context, limit int) ([]runRow, error)
	Posts(ctx context.Context, page, size int) ([]postRow, int64, error)
	Post(ctx context.Context, logNo string) (*postRow, error)
	SetSource(ctx context.Context, logNo, source, actor string) (bool, error)
	PostsFor(ctx context.Context, from, to *time.Time, source string) ([]postRow, error)
}

// Runner collects one run. *collect.Collector is the real one.
type Runner interface {
	Run(ctx context.Context, limit int, progress func(collect.Result)) (collect.Result, error)
}

// Service holds the rules of the admin API.
type Service struct {
	store  Store
	runner Runner
	blogID string
	base   context.Context
	wg     sync.WaitGroup
}

// NewService builds the service. base is the server's lifetime: a run in the background stops
// when it ends. An empty blogID turns collection off.
func NewService(base context.Context, store Store, runner Runner, blogID string) *Service {
	return &Service{store: store, runner: runner, blogID: blogID, base: base}
}

// RunResponse is one collection run.
type RunResponse struct {
	RunID        string     `json:"runId"`
	Status       string     `json:"status"`
	StartedAt    time.Time  `json:"startedAt"`
	FinishedAt   *time.Time `json:"finishedAt"`
	Limit        *int       `json:"limit"`
	NewCount     int        `json:"newCount"`
	SkippedCount int        `json:"skippedCount"`
	FailedCount  int        `json:"failedCount"`
	Error        *string    `json:"error"`
}

func runResponse(x runRow) RunResponse {
	return RunResponse{RunID: x.RunID, Status: x.Status, StartedAt: x.StartedAt, FinishedAt: x.FinishedAt, Limit: x.Limit,
		NewCount: x.New, SkippedCount: x.Skipped, FailedCount: x.Failed, Error: x.Error}
}

// StartCollect starts one run in the background and returns it as RUNNING. limit <= 0 means
// every post not collected yet.
func (s *Service) StartCollect(ctx context.Context, limit int, actor string) (RunResponse, error) {
	if s.blogID == "" {
		return RunResponse{}, ErrNoBlogID
	}
	if limit < 0 || limit > maxLimit {
		return RunResponse{}, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.",
			Fields: map[string]string{"limit": "0부터 10000 사이로 넣어 주세요."}}
	}
	var lp *int
	if limit > 0 {
		lp = &limit
	}
	run, err := s.store.StartRun(ctx, ids.NewULID(), lp, actor)
	if errors.Is(err, errRunning) {
		return RunResponse{}, ErrAlreadyRunning
	}
	if err != nil {
		return RunResponse{}, err
	}
	slog.InfoContext(ctx, "[Service] 수집 시작", "runId", run.RunID, "limit", limit)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.collect(run.RunID, limit)
	}()
	return runResponse(run), nil
}

/* collect runs in the background, saves progress after each post, and always closes the run. */
func (s *Service) collect(runID string, limit int) {
	ctx := s.base
	res, err := s.runner.Run(ctx, limit, func(r collect.Result) {
		if err := s.store.UpdateRunCounts(ctx, runID, r.New, r.Skipped, r.Failed); err != nil {
			slog.WarnContext(ctx, "[Service] 진행 저장 실패", "runId", runID, "err", err)
		}
	})
	status := RunDone
	var message *string
	if err != nil {
		status = RunFailed
		/* The collector already hides the blog id; this keeps it out even of an error it did not make. */
		m := truncate(collect.Redact(err.Error(), s.blogID), 1000)
		message = &m
		slog.WarnContext(ctx, "[Service] 수집 실패", "runId", runID, "err", m)
	}
	/* The run is closed even when the server is stopping, so it never stays RUNNING. */
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.store.FinishRun(closeCtx, runID, status, res.New, res.Skipped, res.Failed, message); err != nil {
		slog.ErrorContext(ctx, "[Service] 수집 종료 기록 실패", "runId", runID, "err", err)
		return
	}
	slog.InfoContext(ctx, "[Service] 수집 끝", "runId", runID, "status", status,
		"new", res.New, "skipped", res.Skipped, "failed", res.Failed)
}

// Wait blocks until background runs end. Tests use it.
func (s *Service) Wait() { s.wg.Wait() }

// Runs lists the latest runs.
func (s *Service) Runs(ctx context.Context) ([]RunResponse, error) {
	rows, err := s.store.Runs(ctx, runsShown)
	if err != nil {
		return nil, err
	}
	out := make([]RunResponse, 0, len(rows))
	for _, x := range rows {
		out = append(out, runResponse(x))
	}
	return out, nil
}

// PostItem is one row of the post list.
type PostItem struct {
	LogNo       string     `json:"logNo"`
	Title       string     `json:"title"`
	PublishedAt *time.Time `json:"publishedAt"`
	Editor      string     `json:"editor"`
	BlockCount  int        `json:"blockCount"`
	ImageCount  int        `json:"imageCount"`
	Source      string     `json:"source"`
	CollectedAt time.Time  `json:"collectedAt"`
}

// PostDetail is one post with its blocks.
type PostDetail struct {
	PostItem
	CategoryNo *string      `json:"categoryNo"`
	EditRatio  *float64     `json:"editRatio"`
	Blocks     []post.Block `json:"blocks"`
}

func postItem(x postRow) PostItem {
	return PostItem{LogNo: x.LogNo, Title: x.Title, PublishedAt: x.PublishedAt, Editor: x.Editor, BlockCount: len(x.Blocks),
		ImageCount: x.ImageCount, Source: x.Source, CollectedAt: x.CollectedAt}
}

func postDetail(x postRow) PostDetail {
	return PostDetail{PostItem: postItem(x), CategoryNo: x.CategoryNo, EditRatio: x.EditRatio, Blocks: x.Blocks}
}

// Posts returns one page of collected posts. page is zero-based, size 1~100 (20 when unset).
func (s *Service) Posts(ctx context.Context, page, size int) (response.Page[PostItem], error) {
	if page < 0 {
		page = 0
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	rows, total, err := s.store.Posts(ctx, page, size)
	if err != nil {
		return response.Page[PostItem]{}, err
	}
	items := make([]PostItem, 0, len(rows))
	for _, x := range rows {
		items = append(items, postItem(x))
	}
	return response.NewPage(items, page, size, total), nil
}

// Post returns one collected post with its blocks.
func (s *Service) Post(ctx context.Context, logNo string) (PostDetail, error) {
	x, err := s.store.Post(ctx, logNo)
	if err != nil {
		return PostDetail{}, err
	}
	if x == nil {
		return PostDetail{}, ErrPostNotFound
	}
	return postDetail(*x), nil
}

// SourceInput is the PATCH body: only the source changes.
type SourceInput struct {
	Source string `json:"source"`
}

// SetSource tags how a post was written.
func (s *Service) SetSource(ctx context.Context, logNo string, in SourceInput, actor string) (PostDetail, error) {
	src := strings.ToUpper(strings.TrimSpace(in.Source))
	if !post.ValidSource(src) {
		return PostDetail{}, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.",
			Fields: map[string]string{"source": "ORIGINAL, GEMINI, PIPELINE, UNKNOWN 중 하나를 넣어 주세요."}}
	}
	ok, err := s.store.SetSource(ctx, logNo, src, actor)
	if err != nil {
		return PostDetail{}, err
	}
	if !ok {
		return PostDetail{}, ErrPostNotFound
	}
	slog.InfoContext(ctx, "[Service] 글 출처 변경", "logNo", logNo, "source", src)
	return s.Post(ctx, logNo)
}

// StatsQuery filters the stats. From and To are dates (yyyy-MM-dd, Korea time), both inclusive.
type StatsQuery struct {
	From   string
	To     string
	Source string
}

// Stats measures the posts the query picks.
func (s *Service) Stats(ctx context.Context, q StatsQuery) (analyze.Report, error) {
	fields := map[string]string{}
	from, err := parseDay(q.From)
	if err != nil {
		fields["from"] = "yyyy-MM-dd 형식으로 넣어 주세요."
	}
	to, err := parseDay(q.To)
	if err != nil {
		fields["to"] = "yyyy-MM-dd 형식으로 넣어 주세요."
	}
	src := strings.ToUpper(strings.TrimSpace(q.Source))
	if src != "" && !post.ValidSource(src) {
		fields["source"] = "ORIGINAL, GEMINI, PIPELINE, UNKNOWN 중 하나를 넣어 주세요."
	}
	if len(fields) > 0 {
		return analyze.Report{}, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.", Fields: fields}
	}
	if to != nil {
		next := to.AddDate(0, 0, 1)
		to = &next
	}
	rows, err := s.store.PostsFor(ctx, from, to, src)
	if err != nil {
		return analyze.Report{}, err
	}
	posts := make([]post.Post, 0, len(rows))
	for _, x := range rows {
		posts = append(posts, post.Post{LogNo: x.LogNo, Title: x.Title, PublishedAt: x.PublishedAt, Editor: x.Editor,
			Blocks: x.Blocks, Source: x.Source})
	}
	return analyze.Analyze(posts, analyze.DefaultTopN), nil
}

func parseDay(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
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
