package dayphoto

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"testing"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
)

/* uploadServer serves one Uploads at /; any other path reads its body without a limit. */
type uploadServer struct {
	t       *testing.T
	uploads *Uploads
	url     string
}

func newUploadServer(t *testing.T, readLimit time.Duration, save func(*http.Request) (any, error)) uploadServer {
	u := NewUploads()
	u.readLimit = readLimit
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		u.Serve(w, r, nil, func([]byte, map[string]string) (any, error) { return save(r) })
	})
	mux.HandleFunc("/other", func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			w.WriteHeader(http.StatusTeapot)
		}
	})
	srv := httptest.NewServer(middleware.Recoverer(authheader.Optional(mux)))
	t.Cleanup(srv.Close)
	return uploadServer{t: t, uploads: u, url: srv.URL}
}

type answer struct {
	status     int
	code       string
	retryAfter string
	err        error
}

var uploadType = "multipart/form-data; boundary=edge"

/* uploadBody is a whole form; the part of it before the file's end is what a stalled client sent. */
func uploadBody(t *testing.T) (whole []byte, insideFile int) {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	if err := mw.SetBoundary("edge"); err != nil {
		t.Fatal(err)
	}
	part, err := mw.CreateFormFile("file", "a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("made up bytes"))
	insideFile = b.Len() - 4
	_ = mw.Close()
	return b.Bytes(), insideFile
}

func (s uploadServer) post(ctx context.Context, user, path string, body io.Reader) answer {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url+path, body)
	if err != nil {
		return answer{err: err}
	}
	req.Header.Set("Content-Type", uploadType)
	req.Header.Set(authheader.HeaderUserID, user)
	req.Header.Set(authheader.HeaderUserRole, authheader.RoleUser)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return answer{err: err}
	}
	defer res.Body.Close()
	var problem struct {
		Code string `json:"code"`
	}
	raw, _ := io.ReadAll(res.Body)
	_ = json.Unmarshal(raw, &problem)
	return answer{status: res.StatusCode, code: problem.Code, retryAfter: res.Header.Get("Retry-After")}
}

func (s uploadServer) upload(user string) answer {
	s.t.Helper()
	whole, _ := uploadBody(s.t)
	return s.post(s.t.Context(), user, "/", bytes.NewReader(whole))
}

/* stall starts an upload that sends the first n bytes of its form; finish sends the rest. */
func (s uploadServer) stall(ctx context.Context, user string, n int) (finish func(), done <-chan answer) {
	whole, _ := uploadBody(s.t)
	body, send := io.Pipe()
	out := make(chan answer, 1)
	go func() { out <- s.post(ctx, user, "/", body) }()
	go func() { _, _ = send.Write(whole[:n]) }()
	return func() {
		_, _ = send.Write(whole[n:])
		_ = send.Close()
	}, out
}

