package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

/* itStop is a stop that has time for a draft. itCut gives a draft almost none. */
var (
	itStop = stopPacing{http: 5 * time.Second, drafts: time.Minute, record: 20 * time.Second, idle: 20 * time.Second, cleanup: 20 * time.Second}
	itCut  = stopPacing{http: 5 * time.Second, drafts: 100 * time.Millisecond, record: 20 * time.Second, idle: 20 * time.Second, cleanup: 20 * time.Second}
)

/* itStopOwner owns the made-up reviews of the stop tests. */
var itStopOwner = reviews.Actor{ID: "user-stop-test"}

/* gatedClaude is the fake Claude API holding every answer back until open is called. */
type gatedClaude struct {
	*httptest.Server
	gate chan struct{}
	once sync.Once
}

func newGatedClaude(t *testing.T) *gatedClaude {
	inner := newFakeClaudeAPI(t)
	g := &gatedClaude{gate: make(chan struct{})}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		select {
		case <-g.gate:
		case <-r.Context().Done():
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		inner.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(func() {
		g.open()
		g.Close()
	})
	return g
}

func (g *gatedClaude) open() { g.once.Do(func() { close(g.gate) }) }

/* itServer is one whole server the way main runs it, with a pool of its own and its own fake Claude. */
type itServer struct {
	svc    Service
	claude *gatedClaude
	url    string
	ended  chan struct{}
	signal func(stopPacing)
}

/* startServer starts a server on pool's database. signal is the stop signal; ended closes when the server has stopped. */
func startServer(t *testing.T, pool *pgxpool.Pool, files string) *itServer {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	own, err := pgxpool.NewWithConfig(context.Background(), pool.Config())
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	claude := newGatedClaude(t)
	s := &itServer{claude: claude, url: "http://" + l.Addr().String(), ended: make(chan struct{})}
	s.svc = New(ctx, own, platform.Config{Storage: platform.StorageConfig{LocalDir: files},
		LLM: platform.LLMConfig{Mode: "api", APIKey: itKey, APIBaseURL: claude.URL, Model: "model-small", ModelStrong: "model-strong",
			DailyLimit: 1000},
		Notify: platform.NotifyConfig{Enabled: true}})
	release := takeOver(own, true, itPacing)
	srv := &http.Server{Handler: s.svc.Handler}
	go func() { _ = srv.Serve(l) }()
	var once sync.Once
	s.signal = func(pace stopPacing) {
		once.Do(func() {
			cancel()
			go func() {
				defer close(s.ended)
				if err := s.svc.stop(srv, pace, release, own.Close); err != nil {
					t.Errorf("stop: %v", err)
				}
			}()
		})
	}
	t.Cleanup(func() {
		s.signal(itCut)
		<-s.ended
	})
	return s
}

/* stopped waits for the server to have ended. */
func (s *itServer) stopped(t *testing.T) {
	t.Helper()
	select {
	case <-s.ended:
	case <-time.After(30 * time.Second):
		t.Fatal("the server never ended")
	}
}

/* aliveServers is how many servers hold the lock in this database. */
func aliveServers(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(DISTINCT pid) FROM pg_locks WHERE locktype = 'advisory' AND granted
		AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

type itParts []reviews.Part

func (p *itParts) Next() (*reviews.Part, error) {
	if len(*p) == 0 {
		return nil, io.EOF
	}
	next := (*p)[0]
	*p = (*p)[1:]
	return &next, nil
}

/* readyReview makes a made-up review that a draft can be started for. */
func readyReview(t *testing.T, ctx context.Context, s *itServer) string {
	t.Helper()
	name, concept := "지어낸 식당", itSeedConcept
	r, _, err := s.svc.Reviews.Create(ctx, itStopOwner, reviews.Input{StoreName: &name, Points: &[]string{"가상 국수"},
		Menus: &[]blocks.Menu{{Name: "가상 국수"}}, ConceptID: &concept})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.Reviews.AddPhotos(ctx, itStopOwner, r.ReviewID, &itParts{{Name: "c.webp", Body: bytes.NewReader(itWEBP)},
		{Name: "a.jpg", Body: bytes.NewReader(itJPEG)}, {Name: "b.png", Body: bytes.NewReader(itPNG)}}); err != nil {
		t.Fatal(err)
	}
	return r.ReviewID
}

func startDraft(t *testing.T, ctx context.Context, s *itServer, id string) {
	t.Helper()
	if _, err := s.svc.Reviews.StartDraft(ctx, itStopOwner, id); err != nil {
		t.Fatal(err)
	}
}

/* draftState is the review's drafting flag, its error and how many versions it has. */
func draftState(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string) (drafting, draftError string, drafts int) {
	t.Helper()
	if err := pool.QueryRow(ctx, `SELECT drafting_yn, coalesce(draft_error, ''),
		(SELECT count(*) FROM yu_review_draft d WHERE d.review_id = r.review_id) FROM yu_review r WHERE review_id = $1`,
		id).Scan(&drafting, &draftError, &drafts); err != nil {
		t.Fatal(err)
	}
	return
}

/* stopDatabase is a fresh database with an approved made-up style guide. */
func stopDatabase(t *testing.T, ctx context.Context, name string) *pgxpool.Pool {
	t.Helper()
	pool := freshDatabase(t, ctx, itAdminURL(t), name)
	if on, err := Prepare(ctx, pool, true); err != nil || !on {
		t.Fatalf("migrate: %v, %v", on, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review_style_guide (guide_id, version, status, content, batch_summaries, stats,
			based_on_post_count, post_filter, creator)
		VALUES ('01JITSTOPGUIDE000000000001', 1, 'APPROVED', '지어낸 가이드', '[]', '{}', 1, '{}', 'it')`); err != nil {
		t.Fatal(err)
	}
	return pool
}

/*
TestStopFinishesDraftsIntegration deploys twice while drafts are being written, on a real Postgres
with made-up reviews and a fake Claude: the first server gets the stop signal and goes on with its
draft, the second as well, and the third serves. No draft is closed under the server that writes it,
also after the first server has gone and the second still writes, a draft being written is refused
a second time on another server, and each ends saved with one "ready" notification.
*/
func TestStopFinishesDraftsIntegration(t *testing.T) {
	ctx := context.Background()
	pool, files := stopDatabase(t, ctx, "myworld_yuunnmy_stop_it"), t.TempDir()

	first := startServer(t, pool, files)
	eventually(t, "the first server's lock", func() bool { return aliveServers(t, ctx, pool) == 1 })
	one := readyReview(t, ctx, first)
	startDraft(t, ctx, first, one)
	afterNow()

	second := startServer(t, pool, files)
	eventually(t, "the second server's lock", func() bool { return aliveServers(t, ctx, pool) == 2 })
	first.signal(itStop)
	eventually(t, "the first server closing its door", func() bool {
		resp, err := http.Get(first.url + "/health")
		if err == nil {
			_ = resp.Body.Close()
		}
		return err != nil
	})
	if _, err := second.svc.Reviews.StartDraft(ctx, itStopOwner, one); !errors.Is(err, reviews.ErrDrafting) {
		t.Fatalf("a draft the ending server writes, started again = %v", err)
	}
	two := readyReview(t, ctx, second)
	startDraft(t, ctx, second, two)
	afterNow()

	third := startServer(t, pool, files)
	eventually(t, "the third server's lock", func() bool { return aliveServers(t, ctx, pool) == 3 })
	second.signal(itStop)
	stillDrafting := func(when string, ids ...string) {
		t.Helper()
		time.Sleep(4 * itPacing.settle)
		for _, id := range ids {
			if drafting, draftError, _ := draftState(t, ctx, pool, id); drafting != "Y" || draftError != "" {
				t.Fatalf("%s: drafting %s, error %q", when, drafting, draftError)
			}
		}
		if got := outboxRows(t, ctx, pool); len(got) != 0 {
			t.Fatalf("%s: %+v", when, got)
		}
	}
	stillDrafting("three servers", one, two)

	first.claude.open()
	first.stopped(t)
	if drafting, draftError, drafts := draftState(t, ctx, pool, one); drafting != "N" || draftError != "" || drafts != 1 {
		t.Fatalf("the first server's draft: drafting %s, error %q, %d versions", drafting, draftError, drafts)
	}
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0].Type != "review.draft.done" || got[0].Path != "/reviews/"+one+"/drafts/1" {
		t.Fatalf("the first server's draft = %+v", got)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM yu_notify_outbox`); err != nil {
		t.Fatal(err)
	}
	stillDrafting("the first server gone", two)

	second.claude.open()
	second.stopped(t)
	if drafting, draftError, drafts := draftState(t, ctx, pool, two); drafting != "N" || draftError != "" || drafts != 1 {
		t.Fatalf("the second server's draft: drafting %s, error %q, %d versions", drafting, draftError, drafts)
	}
	time.Sleep(4 * itPacing.settle)
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0].Type != "review.draft.done" || got[0].Path != "/reviews/"+two+"/drafts/1" {
		t.Fatalf("the second server's draft = %+v", got)
	}

	/* The third server is the only one left and rewrites nothing; the first review can be drafted again. */
	third.claude.open()
	startDraft(t, ctx, third, one)
	third.svc.Reviews.Wait()
	if drafting, draftError, drafts := draftState(t, ctx, pool, one); drafting != "N" || draftError != "" || drafts != 2 {
		t.Fatalf("the next draft: drafting %s, error %q, %d versions", drafting, draftError, drafts)
	}
}

/*
TestStopCutsLateDraftsIntegration: a draft that outlasts the wait is cancelled, fails and tells its
owner once, also with the next server already there. A server with no draft ends at once.
*/
func TestStopCutsLateDraftsIntegration(t *testing.T) {
	ctx := context.Background()
	pool, files := stopDatabase(t, ctx, "myworld_yuunnmy_stop_late_it"), t.TempDir()

	late := startServer(t, pool, files)
	eventually(t, "the server's lock", func() bool { return aliveServers(t, ctx, pool) == 1 })
	id := readyReview(t, ctx, late)
	startDraft(t, ctx, late, id)
	afterNow()
	next := startServer(t, pool, files)
	eventually(t, "the next server's lock", func() bool { return aliveServers(t, ctx, pool) == 2 })
	late.signal(itCut)
	late.stopped(t)
	time.Sleep(4 * itPacing.settle)
	if drafting, draftError, drafts := draftState(t, ctx, pool, id); drafting != "N" || draftError == "" || drafts != 0 {
		t.Fatalf("a late draft: drafting %s, error %q, %d versions", drafting, draftError, drafts)
	}
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0].Type != "review.draft.failed" || got[0].Path != "/reviews/"+id {
		t.Fatalf("a late draft = %+v", got)
	}

	began := time.Now()
	next.signal(itStop)
	next.stopped(t)
	if took := time.Since(began); took > 15*time.Second {
		t.Fatalf("a server with no draft took %s to end", took)
	}
}

/*
TestStopCancelsLateDraftsIntegration: the server itself cancels a draft that outlasts the wait and writes
down that it failed. No other server runs, so nobody else could have closed the draft. Claude never
answers, so without the cancel the draft would last past every limit of the stop.
*/
func TestStopCancelsLateDraftsIntegration(t *testing.T) {
	ctx := context.Background()
	pool, files := stopDatabase(t, ctx, "myworld_yuunnmy_stop_cancel_it"), t.TempDir()
	logs := captureLogs(t)
	only := startServer(t, pool, files)
	id := readyReview(t, ctx, only)
	startDraft(t, ctx, only, id)
	only.signal(itCut)
	only.stopped(t)
	if got := logs(); !strings.Contains(got, "남은 작업을 취소한다") || strings.Contains(got, "실패를 남기지 못했다") {
		t.Fatalf("the draft must be cancelled and end within the limit: %s", got)
	}
	if drafting, draftError, drafts := draftState(t, ctx, pool, id); drafting != "N" || draftError == "" || drafts != 0 {
		t.Fatalf("a cancelled draft: drafting %s, error %q, %d versions", drafting, draftError, drafts)
	}
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0].Type != "review.draft.failed" || got[0].Path != "/reviews/"+id {
		t.Fatalf("a cancelled draft = %+v", got)
	}
}

