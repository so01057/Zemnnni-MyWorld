package notification

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
)

// Tokens is what the authorization code was exchanged for.
type Tokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	Scope        string
}

// KakaoClient is KakaoNotificationService: token exchange and refresh, "send to me", unlink.
type KakaoClient struct {
	repo      *Repository
	cipher    *crypto.Cipher
	authURL   string
	apiURL    string
	appKey    string
	appSecret string
}

func NewKakaoClient(repo *Repository, cipher *crypto.Cipher, authURL, apiURL, appKey, appSecret string) *KakaoClient {
	return &KakaoClient{repo: repo, cipher: cipher, authURL: authURL, apiURL: apiURL, appKey: appKey, appSecret: appSecret}
}

// form encodes pairs as FormHttpMessageConverter did, in order.
func form(pairs ...string) []byte {
	var b strings.Builder
	for i := 0; i+1 < len(pairs); i += 2 {
		if b.Len() > 0 {
			b.WriteByte('&')
		}
		b.WriteString(jv.URLEncode(pairs[i]) + "=" + jv.URLEncode(pairs[i+1]))
	}
	return []byte(b.String())
}

const formType = "application/x-www-form-urlencoded"

func (k *KakaoClient) tokenForm(pairs ...string) []byte {
	out := []string{pairs[0], pairs[1], "client_id", k.appKey}
	if !jv.IsBlank(k.appSecret) {
		out = append(out, "client_secret", k.appSecret)
	}
	return form(append(out, pairs[2:]...)...)
}

// asInt is JsonNode.asInt(def) for the token answers.
func asInt(n jv.Node, def int) int { return int(int32(n.AsLong(int64(def)))) }

// plain is err as an error text may carry it (a log line takes logsafe.Error). Kakao's answer to a failed call can
// repeat what was sent (the authorization code), so of a StatusError only the status is kept.
func plain(err error) string {
	var se *httpx.StatusError
	if errors.As(err, &se) {
		return "HTTP " + strconv.Itoa(se.Status)
	}
	return err.Error()
}

// ExchangeCode trades the authorization code for tokens. Any failure is an error with the HTTP
// status of Kakao's answer; the answer itself is neither logged nor passed on. The log says
// whether the app key, secret and redirect URI are set, never their values.
func (k *KakaoClient) ExchangeCode(ctx context.Context, code, redirectURI string) (Tokens, error) {
	slog.InfoContext(ctx, "[KakaoNotificationService] 토큰 교환 요청", "clientIdSet", !jv.IsBlank(k.appKey),
		"redirectUriSet", !jv.IsBlank(redirectURI), "secretSet", !jv.IsBlank(k.appSecret))
	raw, err := httpx.Call(ctx, "POST", k.authURL+"/oauth/token",
		k.tokenForm("grant_type", "authorization_code", "redirect_uri", redirectURI, "code", code), "Content-Type", formType)
	var node jv.Node
	if err == nil {
		node, err = jv.Tree(raw)
	}
	if err != nil {
		slog.ErrorContext(ctx, "[KakaoNotificationService] 코드 교환 실패", "error", logsafe.Error(err))
		return Tokens{}, errors.New("카카오 토큰 교환 실패: " + plain(err))
	}
	return Tokens{
		AccessToken:  node.Path("access_token").AsText(),
		RefreshToken: node.Path("refresh_token").AsTextDefault(""),
		ExpiresIn:    asInt(node.Path("expires_in"), 21600),
		Scope:        node.Path("scope").AsTextDefault(""),
	}, nil
}

// SendToMe sends the text to the user's own KakaoTalk. A send that fails is retried once
// after a forced token refresh. A stored token that no longer decrypts is an error.
func (k *KakaoClient) SendToMe(ctx context.Context, auth *KakaoAuth, text string) error {
	token, err := k.validToken(ctx, auth)
	if err != nil {
		return err
	}
	if token == "" {
		slog.WarnContext(ctx, "[KakaoNotificationService] 유효한 카카오 토큰 없음", "userId", auth.UserID)
		return nil
	}
	if !k.send(ctx, auth.UserID, token, text) {
		slog.InfoContext(ctx, "[KakaoNotificationService] 발송 실패, 토큰 강제 갱신 후 재시도", "userId", auth.UserID)
		if refreshed := k.refresh(ctx, auth); refreshed != "" {
			k.send(ctx, auth.UserID, refreshed, text)
		}
	}
	return nil
}

