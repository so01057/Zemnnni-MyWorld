package draftimport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/postadmin"
)

const testRepo = "owner/repo"

// fakeGitHub answers the two endpoints the importer reads. It never reaches api.github.com.
type fakeGitHub struct {
	mu        sync.Mutex
	srv       *httptest.Server
	comments  []map[string]any
	pulls     map[int]map[string]any
	pageSize  int
	calls     []string
	limitNext int
	broken    bool
	foreign   bool
	redirect  string
	nextID    int64
	// order is the field order of a comment in the list answer. The default is GitHub's own,
	// where the body comes after the id, the PR and the author.
	order []string
}

var githubOrder = []string{"issue_url", "id", "user", "created_at", "updated_at", "author_association", "body"}

// encode writes the comments with their fields in f.order, as a map would sort them by name.
func (f *fakeGitHub) encode(list []map[string]any) []byte {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, c := range list {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('{')
		for j, k := range f.order {
			if j > 0 {
				b.WriteByte(',')
			}
			key, _ := json.Marshal(k)
			val, _ := json.Marshal(c[k])
			b.Write(key)
			b.WriteByte(':')
			b.Write(val)
		}
		b.WriteByte('}')
	}
	b.WriteString("]\n")
	return b.Bytes()
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	f := &fakeGitHub{pulls: map[int]map[string]any{}, pageSize: 100, nextID: 1000, order: githubOrder}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

var t0 = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

func draftBody(slug, category string) string {
	return Marker + "\n블로그 초안\n\n````markdown\n---\ntitle: 제목 " + slug + "\nslug: " + slug +
		"\ncategory: " + category + "\ntags: [go]\ndate: 2026-12-20\n---\n\n본문\n\n```go\nx := 1\n```\n````\n"
}

// comment adds a comment on pr at created (and updated) and returns its id.
func (f *fakeGitHub) comment(pr int, assoc, body string, created time.Time) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	f.comments = append(f.comments, map[string]any{
		"id": f.nextID, "body": body, "author_association": assoc,
		"issue_url":  fmt.Sprintf("%s/repos/%s/issues/%d", f.srv.URL, testRepo, pr),
		"created_at": created.Format(time.RFC3339), "updated_at": created.Format(time.RFC3339),
		"user": map[string]any{"login": "someone"},
	})
	return f.nextID
}

func (f *fakeGitHub) edit(id int64, body string, at time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.comments {
		if c["id"] == id {
			c["body"] = body
			c["updated_at"] = at.Format(time.RFC3339)
		}
	}
}

func (f *fakeGitHub) pull(pr int, state string, merged bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := map[string]any{"number": pr, "state": state, "merged_at": nil}
	if merged {
		p["merged_at"] = t0.Format(time.RFC3339)
	}
	f.pulls[pr] = p
}

func (f *fakeGitHub) callCount(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.URL.Path)
	if r.Header.Get("User-Agent") == "" || r.Header.Get("Authorization") != "" {
		http.Error(w, "bad headers", http.StatusBadRequest)
		return
	}
	if f.limitNext > 0 {
		f.limitNext--
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(t0.Add(3*time.Hour).Unix(), 10))
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	if f.redirect != "" {
		http.Redirect(w, r, f.redirect+r.URL.RequestURI(), http.StatusFound)
		return
	}
	if f.broken {
		_, _ = w.Write([]byte(`[{"id": 1, "body": `))
		return
	}
	issuesPath := "/repos/" + testRepo + "/issues/comments"
	pullsPath := "/repos/" + testRepo + "/pulls/"
	switch {
	case r.URL.Path == issuesPath:
		since, err := time.Parse(time.RFC3339, r.URL.Query().Get("since"))
		if err != nil || r.URL.Query().Get("sort") != "updated" || r.URL.Query().Get("direction") != "asc" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		var list []map[string]any
		for _, c := range f.comments {
			if u, _ := time.Parse(time.RFC3339, c["updated_at"].(string)); !u.Before(since) {
				list = append(list, c)
			}
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i]["updated_at"].(string) < list[j]["updated_at"].(string) })
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		size := f.pageSize
		if n, _ := strconv.Atoi(r.URL.Query().Get("per_page")); n > 0 && n < size {
			size = n
		}
		from, to := (page-1)*size, page*size
		if to < len(list) {
			q := r.URL.Query()
			q.Set("page", strconv.Itoa(page+1))
			host := f.srv.URL
			if f.foreign {
				host = "https://evil.example.test"
			}
			w.Header().Set("Link", fmt.Sprintf(`<%s%s?%s>; rel="next"`, host, issuesPath, q.Encode()))
		} else {
			to = len(list)
		}
		if from > len(list) {
			from = len(list)
		}
		_, _ = w.Write(f.encode(list[from:to]))
	case strings.HasPrefix(r.URL.Path, pullsPath):
		n, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, pullsPath))
		p, ok := f.pulls[n]
		if !ok {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(p)
	default:
		http.Error(w, "unknown", http.StatusNotFound)
	}
}

