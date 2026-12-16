package admin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/collect"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

/* fakeStore keeps runs and posts in memory, with the same one-RUNNING rule as the unique index. */
type fakeStore struct {
	mu       sync.Mutex
	runs     []runRow
	posts    []postRow
	lastFrom *time.Time
	lastTo   *time.Time
}

func (f *fakeStore) KnownLogNos(context.Context) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (f *fakeStore) SavePost(context.Context, post.Post) error { return nil }

func (f *fakeStore) StartRun(_ context.Context, id string, limit *int, _ string) (runRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.runs {
		if r.Status == RunRunning {
			return runRow{}, errRunning
		}
	}
	r := runRow{RunID: id, Status: RunRunning, Limit: limit, StartedAt: time.Now()}
	f.runs = append(f.runs, r)
	return r, nil
}

func (f *fakeStore) UpdateRunCounts(_ context.Context, id string, n, s, fl int) error {
	return f.FinishRun(context.Background(), id, RunRunning, n, s, fl, nil)
}

func (f *fakeStore) FinishRun(_ context.Context, id, status string, n, s, fl int, msg *string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.runs {
		if f.runs[i].RunID == id {
			f.runs[i].Status, f.runs[i].New, f.runs[i].Skipped, f.runs[i].Failed, f.runs[i].Error = status, n, s, fl, msg
		}
	}
	return nil
}

func (f *fakeStore) Runs(context.Context, int) ([]runRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]runRow(nil), f.runs...), nil
}

func (f *fakeStore) Posts(_ context.Context, page, size int) ([]postRow, int64, error) {
	return f.posts, int64(len(f.posts)), nil
}

func (f *fakeStore) Post(_ context.Context, logNo string) (*postRow, error) {
	for i := range f.posts {
		if f.posts[i].LogNo == logNo {
			return &f.posts[i], nil
		}
	}
	return nil, nil
}

