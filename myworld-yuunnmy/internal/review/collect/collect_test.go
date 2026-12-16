package collect

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

/* memStore keeps saved posts in memory. */
type memStore struct {
	mu    sync.Mutex
	posts map[string]post.Post
}

func newMemStore(known ...string) *memStore {
	s := &memStore{posts: map[string]post.Post{}}
	for _, k := range known {
		s.posts[k] = post.Post{LogNo: k}
	}
	return s
}

func (s *memStore) KnownLogNos(context.Context) (map[string]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]bool{}
	for k := range s.posts {
		out[k] = true
	}
	return out, nil
}

func (s *memStore) SavePost(_ context.Context, p post.Post) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.posts[p.LogNo] = p
	return nil
}

/*
fakeNaver serves a made-up blog: list pages by currentPage and post pages by logNo. A page
number past the last one repeats the last page, the way the real list does.
*/
type fakeNaver struct {
	t        *testing.T
	pages    []string
	posts    map[string][]byte
	mu       sync.Mutex
	requests []string
	agents   []string
}

func (f *fakeNaver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r.URL.Path+"?"+r.URL.RawQuery)
	f.agents = append(f.agents, r.UserAgent())
	f.mu.Unlock()
	q := r.URL.Query()
	if q.Get("blogId") != "fake-blog" {
		http.Error(w, "unknown blog", http.StatusNotFound)
		return
	}
	switch r.URL.Path {
	case "/PostTitleListAsync.naver":
		var n int
		_, _ = fmt.Sscan(q.Get("currentPage"), &n)
		if n < 1 {
			n = 1
		}
		if n > len(f.pages) {
			n = len(f.pages)
		}
		_, _ = w.Write([]byte(f.pages[n-1]))
	case "/PostView.naver":
		body, ok := f.posts[q.Get("logNo")]
		if !ok {
			http.Error(w, "gone", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeNaver) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.requests {
		if strings.HasPrefix(r, path) {
			n++
		}
	}
	return n
}

func listPage(total int, items ...string) string {
	return `{"resultCode":"S","postList":[` + strings.Join(items, ",") + `],"countPerPage":"30","totalCount":"` + fmt.Sprint(total) + `"}`
}

func item(logNo, title, date string) string {
	return `{"logNo":"` + logNo + `","title":"` + title + `","addDate":"` + date + `","categoryNo":"3","memo":"it\'s"}`
}

func newFake(t *testing.T, pages ...string) *fakeNaver {
	return &fakeNaver{t: t, pages: pages, posts: map[string][]byte{
		"1001": readFixture(t, "smarteditor.html"),
		"1002": readFixture(t, "legacy.html"),
		"1003": readFixture(t, "private.html"),
		"1004": readFixture(t, "smarteditor.html"),
	}}
}

/* testCollector records every pause instead of sleeping. */
func testCollector(url string, store Store, pacing Pacing) (*Collector, *[]time.Duration) {
	c := New(url, "fake-blog", store, pacing)
	var slept []time.Duration
	c.sleep = func(ctx context.Context, d time.Duration) error {
		slept = append(slept, d)
		return ctx.Err()
	}
	c.now = func() time.Time { return time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC) }
	return c, &slept
}

func TestRunCollectsSkipsAndStopsAtTotal(t *testing.T) {
	fake := newFake(t,
		listPage(4, item("1004", "%EB%91%90+%EB%B2%88%EC%A7%B8", "2024. 4. 1."), item("1003", "x", "2024. 3. 20.")),
		listPage(4, item("1002", "%EC%98%9B", "2015. 6. 1."), item("1001", "y", "2024. 3. 15.")),
		listPage(4, item("9999", "never", "2000. 1. 1.")),
	)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	store := newMemStore()
	c, slept := testCollector(srv.URL, store, DefaultPacing)

	var progress []Result
	res, err := c.Run(context.Background(), 0, func(r Result) { progress = append(progress, r) })
	if err != nil {
		t.Fatal(err)
	}
	if res != (Result{New: 3, Skipped: 1, Failed: 0}) {
		t.Fatalf("result = %+v", res)
	}
	if fake.count("/PostTitleListAsync.naver") != 2 {
		t.Fatalf("list must stop at totalCount: %v", fake.requests)
	}
	if len(progress) != 4 {
		t.Fatalf("progress = %+v", progress)
	}
	if _, ok := store.posts["1003"]; ok {
		t.Fatal("private post must not be stored")
	}
	legacy := store.posts["1002"]
	if legacy.Editor != post.EditorLegacy || legacy.PublishedAt == nil || legacy.PublishedAt.Format("2006-01-02") != "2015-06-01" {
		t.Fatalf("legacy post = %+v", legacy)
	}
	se := store.posts["1001"]
	if se.Title != "가상 식당 첫 방문 후기" || se.CategoryNo != "3" || se.Source != post.SourceUnknown ||
		se.PublishedAt.Format("2006-01-02 15:04") != "2024-03-15 12:30" {
		t.Fatalf("smart editor post = %+v", se)
	}
	for _, ua := range fake.agents {
		if !strings.HasPrefix(ua, "Mozilla/5.0") {
			t.Fatalf("user agent = %q", ua)
		}
	}

	var pages, posts int
	for _, d := range *slept {
		switch {
		case d == 800*time.Millisecond:
			pages++
		case d >= 1500*time.Millisecond && d <= 2500*time.Millisecond:
			posts++
		default:
			t.Fatalf("unexpected pause %v", d)
		}
	}
	if pages != 1 || posts != 4 {
		t.Fatalf("pauses: %d page, %d post: %v", pages, posts, *slept)
	}
}