// memStore is Store in memory. failFinish makes the next Finish fail, as if the process
// stopped after the post was saved but before its row was.
type memStore struct {
	since      *time.Time
	rows       map[int]Record
	posts      *fakePosts
	failFinish int
}

func (s *memStore) Since(context.Context) (time.Time, bool, error) {
	if s.since == nil {
		return time.Time{}, false, nil
	}
	return *s.since, true, nil
}

func (s *memStore) SaveSince(_ context.Context, t time.Time) error { s.since = &t; return nil }

func (s *memStore) Find(_ context.Context, pr int) (Record, bool, error) {
	x, ok := s.rows[pr]
	return x, ok, nil
}

func (s *memStore) Insert(_ context.Context, x Record) error {
	if _, ok := s.rows[x.PRNumber]; !ok {
		x.Status = StatusWaiting
		s.rows[x.PRNumber] = x
	}
	return nil
}

func (s *memStore) InsertTooLarge(_ context.Context, x Record) error {
	if _, ok := s.rows[x.PRNumber]; !ok {
		x.Status, x.CommentBody = StatusInvalid, ""
		s.rows[x.PRNumber] = x
	}
	return nil
}

func (s *memStore) ReplaceDraft(_ context.Context, x Record) error {
	old := s.rows[x.PRNumber]
	if old.Status == StatusWaiting || old.Status == StatusInvalid {
		x.Status = StatusWaiting
		s.rows[x.PRNumber] = x
	}
	return nil
}

func (s *memStore) Waiting(context.Context) ([]Record, error) {
	var out []Record
	for _, x := range s.rows {
		if x.Status == StatusWaiting {
			out = append(out, x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PRNumber < out[j].PRNumber })
	return out, nil
}

func (s *memStore) Finish(_ context.Context, pr int, status, reason, postID string) error {
	if s.failFinish > 0 {
		s.failFinish--
		return errors.New("stopped")
	}
	x := s.rows[pr]
	if x.Status == StatusWaiting {
		x.Status, x.Reason, x.PostID = status, reason, postID
		s.rows[pr] = x
	}
	return nil
}

func (s *memStore) FindPost(_ context.Context, slug string, prs []int) (ExistingPost, bool, error) {
	for _, p := range s.posts.list {
		for _, n := range prs {
			if p.in.Slug == slug || p.in.PRNumber == n {
				return ExistingPost{PostID: p.id, Creator: p.actor, PRNumber: p.in.PRNumber}, true, nil
			}
		}
	}
	return ExistingPost{}, false, nil
}

type savedPost struct {
	id    string
	in    postadmin.PostInput
	actor string
}

// fakePosts checks like postadmin: the category must exist and the slug must be free.
type fakePosts struct {
	list       []savedPost
	categories map[string]bool
	creates    int
}

func (p *fakePosts) CreatePost(_ context.Context, in postadmin.PostInput, actor string) (postadmin.PostDetail, error) {
	p.creates++
	if !p.categories[in.CategoryCode] {
		return postadmin.PostDetail{}, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "없는 카테고리입니다.",
			Fields: map[string]string{"categoryCode": "없는 카테고리입니다."}}
	}
	for _, x := range p.list {
		if x.in.Slug == in.Slug {
			return postadmin.PostDetail{}, postadmin.ErrSlugTaken
		}
	}
	id := fmt.Sprintf("01POST%020d", len(p.list)+1)
	p.list = append(p.list, savedPost{id: id, in: in, actor: actor})
	return postadmin.PostDetail{PostItem: postadmin.PostItem{PostID: id, Slug: in.Slug, Status: "DRAFT"}}, nil
}

type harness struct {
	gh    *fakeGitHub
	store *memStore
	posts *fakePosts
	im    *Importer
	now   time.Time
}