func (k *KakaoClient) send(ctx context.Context, userID, token, text string) bool {
	_, err := httpx.Call(ctx, "POST", k.apiURL+"/v2/api/talk/memo/default/send", form("template_object", textTemplate(text)),
		"Authorization", "Bearer "+token, "Content-Type", formType)
	if err != nil {
		slog.WarnContext(ctx, "[KakaoNotificationService] 카카오톡 발송 실패", "userId", userID, "error", logsafe.Error(err))
		return false
	}
	slog.InfoContext(ctx, "[KakaoNotificationService] 카카오톡 발송 완료", "userId", userID)
	return true
}

func textTemplate(text string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]any{"object_type": "text", "text": text,
		"link": map[string]string{"web_url": "about:blank", "mobile_web_url": "about:blank"}})
	return strings.TrimRight(buf.String(), "\n")
}

// validToken decrypts the access token while it has more than 10 minutes left, else refreshes.
func (k *KakaoClient) validToken(ctx context.Context, auth *KakaoAuth) (string, error) {
	if auth.AccessToken == nil {
		return "", nil
	}
	if auth.TokenExpiresAt != nil && auth.TokenExpiresAt.After(httpx.Now().Add(10*time.Minute)) {
		return k.cipher.Decrypt(*auth.AccessToken)
	}
	return k.refresh(ctx, auth), nil
}

// refresh gets a new access token (and a new refresh token when Kakao rotates it) and stores
// them. Failures give "".
func (k *KakaoClient) refresh(ctx context.Context, auth *KakaoAuth) string {
	if auth.RefreshToken == nil {
		return ""
	}
	token, err := func() (string, error) {
		refresh, err := k.cipher.Decrypt(*auth.RefreshToken)
		if err != nil {
			return "", err
		}
		raw, err := httpx.Call(ctx, "POST", k.authURL+"/oauth/token",
			k.tokenForm("grant_type", "refresh_token", "refresh_token", refresh), "Content-Type", formType)
		if err != nil {
			return "", err
		}
		node, err := jv.Tree(raw)
		if err != nil {
			return "", err
		}
		access := node.Path("access_token").AsText()
		enc, err := k.cipher.Encrypt(access)
		if err != nil {
			return "", err
		}
		expires := httpx.Now().Add(time.Duration(asInt(node.Path("expires_in"), 21600)) * time.Second)
		auth.AccessToken, auth.TokenExpiresAt = &enc, &expires
		if !node.Path("refresh_token").Missing() {
			encRefresh, err := k.cipher.Encrypt(node.Path("refresh_token").AsText())
			if err != nil {
				return "", err
			}
			auth.RefreshToken = &encRefresh
		}
		if err := k.repo.SaveKakaoAuth(ctx, *auth); err != nil {
			return "", err
		}
		slog.InfoContext(ctx, "[KakaoNotificationService] 카카오 토큰 갱신 완료", "userId", auth.UserID)
		return access, nil
	}()
	if err != nil {
		slog.ErrorContext(ctx, "[KakaoNotificationService] 카카오 토큰 갱신 실패", "userId", auth.UserID, "error", logsafe.Error(err))
		return ""
	}
	return token
}

// Unlink disconnects the app on Kakao's side so a reconnect asks for consent again. Every
// failure is logged and ignored.
func (k *KakaoClient) Unlink(ctx context.Context, auth *KakaoAuth) {
	token, err := k.validToken(ctx, auth)
	if err != nil {
		slog.WarnContext(ctx, "[KakaoNotificationService] 카카오 앱 unlink 실패 (무시)", "error", logsafe.Error(err))
		return
	}
	if token == "" {
		slog.WarnContext(ctx, "[KakaoNotificationService] unlink 스킵: 유효한 토큰 없음", "userId", auth.UserID)
		return
	}
	if _, err := httpx.Call(ctx, "POST", k.apiURL+"/v1/user/unlink", nil, "Authorization", "Bearer "+token); err != nil {
		slog.WarnContext(ctx, "[KakaoNotificationService] 카카오 앱 unlink 실패 (무시)", "error", logsafe.Error(err))
		return
	}
	slog.InfoContext(ctx, "[KakaoNotificationService] 카카오 앱 unlink 완료", "userId", auth.UserID)
}

// ConnectResult is the kakao= value the callback sends the browser back with.
type ConnectResult string

const (
	Connected ConnectResult = "connected"
	NoConsent ConnectResult = "no_consent"
	Failed    ConnectResult = "error"
)

// StateStore keeps the one-time OAuth states (inv_kakao_oauth_state).
type StateStore interface {
	PutState(ctx context.Context, state, userID string, now, expiresAt time.Time) error
	TakeState(ctx context.Context, state *string, now time.Time) (*string, error)
}

