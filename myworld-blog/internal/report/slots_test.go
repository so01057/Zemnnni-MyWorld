package report

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"
)

/*
saveServer serves the report routes without a database: a report that breaks a rule is read whole
and then answered 400, which is all these tests need. onCheck runs between the reading and that.
*/
type saveServer struct {
	t       *testing.T
	slots   *slots
	url     string
	onCheck func(ctx context.Context)
}

/* savers are who may save here. */
var savers = []string{"a", "b", "other", "usera", "userb", "userc", "userd", "usere", "userf"}

func newSaveServer(t *testing.T, readLimit time.Duration) *saveServer {
	s := &saveServer{t: t, onCheck: func(context.Context) {}}
	ctxs := make(chan context.Context, 2*MaxSaves)
	h := NewHandler(NewService(nil, func() time.Time {
		s.onCheck(<-ctxs)
		return testNow
	}), savers)
	h.slots.readLimit = readLimit
	s.slots = h.slots
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, trace.Middleware, authheader.Optional, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctxs <- r.Context()
			next.ServeHTTP(w, r)
		})
	})
	h.Routes(r)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	s.url = srv.URL + "/reports"
	return s
}

type saveAnswer struct {
	status           int
	code, retryAfter string
	closed           bool
	err              error
}

func (s *saveServer) post(ctx context.Context, user string, body io.Reader) saveAnswer {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, body)
	if err != nil {
		return saveAnswer{err: err}
	}
	req.Header.Set(authheader.HeaderUserID, user)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return saveAnswer{err: err}
	}
	defer res.Body.Close()
	var problem struct{ Code string }
	raw, _ := io.ReadAll(res.Body)
	_ = json.Unmarshal(raw, &problem)
	return saveAnswer{status: res.StatusCode, code: problem.Code, retryAfter: res.Header.Get("Retry-After"), closed: res.Close}
}

const ruleBreaker = `{"kind":"weekly"}`

/* begin starts a save that has sent a part of its body; finish sends the rest. */
func (s *saveServer) begin(ctx context.Context, user string) (finish func(), done <-chan saveAnswer) {
	body, send := io.Pipe()
	out := make(chan saveAnswer, 1)
	go func() { out <- s.post(ctx, user, body) }()
	/* The transport waits for the body even when ctx has ended. */
	context.AfterFunc(ctx, func() { _ = send.CloseWithError(ctx.Err()) })
	go func() { _, _ = io.WriteString(send, ruleBreaker[:5]) }()
	return func() {
		_, _ = io.WriteString(send, ruleBreaker[5:])
		_ = send.Close()
	}, out
}