func newHarness(t *testing.T, budget int) *harness {
	h := &harness{gh: newFakeGitHub(t), posts: &fakePosts{categories: map[string]bool{"go-study": true}}, now: t0.Add(time.Hour)}
	h.store = &memStore{rows: map[int]Record{}, posts: h.posts}
	h.im = New(testRepo, h.store, h.posts, Options{BaseURL: h.gh.srv.URL, Budget: budget, Now: func() time.Time { return h.now }})
	return h
}

func (h *harness) run(t *testing.T) Result {
	t.Helper()
	res, err := h.im.RunOnce(context.Background())
	if err != nil {
		t.Logf("run error: %v", err)
	}
	return res
}

func (h *harness) status(pr int) string { return h.store.rows[pr].Status }

func TestOnlyOwnerDraftsAreKept(t *testing.T) {
	h := newHarness(t, 0)
	h.gh.comment(10, "NONE", draftBody("from-stranger", "go-study"), t0)
	h.gh.comment(10, "CONTRIBUTOR", draftBody("from-contributor", "go-study"), t0.Add(time.Minute))
	h.gh.comment(11, "MEMBER", draftBody("from-member", "go-study"), t0)
	h.gh.comment(12, "OWNER", "그냥 코멘트, 표시 없음", t0)
	h.gh.pull(10, "closed", true)
	h.gh.pull(11, "closed", true)
	h.run(t)
	if len(h.store.rows) != 0 || len(h.posts.list) != 0 || h.gh.callCount("/repos/"+testRepo+"/pulls/") != 0 {
		t.Fatalf("drafts by anyone but the owner must not be stored: rows=%v posts=%v", h.store.rows, h.posts.list)
	}
}

func TestWaitsForMergeThenSavesDraft(t *testing.T) {
	h := newHarness(t, 0)
	h.gh.comment(20, "OWNER", draftBody("merged-later", "go-study"), t0)
	h.gh.comment(21, "OWNER", draftBody("never-merged", "go-study"), t0)
	h.gh.pull(20, "open", false)
	h.gh.pull(21, "open", false)
	if res := h.run(t); !res.Complete || res.Waiting != 2 || h.status(20) != StatusWaiting || len(h.posts.list) != 0 {
		t.Fatalf("open PRs must wait: %+v rows=%v", res, h.store.rows)
	}
	h.gh.pull(20, "closed", true)
	h.gh.pull(21, "closed", false)
	h.now = h.now.Add(time.Hour)
	res := h.run(t)
	if res.Saved != 1 || res.Closed != 1 || h.status(20) != StatusSaved || h.status(21) != StatusClosed {
		t.Fatalf("after merge: %+v rows=%v", res, h.store.rows)
	}
	p := h.posts.list[0]
	if p.actor != Actor || p.in.Slug != "merged-later" || p.in.PRNumber != 20 || p.in.CategoryCode != "go-study" ||
		!strings.Contains(p.in.Body, "```go") || h.store.rows[20].PostID != p.id {
		t.Fatalf("saved post = %+v", p)
	}
	pullsBefore := h.gh.callCount("/repos/" + testRepo + "/pulls/")
	h.now = h.now.Add(time.Hour)
	h.run(t)
	if h.gh.callCount("/repos/"+testRepo+"/pulls/") != pullsBefore || len(h.posts.list) != 1 {
		t.Fatal("saved and closed PRs must not be checked again")
	}
}

func TestLastDraftCommentWins(t *testing.T) {
	h := newHarness(t, 0)
	first := h.gh.comment(30, "OWNER", draftBody("first-try", "go-study"), t0)
	h.gh.comment(30, "OWNER", draftBody("second-try", "go-study"), t0.Add(time.Minute))
	h.gh.edit(first, draftBody("first-try-edited", "go-study"), t0.Add(2*time.Minute))
	h.gh.comment(30, "NONE", draftBody("stranger-last", "go-study"), t0.Add(3*time.Minute))
	h.gh.pull(30, "closed", true)
	h.run(t)
	if len(h.posts.list) != 1 || h.posts.list[0].in.Slug != "second-try" {
		t.Fatalf("the last posted owner draft must win: %+v", h.posts.list)
	}
}

