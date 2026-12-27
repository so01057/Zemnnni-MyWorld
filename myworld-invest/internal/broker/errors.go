package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

// FailKind tells why a broker call failed, so the screen can say what the user should do.
type FailKind string

const (
	FailAuth        FailKind = "AUTH"
	FailAccount     FailKind = "ACCOUNT"
	FailUnavailable FailKind = "UNAVAILABLE"
	FailResponse    FailKind = "RESPONSE"
	// FailLimited is a call the broker refused for its rate limit (HTTP 429), or one that was not
	// sent because its turn was too far away. The key is fine.
	FailLimited FailKind = "RATE_LIMITED"
	// FailConfig is a call that cannot work until this service is set up again: an API path
	// missing from the config table, or a token path the broker does not serve (HTTP 404).
	FailConfig FailKind = "CONFIG"
)

// failForbidden only picks the screen text of an auth failure that came as HTTP 403: the broker
// knows the key but refuses the caller (key state, allowed IP). The kind stays FailAuth.
const failForbidden FailKind = "FORBIDDEN"

var failMessages = map[FailKind]string{
	FailAuth:        "증권사 인증에 실패했습니다. 등록한 증권사 키(App Key·App Secret)를 확인해 주세요.",
	failForbidden:   "증권사가 요청을 거절했습니다. 키 상태와 허용 IP를 확인해 주세요.",
	FailAccount:     "증권사 계좌를 찾지 못했습니다. 등록한 계좌번호를 확인해 주세요.",
	FailUnavailable: "증권사 서버가 잠시 응답하지 않습니다. 잠시 후 다시 시도됩니다.",
	FailResponse:    "증권사 응답을 읽지 못했습니다. 잠시 후 다시 시도됩니다.",
	FailLimited:     "증권사 호출 한도를 넘었습니다. 잠시 후 다시 시도됩니다.",
	FailConfig:      "증권사 연결 설정에 문제가 있습니다. 계속되면 관리자에게 알려 주세요.",
}

// APIError is a broker call that failed. Its text carries the broker, the step, and an HTTP
// status or a broker message code, never keys, tokens, account numbers, or response bodies.
// Status is the HTTP status of the answer, 0 when there was none.
type APIError struct {
	Broker string
	Step   string
	Kind   FailKind
	Detail string
	Status int
	// KeyRefused says the broker refused the app key and secret themselves on the token step
	// (Toss only, see tossRefusedKey). Every other auth failure leaves it false.
	KeyRefused bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("[%s] %s 실패 (%s): %s", e.Broker, e.Step, e.Kind, e.Detail)
}

// Failure is the part of the failure that may be logged: the HTTP status of the answer, 0 when
// there was none, and the kind (see logsafe.Error).
func (e *APIError) Failure() (status int, kind string) { return e.Status, string(e.Kind) }

// UserMessage is the text the screen shows for this failure.
func (e *APIError) UserMessage() string {
	if e.Kind == FailAuth && e.Status == http.StatusForbidden {
		return failMessages[failForbidden]
	}
	return failMessages[e.Kind]
}

// UserMessage gives the screen text of a broker failure, or "" when err is not one.
func UserMessage(err error) string {
	var api *APIError
	if errors.As(err, &api) {
		return api.UserMessage()
	}
	return ""
}

func apiError(broker, step string, kind FailKind, detail string) *APIError {
	return &APIError{Broker: broker, Step: step, Kind: kind, Detail: detail}
}

// classify turns a call error into an APIError. A 429 is the rate limit on every step. On the
// token step a 404 is a path the broker does not serve (a setup failure) and every other 4xx is
// an auth failure (wrong or revoked key); elsewhere only 401 and 403 are. 5xx, timeouts, and
// network errors are the broker being unavailable; anything else is an answer we could not read.
func classify(broker, step string, err error) *APIError {
	var api *APIError
	if errors.As(err, &api) {
		return api
	}
	var st *httpx.StatusError
	if errors.As(err, &st) {
		kind := FailResponse
		switch {
		/* a 429 says nothing about the key, on the token step too: it never starts the refusal pause */
		case st.Status == http.StatusTooManyRequests:
			kind = FailLimited
		case st.Status >= 500:
			kind = FailUnavailable
		case step == stepIssue && st.Status == http.StatusNotFound:
			kind = FailConfig
		case st.Status == http.StatusUnauthorized || st.Status == http.StatusForbidden:
			kind = FailAuth
		case step == stepIssue && st.Status >= 400 && st.Status < 500:
			kind = FailAuth
		}
		e := apiError(broker, step, kind, fmt.Sprintf("HTTP %d", st.Status))
		e.Status = st.Status
		return e
	}
	if errors.Is(err, errShape) || errors.Is(err, errNullAccount) || errors.Is(err, errNoPath) {
		kind := FailResponse
		if errors.Is(err, errNullAccount) {
			kind = FailAccount
		}
		if errors.Is(err, errNoPath) {
			kind = FailConfig
		}
		return apiError(broker, step, kind, err.Error())
	}
	if errors.Is(err, errTossBusy) {
		return apiError(broker, step, FailLimited, detailBusy)
	}
	if errors.Is(err, context.Canceled) {
		return apiError(broker, step, FailUnavailable, "요청 취소")
	}
	/* a connection that ended before any answer reads as EOF too, and is no answer */
	var conn *url.Error
	if isDecodeError(err) && !errors.As(err, &conn) {
		return apiError(broker, step, FailResponse, "JSON 아님")
	}
	return apiError(broker, step, FailUnavailable, "연결 실패")
}

