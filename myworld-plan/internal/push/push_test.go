package push

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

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

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	s := &Service{pool: pool, sender: webpush.NewSender(keys, "mailto:test@example.com", nil)}
	var subs []Subscription
	for id, endpoint := range map[string]string{
		"sub-ok":      up.URL + "/" + marker + "?status=201",
		"sub-refused": up.URL + "/" + marker + "?status=500",
		"sub-gone":    up.URL + "/" + marker + "?status=410",
		"sub-down":    down.URL + "/" + marker,
		"sub-broken":  marker + `/"no-scheme"`,
	} {
		subs = append(subs, Subscription{ID: id, Endpoint: endpoint, P256dh: b64(browser.PublicKey().Bytes()), Auth: b64(auth)})
	}
	s.deliver(context.Background(), subs, Payload("테스트", "본문", nil))

	out := logged.String()
	if strings.Contains(out, marker) {
		t.Fatalf("an endpoint is in the log:\n%s", out)
	}
	for _, want := range []string{"sub-ok", "sub-refused", "sub-gone", "sub-down", "sub-broken", "pushHost=127.0.0.1", "발송 결과", "발송 실패", "구독 삭제 실패", "발송 중 오류"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the log:\n%s", want, out)
		}
	}
}

func TestWithoutEndpointKeepsTheReason(t *testing.T) {
	const endpoint = "https://push.example.com/browser-marker"
	err := &url.Error{Op: "Post", URL: endpoint, Err: errors.New("connection refused")}
	if got := withoutEndpoint(err, endpoint); got != "connection refused" {
		t.Fatalf("got %q", got)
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