/* stuckProxy stands between a pool and Postgres. Once stuck, connections stay open and nothing comes through. */
type stuckProxy struct {
	net.Listener
	stuck  atomic.Bool
	closed chan struct{}
	mu     sync.Mutex
	conns  []net.Conn
}

func newStuckProxy(t *testing.T, target string) *stuckProxy {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &stuckProxy{Listener: l, closed: make(chan struct{})}
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", target)
			if err != nil {
				_ = in.Close()
				continue
			}
			p.mu.Lock()
			p.conns = append(p.conns, in, out)
			p.mu.Unlock()
			go p.pass(out, in)
			go p.pass(in, out)
		}
	}()
	return p
}

func (p *stuckProxy) pass(to, from net.Conn) {
	defer func() { _ = to.Close() }()
	buf := make([]byte, 32*1024)
	for {
		n, err := from.Read(buf)
		if p.stuck.Load() {
			<-p.closed
			return
		}
		if n > 0 {
			if _, werr := to.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (p *stuckProxy) end() {
	close(p.closed)
	_ = p.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		_ = c.Close()
	}
}

/*
TestStopWithStuckDatabaseIntegration: Postgres stays connected but stops answering, and one connection
never comes back to the pool. A server with no draft still ends, and says it left the cleanup.
*/
func TestStopWithStuckDatabaseIntegration(t *testing.T) {
	ctx := context.Background()
	pool := stopDatabase(t, ctx, "myworld_yuunnmy_stop_stuck_it")
	pc := pool.Config()
	proxy := newStuckProxy(t, net.JoinHostPort(pc.ConnConfig.Host, fmt.Sprint(pc.ConnConfig.Port)))
	pc.ConnConfig.Host, pc.ConnConfig.Port, pc.ConnConfig.Fallbacks = "127.0.0.1", uint16(proxy.Addr().(*net.TCPAddr).Port), nil
	through, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	busy, err := through.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		proxy.end()
		busy.Release()
	})
	serving, signal := context.WithCancel(ctx)
	defer signal()
	svc := New(serving, through, platform.Config{Storage: platform.StorageConfig{LocalDir: t.TempDir()}})
	release := takeOver(through, true, itPacing)
	eventually(t, "the server's lock", func() bool { return aliveServers(t, ctx, pool) == 1 })

	logs := captureLogs(t)
	proxy.stuck.Store(true)
	signal()
	pace := stopPacing{http: time.Second, drafts: time.Minute, record: time.Minute, idle: time.Second, cleanup: time.Second}
	began := time.Now()
	if err := svc.stop(&http.Server{}, pace, release, through.Close); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Fatalf("a stuck database kept the server for %s", took)
	}
	if got := logs(); !strings.Contains(got, "DB 정리가 끝나지 않아") {
		t.Fatalf("the server must say it left the cleanup: %s", got)
	}
}