func TestEditAfterSaveDoesNotRewrite(t *testing.T) {
	h := newHarness(t, 0)
	id := h.gh.comment(40, "OWNER", draftBody("saved-once", "go-study"), t0)
	h.gh.pull(40, "closed", true)
	h.run(t)
	h.gh.edit(id, draftBody("saved-twice", "go-study"), h.now)
	h.gh.comment(40, "OWNER", draftBody("saved-three", "go-study"), h.now)
	h.now = h.now.Add(time.Hour)
	h.run(t)
	if len(h.posts.list) != 1 || h.posts.creates != 1 || h.status(40) != StatusSaved || h.store.rows[40].CommentID != id {
		t.Fatalf("a saved PR must never be written again: posts=%+v rows=%v", h.posts.list, h.store.rows)
	}
}

func TestExistingSlugOrPRIsNotCreated(t *testing.T) {
	h := newHarness(t, 0)
	h.posts.list = []savedPost{
		{id: "01OWNERPOST0000000000000001", in: postadmin.PostInput{Slug: "taken-slug"}, actor: "01owner"},
		{id: "01OWNERPOST0000000000000002", in: postadmin.PostInput{Slug: "other", PRNumber: 51}, actor: "01owner"},
	}
	h.gh.comment(50, "OWNER", draftBody("taken-slug", "go-study"), t0)
	h.gh.comment(51, "OWNER", draftBody("fresh-slug", "go-study"), t0)
	h.gh.pull(50, "closed", true)
	h.gh.pull(51, "closed", true)
	res := h.run(t)
	if res.Exists != 2 || h.posts.creates != 0 || h.status(50) != StatusExists || h.store.rows[50].PostID != "01OWNERPOST0000000000000001" ||
		h.status(51) != StatusExists {
		t.Fatalf("existing posts: %+v rows=%v", res, h.store.rows)
	}
}

func TestInvalidDraftRetriesOnlyAfterEdit(t *testing.T) {
	h := newHarness(t, 0)
	id := h.gh.comment(60, "OWNER", draftBody("bad-category", "no-such"), t0)
	h.gh.comment(61, "OWNER", Marker+"\n블록을 깜빡했다\n", t0)
	h.gh.pull(60, "closed", true)
	h.gh.pull(61, "closed", true)
	h.run(t)
	if h.status(60) != StatusInvalid || !strings.Contains(h.store.rows[60].Reason, "categoryCode: 없는 카테고리입니다.") ||
		h.status(61) != StatusInvalid || h.store.rows[61].Reason == "" {
		t.Fatalf("invalid drafts: %v", h.store.rows)
	}
	h.now = h.now.Add(time.Hour)
	h.run(t)
	if h.posts.creates != 1 {
		t.Fatalf("an unchanged invalid draft must not be tried again, creates=%d", h.posts.creates)
	}
	h.gh.edit(id, draftBody("bad-category", "go-study"), h.now)
	h.now = h.now.Add(time.Hour)
	h.run(t)
	if h.status(60) != StatusSaved || len(h.posts.list) != 1 || h.store.rows[60].Reason != "" {
		t.Fatalf("a fixed draft must be saved: %v", h.store.rows)
	}
}

func TestReadsEveryPage(t *testing.T) {
	h := newHarness(t, 0)
	h.gh.pageSize = 2
	for pr := 70; pr < 75; pr++ {
		h.gh.comment(pr, "OWNER", draftBody(fmt.Sprintf("page-post-%d", pr), "go-study"), t0.Add(time.Duration(pr)*time.Minute))
		h.gh.pull(pr, "closed", true)
	}
	res := h.run(t)
	if !res.Complete || res.Comments != 5 || len(h.posts.list) != 5 || h.gh.callCount("/repos/"+testRepo+"/issues/comments") != 3 {
		t.Fatalf("pages: %+v posts=%d", res, len(h.posts.list))
	}
	if want := h.now.Add(-Overlap); !h.store.since.Equal(want) {
		t.Fatalf("since = %v, want %v", h.store.since, want)
	}
}

func TestFirstRunStartsAtFirstSince(t *testing.T) {
	h := newHarness(t, 0)
	h.gh.comment(80, "OWNER", draftBody("too-old", "go-study"), FirstSince.Add(-time.Hour))
	h.gh.comment(81, "OWNER", draftBody("in-range", "go-study"), FirstSince.Add(time.Hour))
	h.gh.pull(80, "closed", true)
	h.gh.pull(81, "closed", true)
	h.run(t)
	if _, ok := h.store.rows[80]; ok || h.status(81) != StatusSaved {
		t.Fatalf("rows = %v", h.store.rows)
	}
}

