package push

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/webpush"
)

/* Every outcome of a send is logged with the row ID and the push host; the endpoint path never is. */
func TestDeliverLogsNoEndpoint(t *testing.T) {
	var logged bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(before)

	newKey := func() *ecdh.PrivateKey {
		k, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	b64 := base64.RawURLEncoding.EncodeToString
	server, browser := newKey(), newKey()
	keys, err := webpush.ParseKeys(b64(server.PublicKey().Bytes()), b64(server.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)

	var followed atomic.Bool
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/followed" {
			followed.Store(true)
		}
		if to := r.URL.Query().Get("to"); to != "" {
			w.Header().Set("Location", to)
		}
		status, _ := strconv.Atoi(r.URL.Query().Get("status"))
		w.WriteHeader(status)
	}))
	defer up.Close()
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	/* Nothing listens there: deleting an expired subscription fails, and that line is checked too. */
	pool, err := pgxpool.New(context.Background(), strings.Replace(down.URL, "http://", "postgres://", 1)+"/none?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	const marker = "browser-marker"
	endpoints, err := webpush.NewEndpoints(up.URL, down.URL)
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{pool: pool, sender: webpush.NewSender(keys, "mailto:test@example.com", endpoints)}
	var subs []Subscription
	for id, endpoint := range map[string]string{
		"sub-ok":      up.URL + "/" + marker + "?status=201",
		"sub-refused": up.URL + "/" + marker + "?status=500",
		"sub-gone":    up.URL + "/" + marker + "?status=410",
		"sub-down":    down.URL + "/" + marker,
		"sub-broken":  marker + `/"no-scheme"`,
		"sub-moved":   up.URL + "/" + marker + "?status=307&to=/followed",
		"sub-badmove": up.URL + "/" + marker + "?status=307&to=" + url.QueryEscape("http://["+marker),
		"sub-other":   "https://other-host.example.com/" + marker,
	} {
		subs = append(subs, Subscription{ID: id, Endpoint: endpoint, P256dh: b64(browser.PublicKey().Bytes()), Auth: b64(auth)})
	}
	s.deliver(context.Background(), subs, Payload("테스트", "본문", nil))

	out := logged.String()
	if strings.Contains(out, marker) {
		t.Fatalf("an endpoint is in the log:\n%s", out)
	}
	if followed.Load() {
		t.Error("a redirect was followed")
	}
	for _, line := range strings.Split(out, "\n") {
		skipped := strings.Contains(line, "sub-broken") || strings.Contains(line, "sub-other")
		if skipped != strings.Contains(line, "발송을 건너뜀") || skipped && (strings.Contains(line, "pushHost") || strings.Contains(line, "other-host")) {
			t.Errorf("skipped send logged as %s", line)
		}
		if strings.Contains(line, "move") && !strings.Contains(line, "발송 실패\" status=307") {
			t.Errorf("redirect logged as %s", line)
		}
	}
	for _, want := range []string{"sub-ok", "sub-refused", "sub-gone", "sub-down", "sub-broken", "sub-moved", "sub-badmove", "sub-other", "pushHost=127.0.0.1", "발송 결과", "발송 실패", "구독 삭제 실패", "발송 중 오류", "연결 실패"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the log:\n%s", want, out)
		}
	}
}

/* Without a pool: a refused value must be answered before the database is touched. */
func TestSubscribeRefusesMalformedValues(t *testing.T) {
	browser, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point := base64.RawURLEncoding.EncodeToString(browser.PublicKey().Bytes())
	auth := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 16))
	const good = "https://web.push.apple.com/abc"
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewHandler(NewService(nil, "", "", "", nil)).Routes(r)
	send := func(method string, body map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/api/v1/plan/push/subscribe", bytes.NewReader(raw))
		req.Header.Set(authheader.HeaderUserID, "user-1")
		req.Header.Set(authheader.HeaderUserRole, "USER")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	for name, body := range map[string]map[string]any{
		"no values":     {},
		"null endpoint": {"endpoint": nil, "p256dh": point, "auth": auth},
		"other host":    {"endpoint": "https://browser-marker.example.com/abc", "p256dh": point, "auth": auth},
		"NUL":           {"endpoint": good + "\x00", "p256dh": point, "auth": auth},
		"too long":      {"endpoint": good + strings.Repeat("a", 1000), "p256dh": point, "auth": auth},
		"p256dh":        {"endpoint": good, "p256dh": "browser-marker", "auth": auth},
		"auth":          {"endpoint": good, "p256dh": point, "auth": "browser-marker"},
	} {
		w := send(http.MethodPost, body)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "COMMON400") || strings.Contains(w.Body.String(), "browser-marker") {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := send(http.MethodDelete, map[string]any{"endpoint": good + "\x00"}); w.Code != http.StatusBadRequest {
		t.Errorf("unsubscribe with NUL: %d", w.Code)
	}
}

func TestExtraOriginsAreOffByDefaultAndWarn(t *testing.T) {
	var logged bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(before)
	const fake = "http://127.0.0.1:9000"
	if NewService(nil, "", "", "", nil).endpoints.Check(fake+"/a") == nil || strings.Contains(logged.String(), "WEB_PUSH_EXTRA_ORIGINS") {
		t.Fatalf("extra origins without a setting: %s", logged.String())
	}
	if NewService(nil, "", "", "", []string{fake}).endpoints.Check(fake+"/a") != nil || !strings.Contains(logged.String(), "level=WARN msg=\"[PushSenderService] 시험용") {
		t.Fatalf("extra origin not accepted with a warning: %s", logged.String())
	}
	if NewService(nil, "", "", "", []string{fake, "broken"}).endpoints.Check(fake+"/a") == nil {
		t.Fatal("a broken setting must be ignored as a whole")
	}
}

func TestFailureKind(t *testing.T) {
	post := func(err error) error {
		return &url.Error{Op: "Post", URL: "https://push.example.com/a", Err: err}
	}
	for want, errs := range map[string][]error{
		"취소됨":      {post(context.Canceled)},
		"시간 초과":    {post(context.DeadlineExceeded), post(&net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded})},
		"연결 실패":    {post(&net.OpError{Op: "dial", Err: errors.New("refused")}), post(io.EOF)},
		"응답 해석 실패": {post(errors.New("malformed"))},
		"요청 준비 실패": {errors.New("p256dh")},
	} {
		for _, err := range errs {
			if got := failureKind(err); got != want {
				t.Errorf("%v = %q, want %q", err, got, want)
			}
		}
	}
}

func TestPayloadLinksTheEvent(t *testing.T) {
	id := "rule~2026-12-10"
	var got map[string]string
	_ = json.Unmarshal(Payload("내일 일정", "내일 일정: 회의", &id), &got)
	if got["title"] != "내일 일정" || got["body"] != "내일 일정: 회의" || got["url"] != "/?eventId=rule~2026-12-10" {
		t.Fatalf("payload %v", got)
	}
	_ = json.Unmarshal(Payload("테스트 알림", "x", nil), &got)
	if got["url"] != "/" {
		t.Fatalf("payload %v", got)
	}
}