func (s uploadServer) waitHeld(n int) {
	s.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		s.uploads.mu.Lock()
		held, users := s.uploads.all, len(s.uploads.byUser)
		s.uploads.mu.Unlock()
		if held == n && (n > 0 || users == 0) {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("%d slots held by %d users, want %d", held, users, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func saved(*http.Request) (any, error) { return nil, nil }

func (s uploadServer) wantBusy(user string) {
	s.t.Helper()
	if got := s.upload(user); got.status != 503 || got.code != "PLAN055" || got.retryAfter != "3" {
		s.t.Fatalf("no slot free: %+v", got)
	}
	/* The answer does not wait for a body that is still on its way. */
	ctx, cancel := context.WithTimeout(s.t.Context(), 10*time.Second)
	defer cancel()
	_, done := s.stall(ctx, user, 10)
	if got := <-done; got.status != 503 {
		s.t.Fatalf("no slot free, body unfinished: %+v", got)
	}
}

/* 서비스 전체 8개까지, 하나가 끝나면 자리가 돌아온다. */
func TestUploadsInAll(t *testing.T) {
	s := newUploadServer(t, time.Minute, saved)
	_, inside := uploadBody(t)
	var finish []func()
	var done []<-chan answer
	for i, user := range []string{"a", "a", "a", "b", "b", "b", "c", "c"} {
		f, d := s.stall(t.Context(), user, inside)
		finish, done = append(finish, f), append(done, d)
		s.waitHeld(i + 1)
	}
	s.wantBusy("c")
	s.wantBusy("d")
	finish[0]()
	if got := <-done[0]; got.status != 200 {
		t.Fatalf("finished upload: %+v", got)
	}
	if got := s.upload("d"); got.status != 200 {
		t.Fatalf("after one finished: %+v", got)
	}
	for i := 1; i < len(finish); i++ {
		finish[i]()
		if got := <-done[i]; got.status != 200 {
			t.Fatalf("upload %d: %+v", i, got)
		}
	}
	s.waitHeld(0)
}

/* 한 사용자는 3개까지, 끊긴 요청의 자리도 돌아온다. */
func TestUploadsOfOneUser(t *testing.T) {
	s := newUploadServer(t, time.Minute, saved)
	_, inside := uploadBody(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for i := range MaxUserUploads {
		s.stall(ctx, "a", inside)
		s.waitHeld(i + 1)
	}
	s.wantBusy("a")
	if got := s.upload("b"); got.status != 200 {
		t.Fatalf("another user: %+v", got)
	}
	cancel()
	s.waitHeld(0)
	if got := s.upload("a"); got.status != 200 {
		t.Fatalf("after the others were cut off: %+v", got)
	}
}

/* 저장하는 동안에도 자리를 잡고, 실패나 패닉이나 끊김 뒤에는 놓는다. */
func TestUploadsFreeAfterSave(t *testing.T) {
	saving := make(chan struct{})
	var end func(*http.Request) (any, error)
	s := newUploadServer(t, time.Minute, func(r *http.Request) (any, error) {
		saving <- struct{}{}
		return end(r)
	})
	for _, c := range []struct {
		name string
		end  func(*http.Request) (any, error)
		want int
	}{
		{"failure", func(*http.Request) (any, error) { return nil, errors.New("made up") }, 500},
		{"panic", func(*http.Request) (any, error) { panic("made up") }, 500},
		{"cut off", func(r *http.Request) (any, error) { <-r.Context().Done(); return nil, r.Context().Err() }, 0},
	} {
		end = c.end
		ctx, cancel := context.WithCancel(t.Context())
		whole, _ := uploadBody(t)
		done := make(chan answer, 1)
		go func() { done <- s.post(ctx, "a", "/", bytes.NewReader(whole)) }()
		s.waitHeld(1)
		<-saving
		if c.want == 0 {
			cancel()
		}
		if got := <-done; got.status != c.want {
			t.Errorf("%s: %+v", c.name, got)
		}
		cancel()
		s.waitHeld(0)
	}
}

/* 본문을 보내다 멈추면 제한 시간 뒤 408로 끝나고 자리를 놓는다. */
func TestUploadReadLimit(t *testing.T) {
	s := newUploadServer(t, 200*time.Millisecond, func(*http.Request) (any, error) {
		t.Error("saved an upload that did not end")
		return nil, nil
	})
	whole, inside := uploadBody(t)
	for name, n := range map[string]int{"in a header": 10, "in the file": inside, "after the form": len(whole)} {
		_, done := s.stall(t.Context(), "a", n)
		select {
		case got := <-done:
			if got.status != 408 || got.code != "COMMON408" {
				t.Errorf("%s: %+v", name, got)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: still waiting", name)
		}
		s.waitHeld(0)
	}
}

/* 제한은 본문을 읽는 동안만이다: 저장과 같은 연결의 다음 요청에는 남지 않는다. */
func TestUploadReadLimitEnds(t *testing.T) {
	const limit = 300 * time.Millisecond
	s := newUploadServer(t, limit, func(r *http.Request) (any, error) {
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-time.After(2 * limit):
			return nil, nil
		}
	})
	if got := s.upload("a"); got.status != 200 {
		t.Fatalf("slow save: %+v", got)
	}
	reused := false
	ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{GotConn: func(i httptrace.GotConnInfo) { reused = i.Reused }})
	body, send := io.Pipe()
	go func() {
		_, _ = send.Write([]byte("first"))
		time.Sleep(2 * limit)
		_, _ = send.Write([]byte("last"))
		_ = send.Close()
	}()
	if got := s.post(ctx, "a", "/other", body); got.status != 200 || !reused {
		t.Fatalf("next request on the connection (reused %v): %+v", reused, got)
	}
}

/* 한 장씩 차례로 올리면 걸리지 않는다. */
func TestUploadsOneByOne(t *testing.T) {
	s := newUploadServer(t, time.Minute, saved)
	for i := range 5 * MaxUploads {
		if got := s.upload("a"); got.status != 200 {
			t.Fatalf("upload %d: %+v", i, got)
		}
	}
}

/* 기다리겠다고 한 올리기는 자리가 나면 들어가고, 그때까지 자리가 없으면 PLAN055다. */
func TestUploadsWaitForASlot(t *testing.T) {
	u := NewUploads()
	for range MaxUserUploads {
		if !u.enter("a") {
			t.Fatal("a free slot was refused")
		}
	}
	if u.enterWithin(t.Context(), "a", 0) || u.enterWithin(t.Context(), "a", 30*time.Millisecond) {
		t.Fatal("got a slot that nobody gave back")
	}
	const waiting = 5
	in := make(chan bool, waiting)
	for range waiting {
		go func() { in <- u.enterWithin(t.Context(), "a", 10*time.Second) }()
	}
	for i := range waiting {
		u.leave("a")
		if !<-in {
			t.Fatalf("upload %d did not get the slot that became free", i+1)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	go func() { in <- u.enterWithin(ctx, "a", 10*time.Second) }()
	cancel()
	if <-in {
		t.Fatal("a request that ended got a slot")
	}
	for range MaxUserUploads {
		u.leave("a")
	}
	if u.all != 0 || len(u.byUser) != 0 {
		t.Fatalf("%d slots, %d users left", u.all, len(u.byUser))
	}
}
