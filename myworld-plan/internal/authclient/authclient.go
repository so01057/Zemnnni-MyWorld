// Package authclient asks myworld-auth for account nicknames, so a calendar member without a
// calendar nickname shows their account nickname instead of a ULID. It calls the auth service
// inside the cluster, not through the gateway. When auth is down or slow, screens must still
// work, so every failure becomes "no nickname".
//
// Java counterpart: AuthUserClient and MemberDisplayNameResolver.
package authclient

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Timeout bounds one lookup, as the Java client's block(2s) did.
const Timeout = 2 * time.Second

// Client calls GET {base}/api/v1/users/{id}/nickname.
type Client struct {
	base string
	http *http.Client
}

// New builds a client for the auth service at base (AUTH_SERVICE_URL).
func New(base string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: Timeout}}
}

// Nickname returns the account nickname, or false when there is none or the call failed.
func (c *Client) Nickname(ctx context.Context, userID string) (string, bool) {
	if c == nil || c.base == "" {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/v1/users/"+url.PathEscape(userID)+"/nickname", nil)
	if err != nil {
		return "", false
	}
	resp, err := c.http.Do(req)
	if err != nil {
		slog.WarnContext(ctx, "[AuthUserClient] 계정 닉네임 조회 실패", "userId", userID, "message", err.Error())
		return "", false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		slog.WarnContext(ctx, "[AuthUserClient] 계정 닉네임 조회 실패", "userId", userID, "status", resp.StatusCode)
		return "", false
	}
	var body struct {
		Data any `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body); err != nil {
		return "", false
	}
	s, ok := body.Data.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", false
	}
	return s, true
}

// Fallback is the name shown when nothing else is known: "멤버 " and the ID's last four
// characters in upper case.
func Fallback(userID string) string {
	tail := userID
	if len(tail) > 4 {
		tail = tail[len(tail)-4:]
	}
	return "멤버 " + strings.ToUpper(tail)
}

// DisplayName picks the calendar nickname, then the account nickname, then Fallback.
func (c *Client) DisplayName(ctx context.Context, userID string, calendarNickname *string) string {
	if calendarNickname != nil && strings.TrimSpace(*calendarNickname) != "" {
		return *calendarNickname
	}
	if n, ok := c.Nickname(ctx, userID); ok {
		return n
	}
	return Fallback(userID)
}