func TestBudgetLeavesTheRestForNextRun(t *testing.T) {
	h := newHarness(t, 4)
	h.gh.pageSize = 1
	for pr := 90; pr < 93; pr++ {
		h.gh.comment(pr, "OWNER", draftBody(fmt.Sprintf("budget-%d", pr), "go-study"), t0.Add(time.Duration(pr)*time.Minute))
		h.gh.pull(pr, "closed", true)
	}
	res := h.run(t)
	if res.Complete || len(h.store.rows) != 2 || len(h.posts.list) != 2 || !h.store.since.Equal(t0.Add(91*time.Minute)) {
		t.Fatalf("partial run: %+v rows=%v since=%v", res, h.store.rows, h.store.since)
	}
	for i := 0; i < 4 && len(h.posts.list) < 3; i++ {
		h.now = h.now.Add(time.Hour)
		h.run(t)
	}
	if len(h.posts.list) != 3 {
		t.Fatalf("later runs must finish the rest: %d posts, rows=%v", len(h.posts.list), h.store.rows)
	}
}

func TestRateLimitWaitsForReset(t *testing.T) {
	h := newHarness(t, 0)
	h.gh.comment(100, "OWNER", draftBody("limited", "go-study"), t0)
	h.gh.pull(100, "closed", true)
	h.gh.limitNext = 1
	res, err := h.im.RunOnce(context.Background())
	var limit *rateLimited
	if !errors.As(err, &limit) || !res.RetryAt.Equal(t0.Add(3*time.Hour)) || res.Complete || h.store.since != nil || len(h.store.rows) != 0 {
		t.Fatalf("429: res=%+v err=%v", res, err)
	}
	if calls := len(h.gh.calls); calls != 1 {
		t.Fatalf("a rate limit must stop the run at once, calls=%d", calls)
	}
	h.run(t)
	if h.status(100) != StatusSaved {
		t.Fatalf("after the reset: %v", h.store.rows)
	}
}

func TestForbiddenWithoutLimitIsAnError(t *testing.T) {
	c := &client{now: time.Now}
	resp := &http.Response{StatusCode: http.StatusForbidden, Header: http.Header{"X-Ratelimit-Remaining": {"12"}}}
	if c.rateLimit(resp) != nil {
		t.Fatal("a plain 403 is not a rate limit")
	}
	resp.Header.Set("Retry-After", "60")
	if l := c.rateLimit(resp); l == nil || time.Until(l.Until) < 50*time.Second {
		t.Fatalf("Retry-After must be honoured: %+v", l)
	}
}

func TestBrokenResponseChangesNothing(t *testing.T) {
	h := newHarness(t, 0)
	h.gh.comment(110, "OWNER", draftBody("broken", "go-study"), t0)
	h.gh.pull(110, "closed", true)
	h.gh.broken = true
	res, err := h.im.RunOnce(context.Background())
	if err == nil || res.Complete || h.store.since != nil || len(h.store.rows) != 0 || len(h.posts.list) != 0 {
		t.Fatalf("broken response: res=%+v err=%v", res, err)
	}
	h.gh.broken = false
	h.run(t)
	if h.status(110) != StatusSaved {
		t.Fatalf("next run: %v", h.store.rows)
	}
}

func TestStopsBetweenSaveAndRecord(t *testing.T) {
	h := newHarness(t, 0)
	h.gh.comment(120, "OWNER", draftBody("crash-once", "go-study"), t0)
	h.gh.pull(120, "closed", true)
	h.store.failFinish = 1
	h.run(t)
	if len(h.posts.list) != 1 || h.status(120) != StatusWaiting {
		t.Fatalf("after the stop: posts=%d rows=%v", len(h.posts.list), h.store.rows)
	}
	h.now = h.now.Add(time.Hour)
	h.run(t)
	if len(h.posts.list) != 1 || h.posts.creates != 1 || h.status(120) != StatusSaved || h.store.rows[120].PostID != h.posts.list[0].id {
		t.Fatalf("a restart must not save the post twice: posts=%d rows=%v", len(h.posts.list), h.store.rows)
	}
}

