package notification

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

/* Every key, code, state and address below is made up, and put together when the test runs. */

type noStates struct{}

func (noStates) PutState(context.Context, string, string, time.Time, time.Time) error { return nil }
func (noStates) TakeState(context.Context, *string, time.Time) (*string, error)       { return nil, nil }

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestKakaoLogsSayPresentOrSetAndNeverTheValue(t *testing.T) {
	ctx := context.Background()
	appKey, appSecret := strings.Repeat("k", 9)+"-app", strings.Repeat("s", 9)+"-app"
	code, state := strings.Repeat("c", 11)+"-once", strings.Repeat("t", 20)+"-once"
	redirect := "https://callback.test/" + strings.Repeat("r", 8)

	/* Kakao answers a wrong code with a text that repeats it */
	var form string
	kakao := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		form = r.PostForm.Encode()
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"authorization code not found for code=` + r.PostForm.Get("code") + `"}`))
	}))
	defer kakao.Close()
	log := captureLog(t)

	client := NewKakaoClient(nil, nil, kakao.URL, kakao.URL, appKey, appSecret)
	connect := NewConnectService(noStates{}, &fakeTokens{}, client, prefixCipher{}, kakao.URL, appKey, redirect)

	/* a callback whose state matches nothing, and one without a state */
	if got, err := connect.Connect(ctx, code, &state); got != Failed || err != nil {
		t.Fatalf("unknown state: %s %v", got, err)
	}
	if got, err := connect.Connect(ctx, code, nil); got != Failed || err != nil {
		t.Fatalf("no state: %s %v", got, err)
	}
	/* a code Kakao refuses */
	_, err := client.ExchangeCode(ctx, code, redirect)
	if err == nil || err.Error() != "카카오 토큰 교환 실패: HTTP 400" {
		t.Fatalf("exchange error = %v", err)
	}
	if !strings.Contains(form, "code="+code) || !strings.Contains(form, "client_id="+appKey) {
		t.Fatalf("the exchange did not send what it should: %s", form)
	}
	if _, err := connect.AuthURL(ctx, "01TESTUSER0000000000000000"); err != nil {
		t.Fatal(err)
	}
	/* a send and an unlink Kakao refuses, with an answer that could hold anything */
	if client.send(ctx, "01TESTUSER0000000000000000", strings.Repeat("a", 12), "text") {
		t.Fatal("the send did not fail")
	}

	out := log.String()
	for name, secret := range map[string]string{"app key": appKey, "app secret": appSecret, "code": code, "state": state,
		"redirect URI": redirect, "Kakao's answer": "error_description", "access token": strings.Repeat("a", 12)} {
		if strings.Contains(out, secret) {
			t.Errorf("the log holds the %s: %s", name, out)
		}
	}
	for _, want := range []string{`"statePresent":true,"stateLen":25`, `"statePresent":false,"stateLen":0`,
		`"clientIdSet":true,"redirectUriSet":true,"secretSet":true`, `"redirectUriSet":true`, `"error":"http-400"`} {
		if !strings.Contains(out, want) {
			t.Errorf("%s missing in the log: %s", want, out)
		}
	}
}