// TokenSaver stores encrypted tokens and clears them.
type TokenSaver interface {
	SaveKakaoTokens(ctx context.Context, userID string, access, refresh *string, expiresAt time.Time) error
	DisconnectKakao(ctx context.Context, userID string) error
	KakaoAuth(ctx context.Context, userID string) (*KakaoAuth, error)
}

// Kakao is the part of KakaoClient the connect flow uses.
type Kakao interface {
	ExchangeCode(ctx context.Context, code, redirectURI string) (Tokens, error)
	Unlink(ctx context.Context, auth *KakaoAuth)
}

// Encrypter encrypts tokens before they are stored.
type Encrypter interface {
	Encrypt(plain string) (string, error)
}

// ConnectService is KakaoConnectService.
type ConnectService struct {
	states      StateStore
	tokens      TokenSaver
	kakao       Kakao
	cipher      Encrypter
	authURL     string
	appKey      string
	redirectURI string
}

func NewConnectService(states StateStore, tokens TokenSaver, kakao Kakao, cipher Encrypter, authURL, appKey, redirectURI string) *ConnectService {
	return &ConnectService{states: states, tokens: tokens, kakao: kakao, cipher: cipher, authURL: authURL, appKey: appKey, redirectURI: redirectURI}
}

const stateTTL = 5 * time.Minute

// AuthURL stores a new state valid for five minutes and returns Kakao's authorize URL.
func (c *ConnectService) AuthURL(ctx context.Context, userID string) (string, error) {
	if jv.IsBlank(c.appKey) {
		return "", httpx.ErrKakaoNotConfigured
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	state := hex.EncodeToString(b)
	now := httpx.Now()
	if err := c.states.PutState(ctx, state, userID, now, now.Add(stateTTL)); err != nil {
		return "", err
	}
	url := c.authURL + "/oauth/authorize?client_id=" + c.appKey + "&redirect_uri=" + jv.URLEncode(c.redirectURI) +
		"&response_type=code&scope=talk_message&prompt=consent&state=" + state
	slog.InfoContext(ctx, "[KakaoConnectService] 카카오 OAuth URL 생성", "userId", userID, "redirectUriSet", !jv.IsBlank(c.redirectURI))
	return url, nil
}

// Connect takes the state once, exchanges the code and stores the tokens encrypted. Without
// the talk_message scope nothing is stored. A state that matches nothing is logged as present or
// not and how long, never as its value: it comes from the query of a public callback.
func (c *ConnectService) Connect(ctx context.Context, code string, state *string) (ConnectResult, error) {
	userID, err := c.states.TakeState(ctx, state, httpx.Now())
	if err != nil {
		return Failed, err
	}
	if userID == nil {
		length := 0
		if state != nil {
			length = len(*state)
		}
		slog.WarnContext(ctx, "[KakaoConnectService] 카카오 콜백: state 불일치 또는 만료", "statePresent", state != nil, "stateLen", length)
		return Failed, nil
	}
	t, err := c.kakao.ExchangeCode(ctx, code, c.redirectURI)
	if err != nil {
		return Failed, err
	}
	if !strings.Contains(t.Scope, "talk_message") {
		slog.WarnContext(ctx, "[KakaoConnectService] 카카오 콜백: talk_message 미동의", "userId", *userID, "scope", t.Scope)
		return NoConsent, nil
	}
	access, err := c.cipher.Encrypt(t.AccessToken)
	if err != nil {
		return Failed, err
	}
	var refresh *string
	if !jv.IsBlank(t.RefreshToken) {
		enc, err := c.cipher.Encrypt(t.RefreshToken)
		if err != nil {
			return Failed, err
		}
		refresh = &enc
	}
	if err := c.tokens.SaveKakaoTokens(ctx, *userID, &access, refresh, httpx.Now().Add(time.Duration(t.ExpiresIn)*time.Second)); err != nil {
		return Failed, err
	}
	slog.InfoContext(ctx, "[KakaoConnectService] 카카오 연결 완료", "userId", *userID)
	return Connected, nil
}

// Disconnect unlinks on Kakao's side first, then clears the stored tokens.
func (c *ConnectService) Disconnect(ctx context.Context, userID string) error {
	a, err := c.tokens.KakaoAuth(ctx, userID)
	if err != nil {
		return err
	}
	if a != nil && a.AccessToken != nil {
		c.kakao.Unlink(ctx, a)
	}
	return c.tokens.DisconnectKakao(ctx, userID)
}