func TestIssueCommentIsClosed(t *testing.T) {
	h := newHarness(t, 0)
	h.gh.comment(130, "OWNER", draftBody("on-an-issue", "go-study"), t0)
	h.run(t)
	if h.status(130) != StatusClosed {
		t.Fatalf("an issue that is no PR: %v", h.store.rows)
	}
}

func TestNeverLeavesTheHost(t *testing.T) {
	h := newHarness(t, 0)
	h.gh.pageSize = 1
	h.gh.foreign = true
	h.gh.comment(140, "OWNER", draftBody("host-a", "go-study"), t0)
	h.gh.comment(141, "OWNER", draftBody("host-b", "go-study"), t0.Add(time.Minute))
	res := h.run(t)
	if !res.Complete || len(h.store.rows) != 1 {
		t.Fatalf("a next link to another host must be dropped: %+v rows=%v", res, h.store.rows)
	}
	c := &client{base: h.gh.srv.URL, http: http.DefaultClient, budget: 5, now: time.Now}
	if _, err := c.get(context.Background(), "https://evil.example.test/repos/x", &[]ghComment{}); err == nil {
		t.Fatal("get must refuse another host")
	}
	if New(testRepo, h.store, h.posts, Options{}).base != "https://api.github.com" {
		t.Fatal("the service reads api.github.com")
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	var mu sync.Mutex
	hits := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		_, _ = w.Write([]byte("[]"))
	}))
	defer other.Close()
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return hits
	}
	h := newHarness(t, 0)
	h.gh.comment(150, "OWNER", draftBody("redirected", "go-study"), t0)
	h.gh.pull(150, "closed", true)
	h.gh.redirect = other.URL
	res, err := h.im.RunOnce(context.Background())
	if err == nil || !strings.Contains(err.Error(), "GitHub 302") || res.Complete || h.store.since != nil || len(h.store.rows) != 0 {
		t.Fatalf("302: res=%+v err=%v since=%v", res, err, h.store.since)
	}
	if count() != 0 {
		t.Fatalf("a redirect must not be followed to another host, hits=%d", count())
	}
	withClient := New(testRepo, h.store, h.posts, Options{BaseURL: h.gh.srv.URL, HTTP: &http.Client{}, Now: func() time.Time { return h.now }})
	if _, err := withClient.RunOnce(context.Background()); err == nil || count() != 0 {
		t.Fatalf("a client passed in must not follow redirects either: err=%v hits=%d", err, count())
	}
	h.gh.redirect = ""
	h.gh.redirect = h.gh.srv.URL + "/elsewhere"
	if _, err := h.im.RunOnce(context.Background()); err == nil || h.gh.callCount("/elsewhere") != 0 {
		t.Fatalf("a redirect on the same host is an error too: err=%v", err)
	}
	h.gh.redirect = ""
	h.run(t)
	if h.status(150) != StatusSaved {
		t.Fatalf("after the redirect is gone: %v", h.store.rows)
	}
}

func TestLargePageIsReadInSmallerPages(t *testing.T) {
	h := newHarness(t, 0)
	h.im.maxBody = 64 << 10
	big := strings.Repeat("가", 3000)
	for i := 0; i < 45; i++ {
		h.gh.comment(900+i, "NONE", big, t0.Add(time.Duration(i)*time.Second))
	}
	h.gh.comment(160, "OWNER", draftBody("after-big-comments", "go-study"), t0.Add(time.Minute))
	h.gh.pull(160, "closed", true)
	res := h.run(t)
	if !res.Complete || h.status(160) != StatusSaved || len(h.posts.list) != 1 {
		t.Fatalf("big comments by others must not stop the import: %+v rows=%v", res, h.store.rows)
	}
	if want := h.now.Add(-Overlap); !h.store.since.Equal(want) {
		t.Fatalf("since = %v, want %v", h.store.since, want)
	}
}

func TestOversizedCommentIsSkipped(t *testing.T) {
	h := newHarness(t, 0)
	h.im.maxBody = 4 << 10
	h.gh.comment(170, "OWNER", draftBody("before-huge", "go-study"), t0)
	h.gh.comment(999, "NONE", strings.Repeat("가", 3000), t0.Add(time.Minute))
	h.gh.comment(171, "OWNER", draftBody("after-huge", "go-study"), t0.Add(2*time.Minute))
	h.gh.pull(170, "closed", true)
	h.gh.pull(171, "closed", true)
	res := h.run(t)
	if !res.Complete || h.status(170) != StatusSaved || h.status(171) != StatusSaved || len(h.store.rows) != 2 {
		t.Fatalf("one comment over the limit must be skipped: %+v rows=%v", res, h.store.rows)
	}
}