func (f *fakeStore) SetSource(_ context.Context, logNo, source, _ string) (bool, error) {
	for i := range f.posts {
		if f.posts[i].LogNo == logNo {
			f.posts[i].Source = source
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) PostsFor(_ context.Context, from, to *time.Time, _ string) ([]postRow, error) {
	f.lastFrom, f.lastTo = from, to
	return f.posts, nil
}

/* gateRunner blocks until release is closed, so a test can try a second start mid-run. */
type gateRunner struct {
	release chan struct{}
	result  collect.Result
	err     error
}

func (g *gateRunner) Run(ctx context.Context, _ int, progress func(collect.Result)) (collect.Result, error) {
	<-g.release
	progress(g.result)
	return g.result, g.err
}

func TestStartCollectNeedsABlogID(t *testing.T) {
	svc := NewService(context.Background(), &fakeStore{}, &gateRunner{}, "")
	if _, err := svc.StartCollect(context.Background(), 0, "admin"); err != ErrNoBlogID {
		t.Fatalf("err = %v", err)
	}
}

func TestStartCollectRefusesASecondRunAndRecordsTheResult(t *testing.T) {
	store := &fakeStore{}
	runner := &gateRunner{release: make(chan struct{}), result: collect.Result{New: 2, Skipped: 1}}
	svc := NewService(context.Background(), store, runner, "fake-blog")

	run, err := svc.StartCollect(context.Background(), 5, "admin")
	if err != nil || run.Status != RunRunning || *run.Limit != 5 {
		t.Fatalf("start = %+v, %v", run, err)
	}
	if _, err := svc.StartCollect(context.Background(), 0, "admin"); err != ErrAlreadyRunning {
		t.Fatalf("second start = %v, want 409", err)
	}
	close(runner.release)
	svc.Wait()
	runs, _ := svc.Runs(context.Background())
	if len(runs) != 1 || runs[0].Status != RunDone || runs[0].NewCount != 2 || runs[0].SkippedCount != 1 {
		t.Fatalf("runs = %+v", runs)
	}
}

func TestFailedRunKeepsTheReason(t *testing.T) {
	store := &fakeStore{}
	runner := &gateRunner{release: make(chan struct{}), err: errors.New("list page 1: status 503")}
	close(runner.release)
	svc := NewService(context.Background(), store, runner, "fake-blog")
	if _, err := svc.StartCollect(context.Background(), 0, "admin"); err != nil {
		t.Fatal(err)
	}
	svc.Wait()
	if r := store.runs[0]; r.Status != RunFailed || r.Error == nil || *r.Error != "list page 1: status 503" {
		t.Fatalf("run = %+v", r)
	}
}

func TestStartCollectRejectsABadLimit(t *testing.T) {
	svc := NewService(context.Background(), &fakeStore{}, &gateRunner{}, "fake-blog")
	_, err := svc.StartCollect(context.Background(), -1, "admin")
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusBadRequest || e.Fields["limit"] == "" {
		t.Fatalf("err = %v", err)
	}
}

func TestSetSource(t *testing.T) {
	store := &fakeStore{posts: []postRow{{LogNo: "1001", Source: post.SourceUnknown, Blocks: []post.Block{{Type: post.BlockText}}}}}
	svc := NewService(context.Background(), store, &gateRunner{}, "")
	got, err := svc.SetSource(context.Background(), "1001", SourceInput{Source: "gemini"}, "admin")
	if err != nil || got.Source != post.SourceGemini || got.BlockCount != 1 {
		t.Fatalf("set = %+v, %v", got, err)
	}
	if _, err := svc.SetSource(context.Background(), "1001", SourceInput{Source: "AI"}, "admin"); err == nil {
		t.Fatal("unknown source must be refused")
	}
	if _, err := svc.SetSource(context.Background(), "9999", SourceInput{Source: "ORIGINAL"}, "admin"); err != ErrPostNotFound {
		t.Fatalf("missing post = %v", err)
	}
}

func TestStatsFiltersByInclusiveDays(t *testing.T) {
	store := &fakeStore{}
	svc := NewService(context.Background(), store, &gateRunner{}, "")
	if _, err := svc.Stats(context.Background(), StatsQuery{From: "2024-03-01", To: "2024-03-31", Source: "original"}); err != nil {
		t.Fatal(err)
	}
	if store.lastFrom.Format(time.RFC3339) != "2024-03-01T00:00:00+09:00" || store.lastTo.Format(time.RFC3339) != "2024-04-01T00:00:00+09:00" {
		t.Fatalf("range = %v ~ %v", store.lastFrom, store.lastTo)
	}
	_, err := svc.Stats(context.Background(), StatsQuery{From: "2024/03/01", Source: "AI"})
	var e *response.Error
	if !errors.As(err, &e) || e.Fields["from"] == "" || e.Fields["source"] == "" {
		t.Fatalf("err = %v", err)
	}
}

func TestRoutesNeedAdmin(t *testing.T) {
	svc := NewService(context.Background(), &fakeStore{}, &gateRunner{}, "")
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	r.Route("/review", NewHandler(svc).Routes)
	cases := []struct {
		role string
		user string
		want int
	}{
		{"", "", http.StatusUnauthorized},
		{"USER", "u1", http.StatusForbidden},
		{"ADMIN", "a1", http.StatusOK},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/review/admin/collect-runs", nil)
		if c.user != "" {
			req.Header.Set(authheader.HeaderUserID, c.user)
			req.Header.Set(authheader.HeaderUserRole, c.role)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Fatalf("%s: %d, want %d", c.role, rec.Code, c.want)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/review/admin/collect", strings.NewReader(`{"limit":3}`))
	req.Header.Set(authheader.HeaderUserID, "a1")
	req.Header.Set(authheader.HeaderUserRole, "ADMIN")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "REVIEW001") {
		t.Fatalf("collect without blog id = %d %s", rec.Code, rec.Body)
	}
}

func TestFailedRunHidesTheBlogID(t *testing.T) {
	store := &fakeStore{}
	runner := &gateRunner{release: make(chan struct{}), err: errors.New(`Get "https://x.test/P?blogId=secret-blog-77": EOF`)}
	close(runner.release)
	svc := NewService(context.Background(), store, runner, "secret-blog-77")
	if _, err := svc.StartCollect(context.Background(), 0, "admin"); err != nil {
		t.Fatal(err)
	}
	svc.Wait()
	runs, _ := svc.Runs(context.Background())
	if e := runs[0].Error; e == nil || strings.Contains(*e, "secret-blog-77") || !strings.Contains(*e, "blogId=***") {
		t.Fatalf("run error = %v", e)
	}
}