func TestRunResumesWithoutRefetching(t *testing.T) {
	fake := newFake(t, listPage(3, item("1002", "a", "2015. 6. 1."), item("1001", "b", "2024. 3. 15."), item("1004", "c", "2024. 4. 1.")))
	srv := httptest.NewServer(fake)
	defer srv.Close()
	store := newMemStore("1001")
	c, _ := testCollector(srv.URL, store, DefaultPacing)

	res, err := c.Run(context.Background(), 0, nil)
	if err != nil || res != (Result{New: 2, Skipped: 1}) {
		t.Fatalf("first run = %+v, %v", res, err)
	}
	res, err = c.Run(context.Background(), 0, nil)
	if err != nil || res != (Result{Skipped: 3}) {
		t.Fatalf("second run = %+v, %v", res, err)
	}
	if fake.count("/PostView.naver") != 2 {
		t.Fatalf("stored posts must not be fetched again: %v", fake.requests)
	}
}

func TestRunStopsWhenAPageBringsNothingNew(t *testing.T) {
	last := listPage(99, item("1004", "c", "2024. 4. 1."))
	fake := newFake(t, listPage(99, item("1001", "a", "2024. 3. 15.")), last)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c, _ := testCollector(srv.URL, newMemStore(), DefaultPacing)

	res, err := c.Run(context.Background(), 0, nil)
	if err != nil || res.New != 2 {
		t.Fatalf("run = %+v, %v", res, err)
	}
	if n := fake.count("/PostTitleListAsync.naver"); n != 3 {
		t.Fatalf("list pages = %d, want 3 (the repeated page ends it)", n)
	}
}

func TestRunHonorsLimitAndCountsFailures(t *testing.T) {
	fake := newFake(t, listPage(3, item("5555", "gone", "2024. 1. 1."), item("1001", "a", "2024. 3. 15."), item("1004", "b", "2024. 4. 1.")))
	srv := httptest.NewServer(fake)
	defer srv.Close()
	store := newMemStore()
	c, _ := testCollector(srv.URL, store, DefaultPacing)

	res, err := c.Run(context.Background(), 2, nil)
	if err != nil || res != (Result{New: 1, Failed: 1}) {
		t.Fatalf("run = %+v, %v", res, err)
	}
	if _, ok := store.posts["1004"]; ok {
		t.Fatal("limit 2 must stop before the third post")
	}
}

func TestRunFailsWhenTheListFails(t *testing.T) {
	srv := httptest.NewServer(newFake(t, `<html>점검 중</html>`))
	defer srv.Close()
	c, _ := testCollector(srv.URL, newMemStore(), DefaultPacing)
	if _, err := c.Run(context.Background(), 0, nil); err == nil {
		t.Fatal("broken list must fail the run")
	}
}

func TestRequestDelayHasAFloor(t *testing.T) {
	c := New("http://unused", "fake-blog", newMemStore(), Pacing{Request: 10 * time.Millisecond, Jitter: -1})
	for range 20 {
		if d := c.requestDelay(); d != MinRequestDelay {
			t.Fatalf("delay = %v, want the %v floor", d, MinRequestDelay)
		}
	}
}

/*
A request that fails below HTTP names its URL, and the URL holds the blog id. Neither the run's
error nor the log lines may carry it.
*/
func TestErrorsAndLogsHideTheBlogID(t *testing.T) {
	const blogID = "secret-blog-77"
	var logs strings.Builder
	var mu sync.Mutex
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return logs.Write(p)
	}), nil)))
	defer slog.SetDefault(prev)

	/* The list answers, every post request has its connection dropped. */
	list := listPage(1, item("1001", "a", "2024. 3. 15."))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/PostTitleListAsync.naver" {
			_, _ = w.Write([]byte(list))
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
	}))
	defer srv.Close()
	c, _ := testCollector(srv.URL, newMemStore(), DefaultPacing)
	c.blogID = blogID
	res, err := c.Run(context.Background(), 0, nil)
	if err != nil || res.Failed != 1 {
		t.Fatalf("run = %+v, %v", res, err)
	}

	/* The list itself unreachable: the run fails with a *url.Error. */
	srv.Close()
	_, err = c.Run(context.Background(), 0, nil)
	if err == nil || strings.Contains(err.Error(), blogID) || !strings.Contains(err.Error(), "blogId="+Redacted) {
		t.Fatalf("run error = %v", err)
	}
	var ue *url.Error
	if !errors.As(err, &ue) {
		t.Fatalf("the cause must still unwrap: %T", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Contains(logs.String(), blogID) || !strings.Contains(logs.String(), Redacted) {
		t.Fatalf("logs:\n%s", logs.String())
	}
}

func TestRedact(t *testing.T) {
	if got := Redact("blogId=a+b&p=a%20b&x=a b", "a b"); got != "blogId=***&p=***&x=***" {
		t.Fatalf("Redact = %q", got)
	}
	if got := Redact("ab ab", "ab"); got != "ab ab" {
		t.Fatalf("a short id must be left alone: %q", got)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