const (
	stepIssue        = "토큰 발급"
	stepAccounts     = "계좌 조회"
	stepBalance      = "잔고 조회"
	stepExchangeRate = "환율 조회"
	stepTransactions = "거래내역 조회"
)

// errNoPath is an API path missing from the config table.
var errNoPath = errors.New("API 경로 설정 없음")

// isDecodeError is a body that is not JSON.
func isDecodeError(err error) bool {
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	return errors.As(err, &syn) || errors.As(err, &typ) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF)
}

const (
	codeNonJSON = "non-json"
	codeNone    = "none"
	typeOther   = "other"
	// codeMax is the longest error code kept. From tokenLen on a value could be a token or a
	// key, and has to read as words to stay.
	codeMax  = 40
	tokenLen = 32
	typeMax  = 64
)

// failAttrs is what a failed broker call may log: the kind and detail, and for a 4xx or 5xx
// answer its status, media type, body length (of the httpx.FailBodyMax read at most), and error
// code. The body itself, its message texts, keys, tokens, and account numbers never go in.
func failAttrs(e *APIError, err error) []any {
	attrs := []any{"kind", e.Kind, "detail", e.Detail}
	var st *httpx.StatusError
	if !errors.As(err, &st) {
		return attrs
	}
	return append(attrs, "status", st.Status, "contentType", mediaType(st.ContentType), "bodyLen", len(st.Body),
		"code", errorCode(st.Body))
}

// mediaType is a Content-Type without its parameters, lower-cased, when it is a plain
// type/subtype of at most 64 characters. Anything else, a missing header too, is "other".
func mediaType(contentType string) string {
	mt, _, _ := strings.Cut(contentType, ";")
	mt = strings.ToLower(strings.TrimSpace(mt))
	major, sub, ok := strings.Cut(mt, "/")
	if !ok || len(mt) > typeMax || !mediaToken(major) || !mediaToken(sub) {
		return typeOther
	}
	return mt
}

// mediaToken is one side of type/subtype: it starts with a letter and holds letters, digits,
// and "+.-" only.
func mediaToken(s string) bool {
	return s != "" && isLetter(rune(s[0])) && identifier(s, "+.-")
}

// errorCode reads the one short identifier that says why a broker refused: error (a string, or
// an object's code), code, errorCode, error_code, or msg_cd. A body that is not a JSON object is
// "non-json"; one without such a field, or whose value does not pass codeLike, is "none".
func errorCode(body string) string {
	var m map[string]any
	if json.Unmarshal([]byte(body), &m) != nil || m == nil {
		return codeNonJSON
	}
	candidates := []any{m["error"]}
	if nested, ok := m["error"].(map[string]any); ok {
		candidates = []any{nested["code"]}
	}
	candidates = append(candidates, m["code"], m["errorCode"], m["error_code"], m["msg_cd"])
	for _, v := range candidates {
		if s, ok := v.(string); ok && codeLike(s) {
			return s
		}
	}
	return codeNone
}

// codeLike is s being an error code and not message text, a number, or something that could be
// a token or key: letters, digits, "_" and "-" only, at least one letter, at most 40 characters.
// From 32 characters on it must also read as words (a "_" or "-" in it, letters of one case, and
// a letter that is not a hex digit), since a hex or base64url value does not.
func codeLike(s string) bool {
	if len(s) > codeMax || !identifier(s, "_-") {
		return false
	}
	var letter, upper, lower, sep, nonHex bool
	for _, r := range s {
		switch {
		case r == '_' || r == '-':
			sep = true
		case isLetter(r):
			letter = true
			upper = upper || r <= 'Z'
			lower = lower || r >= 'a'
			nonHex = nonHex || !strings.ContainsRune("abcdefABCDEF", r)
		}
	}
	if len(s) < tokenLen {
		return letter
	}
	return sep && nonHex && !(upper && lower)
}

func isLetter(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }

// identifier is s made of ASCII letters, digits, and the extra characters only.
func identifier(s, extra string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !isLetter(r) && !(r >= '0' && r <= '9') && !strings.ContainsRune(extra, r) {
			return false
		}
	}
	return true
}