func (s *saveServer) waitHeld(n int) {
	s.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		s.slots.mu.Lock()
		held, users := s.slots.all, len(s.slots.byUser)
		s.slots.mu.Unlock()
		if held == n && (n > 0 || users == 0) {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("%d slots held by %d users, want %d", held, users, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (s *saveServer) wantRead(user string) {
	s.t.Helper()
	if got := s.post(s.t.Context(), user, strings.NewReader(ruleBreaker)); got.status != 400 || got.code != "COMMON400" {
		s.t.Fatalf("save as %s = %+v", user, got)
	}
}

func (s *saveServer) wantBusy(user string) {
	s.t.Helper()
	busy := saveAnswer{status: 429, code: "COMMON429", retryAfter: "3", closed: true}
	if got := s.post(s.t.Context(), user, strings.NewReader(ruleBreaker)); got != busy {
		s.t.Fatalf("no slot free: %+v", got)
	}
	/* The answer does not wait for the rest of the body. */
	ctx, cancel := context.WithTimeout(s.t.Context(), 10*time.Second)
	defer cancel()
	_, done := s.begin(ctx, user)
	if got := <-done; got != busy {
		s.t.Fatalf("no slot free, body unfinished: %+v", got)
	}
}

/* 전체 한도까지 받고, 하나가 끝나면 자리가 돌아온다. */
func TestSavesInAll(t *testing.T) {
	s := newSaveServer(t, time.Minute)
	var finish []func()
	var done []<-chan saveAnswer
	for i := range MaxSaves {
		f, d := s.begin(t.Context(), "user"+string(rune('a'+i/MaxUserSaves)))
		finish, done = append(finish, f), append(done, d)
		s.waitHeld(i + 1)
	}
	s.wantBusy("other")
	finish[0]()
	if got := <-done[0]; got.status != 400 {
		t.Fatalf("finished save: %+v", got)
	}
	s.wantRead("other")
	for i := 1; i < len(finish); i++ {
		finish[i]()
		if got := <-done[i]; got.status != 400 {
			t.Fatalf("save %d: %+v", i, got)
		}
	}
	s.waitHeld(0)
}

/* 한 사용자가 자기 자리를 다 채워도 다른 사용자는 저장하고, 끊긴 요청의 자리는 돌아온다. */
func TestSavesOfOneUser(t *testing.T) {
	s := newSaveServer(t, time.Minute)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for i := range MaxUserSaves {
		s.begin(ctx, "a")
		s.waitHeld(i + 1)
	}
	s.wantBusy("a")
	s.wantRead("b")
	cancel()
	s.waitHeld(0)
	s.wantRead("a")
}

/* 저장할 수 없는 사용자는 본문을 보내다 말아도 바로 거절되고, 자리를 쓰지 않는다. */
func TestSavesOfOthersTakeNoSlot(t *testing.T) {
	s := newSaveServer(t, time.Minute)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	/* No slot is free, so a save that asks for one gets 429. */
	s.slots.all, s.slots.byUser["a"] = MaxSaves, MaxUserSaves
	for user, want := range map[string]saveAnswer{
		"":         {status: 401, code: "COMMON401", closed: true},
		"outsider": {status: 403, code: "COMMON403", closed: true},
		"A":        {status: 403, code: "COMMON403", closed: true},
	} {
		_, done := s.begin(ctx, user)
		if got := <-done; got != want {
			t.Fatalf("save as %q = %+v, want %+v", user, got, want)
		}
		if got := s.post(ctx, user, strings.NewReader(ruleBreaker)); got != want {
			t.Fatalf("whole save as %q = %+v, want %+v", user, got, want)
		}
	}
	s.wantBusy("a")
}

/* 본문이 제한 시간 안에 다 오지 않으면 408로 끝나고 자리가 돌아온다. */
func TestSaveReadLimit(t *testing.T) {
	s := newSaveServer(t, 200*time.Millisecond)
	_, done := s.begin(t.Context(), "a")
	select {
	case got := <-done:
		if got.status != 408 || got.code != "COMMON408" {
			t.Fatalf("answer = %+v", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting")
	}
	s.waitHeld(0)
	s.wantRead("a")
}

/* 제한은 본문을 읽는 동안만이다: 그 뒤의 저장은 오래 걸려도 끊기지 않는다. */
func TestSaveReadLimitEnds(t *testing.T) {
	const limit = 200 * time.Millisecond
	s := newSaveServer(t, limit)
	s.onCheck = func(ctx context.Context) {
		select {
		case <-ctx.Done():
			t.Error("the request ended during the save")
		case <-time.After(3 * limit):
		}
	}
	s.wantRead("a")
}

/* 차례로 보내면 걸리지 않고, 저장이 패닉으로 끝나도 자리가 돌아온다. */
func TestSavesOneByOne(t *testing.T) {
	s := newSaveServer(t, time.Minute)
	for range 2 * MaxSaves {
		s.wantRead("a")
	}
	s.onCheck = func(context.Context) { panic("made up") }
	if got := s.post(t.Context(), "a", strings.NewReader(ruleBreaker)); got.status != 500 {
		t.Fatalf("panic = %+v", got)
	}
	s.waitHeld(0)
}