// captureLogs returns what the importer logs until the test ends.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func TestOversizedOwnerCommentIsRecordedOnce(t *testing.T) {
	h := newHarness(t, 0)
	h.im.maxBody = 4 << 10
	logs := captureLogs(t)
	h.gh.comment(172, "OWNER", draftBody("before-huge-draft", "go-study"), t0)
	huge := h.gh.comment(173, "OWNER", Marker+"\n"+strings.Repeat("가", 3000), t0.Add(time.Minute))
	h.gh.comment(174, "OWNER", draftBody("after-huge-draft", "go-study"), t0.Add(2*time.Minute))
	for _, pr := range []int{172, 173, 174} {
		h.gh.pull(pr, "closed", true)
	}
	res := h.run(t)
	row := h.store.rows[173]
	if !res.Complete || res.Invalid != 1 || row.Status != StatusInvalid || row.CommentID != huge || row.CommentBody != "" ||
		!row.CommentUpdate.Equal(t0.Add(time.Minute)) || !strings.HasPrefix(row.Reason, reasonTooLarge) || !strings.HasSuffix(row.Reason, "작성자: OWNER") {
		t.Fatalf("the skipped owner comment must leave one failed row without its body: %+v row=%+v", res, row)
	}
	if h.status(172) != StatusSaved || h.status(174) != StatusSaved || len(h.posts.list) != 2 {
		t.Fatalf("the comments around the skipped one must be saved: %v", h.store.rows)
	}
	if out := logs.String(); !strings.Contains(out, "pr=173") || !strings.Contains(out, fmt.Sprintf("commentId=%d", huge)) ||
		!strings.Contains(out, "author=OWNER") || strings.Contains(out, "가가") {
		t.Fatalf("the log must name the PR and the comment and hold no body: %s", out)
	}

	h.now = h.now.Add(time.Hour)
	res = h.run(t)
	if !res.Complete || res.Invalid != 0 || len(h.store.rows) != 3 || len(h.posts.list) != 2 || h.store.rows[173] != row {
		t.Fatalf("a second run must not add or change a row: %+v rows=%v", res, h.store.rows)
	}

	h.gh.edit(huge, draftBody("huge-made-small", "go-study"), t0.Add(3*time.Minute))
	h.now = h.now.Add(time.Hour)
	if h.run(t); h.status(173) != StatusSaved || len(h.posts.list) != 3 {
		t.Fatalf("the comment cut down to size must be saved: %v", h.store.rows)
	}
}

func TestOversizedRowGivesWayToAnyDraft(t *testing.T) {
	h := newHarness(t, 0)
	h.im.maxBody = 4 << 10
	h.gh.comment(175, "OWNER", strings.Repeat("가", 3000), t0.Add(time.Minute))
	h.gh.pull(175, "closed", true)
	h.run(t)
	if h.status(175) != StatusInvalid {
		t.Fatalf("rows = %v", h.store.rows)
	}
	older := h.gh.comment(175, "OWNER", draftBody("older-than-huge", "go-study"), t0)
	h.gh.edit(older, draftBody("older-than-huge", "go-study"), t0.Add(2*time.Minute))
	h.now = h.now.Add(time.Hour)
	if h.run(t); h.status(175) != StatusSaved || h.store.rows[175].CommentID != older {
		t.Fatalf("a draft posted before the skipped comment must still be saved: %v", h.store.rows)
	}
}

func TestOversizedCommentOfUnknownAuthor(t *testing.T) {
	h := newHarness(t, 0)
	h.im.maxBody = 4 << 10
	logs := captureLogs(t)
	h.gh.order = []string{"issue_url", "id", "created_at", "updated_at", "body", "author_association", "user"}
	huge := h.gh.comment(176, "NONE", strings.Repeat("가", 3000), t0)
	res := h.run(t)
	row := h.store.rows[176]
	if !res.Complete || row.Status != StatusInvalid || row.CommentID != huge || !strings.HasSuffix(row.Reason, "모른다") {
		t.Fatalf("an author that could not be read must be recorded as unknown: %+v row=%+v", res, row)
	}
	if out := logs.String(); !strings.Contains(out, "pr=176") || !strings.Contains(out, "author=모름") {
		t.Fatalf("log: %s", out)
	}

	h.gh.order = []string{"body", "issue_url", "id", "created_at", "updated_at", "author_association", "user"}
	h.gh.comment(177, "OWNER", strings.Repeat("가", 3000), t0.Add(time.Minute))
	h.now = h.now.Add(time.Hour)
	if res := h.run(t); !res.Complete || len(h.store.rows) != 1 || !strings.Contains(logs.String(), "기록하지 못함") {
		t.Fatalf("a comment whose id and PR could not be read is only logged: %+v rows=%v logs=%s", res, h.store.rows, logs.String())
	}
}

