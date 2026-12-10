package notification

import (
	"context"
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// testdata/brief_formats_java.txt was printed by MorningBriefService.formatPrice/formatKrw and
// String.format("%+.2f%%") / String.format("%.2f", abs) on the JVM (see testdata/README.md).
func TestBriefFormatsMatchJava(t *testing.T) {
	raw, err := os.ReadFile("testdata/brief_formats_java.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(string(raw), "\r\n", "\n")), "\n") {
		f := strings.Split(line, "|")
		v, err := strconv.ParseFloat(f[0], 64)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{f[0], formatPrice(v, true), formatPrice(v, false), formatKrw(v), pct(v), fixedAbs(v)}
		if strings.Join(got, "|") != line {
			t.Errorf("\n got: %s\nwant: %s", strings.Join(got, "|"), line)
		}
	}
}

func fixedAbs(v float64) string { return jv.Fixed(math.Abs(v), 2, false, false) }

// Java: NotifyTimeFormatTest
func TestNormalizeNotifyTime(t *testing.T) {
	for raw, want := range map[string]string{"09:00": "09:00", "9:00": "09:00", " 7:05 ": "07:05", "00:00": "00:00", "23:59": "23:59"} {
		r := raw
		if got, err := NormalizeNotifyTime(&r); err != nil || got != want {
			t.Errorf("%q = %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"", "24:00", "12:60", "9", "09:5", "0900", "ab:cd", "123:00", "０9:00"} {
		r := raw
		_, err := NormalizeNotifyTime(&r)
		var e *response.Error
		if !errors.As(err, &e) || e.Code != "INV010" || e.Status != 400 ||
			e.Detail != "알림 시각은 HH:mm 형식(00:00~23:59)이어야 합니다: "+raw {
			t.Errorf("%q = %v", raw, err)
		}
	}
	if _, err := NormalizeNotifyTime(nil); err == nil || !strings.HasSuffix(err.(*response.Error).Detail, ": null") {
		t.Errorf("nil = %v", err)
	}
}

type fakeStates struct {
	user  *string
	taken []string
	put   []string
}

func (f *fakeStates) PutState(_ context.Context, state, userID string, now, expiresAt time.Time) error {
	if expiresAt.Sub(now) != 5*time.Minute {
		return errors.New("ttl")
	}
	f.put = append(f.put, state+"@"+userID)
	return nil
}

func (f *fakeStates) TakeState(_ context.Context, state *string, _ time.Time) (*string, error) {
	f.taken = append(f.taken, *state)
	return f.user, nil
}

type fakeTokens struct {
	saved []string
}

func (f *fakeTokens) SaveKakaoTokens(_ context.Context, userID string, access, refresh *string, _ time.Time) error {
	r := "null"
	if refresh != nil {
		r = *refresh
	}
	f.saved = append(f.saved, userID+":"+*access+":"+r)
	return nil
}
func (f *fakeTokens) DisconnectKakao(context.Context, string) error         { return nil }
func (f *fakeTokens) KakaoAuth(context.Context, string) (*KakaoAuth, error) { return nil, nil }

type fakeKakao struct {
	tokens    Tokens
	exchanged int
}

func (f *fakeKakao) ExchangeCode(context.Context, string, string) (Tokens, error) {
	f.exchanged++
	return f.tokens, nil
}
func (f *fakeKakao) Unlink(context.Context, *KakaoAuth) {}

type prefixCipher struct{}

func (prefixCipher) Encrypt(s string) (string, error) { return "enc-" + s, nil }

func u(s string) *string { return &s }

// Java: KakaoConnectServiceTest
func TestKakaoConnect(t *testing.T) {
	ctx := context.Background()
	t.Run("no app key", func(t *testing.T) {
		_, err := NewConnectService(&fakeStates{}, &fakeTokens{}, &fakeKakao{}, prefixCipher{}, "https://kauth.kakao.com", " ", "").AuthURL(ctx, "u1")
		if e, ok := err.(*response.Error); !ok || e.Code != "INV008" || e.Status != 503 {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("auth url", func(t *testing.T) {
		states := &fakeStates{}
		url, err := NewConnectService(states, &fakeTokens{}, &fakeKakao{}, prefixCipher{}, "https://kauth.kakao.com", "APPKEY",
			"https://zemnnni.com/api/v1/invest/notification/kakao/callback?a=1 b").AuthURL(ctx, "u1")
		if err != nil {
			t.Fatal(err)
		}
		prefix := "https://kauth.kakao.com/oauth/authorize?client_id=APPKEY&redirect_uri=" +
			"https%3A%2F%2Fzemnnni.com%2Fapi%2Fv1%2Finvest%2Fnotification%2Fkakao%2Fcallback%3Fa%3D1+b" +
			"&response_type=code&scope=talk_message&prompt=consent&state="
		if !strings.HasPrefix(url, prefix) || len(url) != len(prefix)+32 || len(states.put) != 1 {
			t.Fatalf("url = %s", url)
		}
	})
	t.Run("unknown state", func(t *testing.T) {
		kakao := &fakeKakao{}
		got, err := NewConnectService(&fakeStates{}, &fakeTokens{}, kakao, prefixCipher{}, "", "k", "").Connect(ctx, "code", u("bad"))
		if err != nil || got != Failed || kakao.exchanged != 0 {
			t.Fatalf("got %s %v exchanged %d", got, err, kakao.exchanged)
		}
	})
	t.Run("no talk_message consent", func(t *testing.T) {
		tokens := &fakeTokens{}
		kakao := &fakeKakao{tokens: Tokens{AccessToken: "a", RefreshToken: "r", ExpiresIn: 3600, Scope: "profile_nickname"}}
		got, err := NewConnectService(&fakeStates{user: u("u1")}, tokens, kakao, prefixCipher{}, "", "k", "").Connect(ctx, "code", u("st"))
		if err != nil || got != NoConsent || len(tokens.saved) != 0 {
			t.Fatalf("got %s %v saved %v", got, err, tokens.saved)
		}
	})
	t.Run("connects", func(t *testing.T) {
		tokens := &fakeTokens{}
		kakao := &fakeKakao{tokens: Tokens{AccessToken: "a", RefreshToken: "r", ExpiresIn: 3600, Scope: "talk_message"}}
		got, err := NewConnectService(&fakeStates{user: u("u1")}, tokens, kakao, prefixCipher{}, "", "k", "").Connect(ctx, "code", u("st"))
		if err != nil || got != Connected || strings.Join(tokens.saved, ",") != "u1:enc-a:enc-r" {
			t.Fatalf("got %s %v saved %v", got, err, tokens.saved)
		}
	})
	t.Run("blank refresh token is stored as null", func(t *testing.T) {
		tokens := &fakeTokens{}
		kakao := &fakeKakao{tokens: Tokens{AccessToken: "a", RefreshToken: " ", Scope: "talk_message profile"}}
		if _, err := NewConnectService(&fakeStates{user: u("u1")}, tokens, kakao, prefixCipher{}, "", "k", "").Connect(ctx, "c", u("st")); err != nil {
			t.Fatal(err)
		}
		if strings.Join(tokens.saved, ",") != "u1:enc-a:null" {
			t.Fatalf("saved %v", tokens.saved)
		}
	})
}

func TestKakaoFormsAndTemplate(t *testing.T) {
	if got := string(form("template_object", `{"text":"a b&c"}`)); got != "template_object=%7B%22text%22%3A%22a+b%26c%22%7D" {
		t.Errorf("form = %s", got)
	}
	k := &KakaoClient{appKey: "key", appSecret: ""}
	if got := string(k.tokenForm("grant_type", "refresh_token", "refresh_token", "r/1")); got != "grant_type=refresh_token&client_id=key&refresh_token=r%2F1" {
		t.Errorf("tokenForm = %s", got)
	}
	k.appSecret = "sec"
	if got := string(k.tokenForm("grant_type", "authorization_code", "redirect_uri", "u", "code", "c")); got !=
		"grant_type=authorization_code&client_id=key&client_secret=sec&redirect_uri=u&code=c" {
		t.Errorf("tokenForm = %s", got)
	}
	if got := textTemplate("<b>"); got != `{"link":{"mobile_web_url":"about:blank","web_url":"about:blank"},"object_type":"text","text":"<b>"}` {
		t.Errorf("template = %s", got)
	}
}

func TestMailMessage(t *testing.T) {
	msg := string(Message("noreply@zemnnni.com", "a@b.c", "📊 브리핑 · 2026-12-11", "<p>안녕</p>", time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)))
	for _, want := range []string{"From: noreply@zemnnni.com\r\n", "To: a@b.c\r\n", "Subject: =?UTF-8?b?", "Content-Type: text/html; charset=UTF-8\r\n",
		"Content-Transfer-Encoding: base64\r\n\r\nPHA+7JWI64WVPC9wPg==\r\n"} {
		if !strings.Contains(msg, want) {
			t.Errorf("%q missing in\n%s", want, msg)
		}
	}
}

// memStates keeps states the way the inv_kakao_oauth_state SQL does: PutState clears expired
// rows first, TakeState deletes a live row and returns its user.
type memStates struct {
	rows map[string]struct {
		user    string
		expires time.Time
	}
}

func (m *memStates) PutState(_ context.Context, state, userID string, now, expiresAt time.Time) error {
	for k, r := range m.rows {
		if r.expires.Before(now) {
			delete(m.rows, k)
		}
	}
	m.rows[state] = struct {
		user    string
		expires time.Time
	}{userID, expiresAt}
	return nil
}

func (m *memStates) TakeState(_ context.Context, state *string, now time.Time) (*string, error) {
	if state == nil {
		return nil, nil
	}
	r, ok := m.rows[*state]
	if !ok || r.expires.Before(now) {
		return nil, nil
	}
	delete(m.rows, *state)
	return &r.user, nil
}

func TestKakaoStateRoundTrip(t *testing.T) {
	ctx := context.Background()
	states := &memStates{rows: map[string]struct {
		user    string
		expires time.Time
	}{}}
	tokens := &fakeTokens{}
	kakao := &fakeKakao{tokens: Tokens{AccessToken: "a", RefreshToken: "r", ExpiresIn: 60, Scope: "talk_message"}}
	svc := NewConnectService(states, tokens, kakao, prefixCipher{}, "https://kauth.kakao.com", "APPKEY", "https://x/cb")

	url, err := svc.AuthURL(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	state := url[strings.LastIndex(url, "state=")+len("state="):]
	if len(states.rows) != 1 || states.rows[state].user != "u1" {
		t.Fatalf("stored %v for %s", states.rows, state)
	}
	if exp := states.rows[state].expires.Sub(time.Now().UTC()); exp < 4*time.Minute || exp > 5*time.Minute {
		t.Fatalf("state expires in %s, want 5m on the UTC wall clock", exp)
	}
	if got, err := svc.Connect(ctx, "code", &state); err != nil || got != Connected {
		t.Fatalf("first callback = %s %v", got, err)
	}
	if got, _ := svc.Connect(ctx, "code", &state); got != Failed || kakao.exchanged != 1 {
		t.Fatalf("state must work once: %s, exchanged %d", got, kakao.exchanged)
	}
	if got, _ := svc.Connect(ctx, "code", nil); got != Failed {
		t.Fatalf("no state = %s", got)
	}

	url, _ = svc.AuthURL(ctx, "u2")
	old := url[strings.LastIndex(url, "state=")+len("state="):]
	r := states.rows[old]
	r.expires = time.Now().UTC().Add(-time.Second)
	states.rows[old] = r
	if got, _ := svc.Connect(ctx, "code", &old); got != Failed || kakao.exchanged != 1 {
		t.Fatalf("expired state = %s", got)
	}
	if _, err := svc.AuthURL(ctx, "u3"); err != nil || len(states.rows) != 1 {
		t.Fatalf("a new state clears expired ones: %d rows", len(states.rows))
	}
	if strings.Join(tokens.saved, ",") != "u1:enc-a:enc-r" {
		t.Fatalf("saved %v", tokens.saved)
	}
}