func TestOversizedStrangerCommentLeavesNoRow(t *testing.T) {
	h := newHarness(t, 0)
	h.im.maxBody = 4 << 10
	logs := captureLogs(t)
	huge := h.gh.comment(178, "NONE", Marker+"\n"+strings.Repeat("가", 3000), t0)
	if res := h.run(t); !res.Complete || len(h.store.rows) != 0 {
		t.Fatalf("a stranger's comment must not add a row: %+v rows=%v", res, h.store.rows)
	}
	if out := logs.String(); !strings.Contains(out, "pr=178") || !strings.Contains(out, fmt.Sprintf("commentId=%d", huge)) || !strings.Contains(out, "author=NONE") {
		t.Fatalf("log: %s", out)
	}
}

func TestPeekCommentStopsAtTheCut(t *testing.T) {
	full := `[{"issue_url":"u","id":7,"user":{"login":"a","id":1},"created_at":"2026-12-20T00:00:00Z","updated_at":"2026-12-20T00:01:00Z","author_association":"OWNER","body":"가나다`
	c := peekComment([]byte(full))
	if c.ID != 7 || c.IssueURL != "u" || c.AuthorAssociation != "OWNER" || c.Body != "" || !c.UpdatedAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("peek = %+v", c)
	}
	for _, head := range []string{"", "{", `[`, `[{"id":"x","issue_url":"u"}]`, `[{"id":`, `[[`} {
		if c := peekComment([]byte(head)); c.ID != 0 || c.IssueURL != "" {
			t.Fatalf("peek(%q) = %+v", head, c)
		}
	}
}

func TestLargePagesKeepTheCursorMoving(t *testing.T) {
	h := newHarness(t, 8)
	h.im.maxBody = 64 << 10
	big := strings.Repeat("가", 3000)
	for i := 0; i < 45; i++ {
		h.gh.comment(900+i, "NONE", big, t0.Add(time.Duration(i)*time.Second))
	}
	h.gh.comment(180, "OWNER", draftBody("far-behind", "go-study"), t0.Add(time.Minute))
	h.gh.pull(180, "closed", true)
	h.run(t)
	if h.store.since != nil || h.im.perPage != 6 {
		t.Fatalf("the first run spends its requests on shrinking the page: since=%v perPage=%d", h.store.since, h.im.perPage)
	}
	h.now = h.now.Add(time.Hour)
	if res := h.run(t); res.Complete || !h.store.since.Equal(t0.Add(23*time.Second)) {
		t.Fatalf("the second run must move the cursor: %+v since=%v", res, h.store.since)
	}
	h.now = h.now.Add(time.Hour)
	if res := h.run(t); !res.Complete || h.im.perPage != maxPerPage {
		t.Fatalf("the third run must reach the end: %+v perPage=%d", res, h.im.perPage)
	}
	if h.status(180) != StatusSaved {
		t.Fatalf("the owner draft must be saved in the end: %v", h.store.rows)
	}
}

func TestTooLargeResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("["))
		_, _ = w.Write([]byte(strings.Repeat(" ", maxBodyBytes)))
		_, _ = w.Write([]byte("]"))
	}))
	defer srv.Close()
	c := &client{base: srv.URL, http: http.DefaultClient, budget: 1, now: time.Now}
	if _, err := c.get(context.Background(), srv.URL+"/x", &[]ghComment{}); err == nil || !errors.Is(err, errTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestValidRepo(t *testing.T) {
	for repo, want := range map[string]bool{"so01057/Zemnnni-MyWorld": true, "a/b.c_d": true, "": false, "a": false,
		"a/b/c": false, "../x": false, "a/b?x=1": false} {
		if ValidRepo(repo) != want {
			t.Errorf("ValidRepo(%q) != %v", repo, want)
		}
	}
}
