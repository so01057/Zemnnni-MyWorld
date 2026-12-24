package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
)

// failForbidden only picks the screen text of an auth failure that came as HTTP 403: the broker
// knows the key but refuses the caller (key state, allowed IP). The kind stays FailAuth.
const failForbidden FailKind = "FORBIDDEN"

var failMessages = map[FailKind]string{
	FailAuth:        "증권사 인증에 실패했습니다. 등록한 증권사 키(앱 키·시크릿)를 확인해 주세요.",
	failForbidden:   "증권사가 요청을 거절했습니다. 키 상태와 허용 IP를 확인해 주세요.",
	FailAccount:     "증권사 계좌를 찾지 못했습니다. 등록한 계좌번호를 확인해 주세요.",
	FailUnavailable: "증권사 서버가 잠시 응답하지 않습니다. 잠시 후 다시 시도됩니다.",
	FailResponse:    "증권사 응답을 읽지 못했습니다. 잠시 후 다시 시도됩니다.",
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
}

func (e *APIError) Error() string {
	return fmt.Sprintf("[%s] %s 실패 (%s): %s", e.Broker, e.Step, e.Kind, e.Detail)
}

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

// classify turns a call error into an APIError. On the token step every 4xx is an auth
// failure (wrong or revoked key); elsewhere only 401 and 403 are. 5xx, timeouts, and network
// errors are the broker being unavailable; anything else is an answer we could not read.
func classify(broker, step string, err error) *APIError {
	var api *APIError
	if errors.As(err, &api) {
		return api
	}
	var st *httpx.StatusError
	if errors.As(err, &st) {
		kind := FailResponse
		switch {
		case st.Status == http.StatusUnauthorized || st.Status == http.StatusForbidden:
			kind = FailAuth
		case step == stepIssue && st.Status >= 400 && st.Status < 500:
			kind = FailAuth
		case st.Status >= 500 || st.Status == http.StatusTooManyRequests:
			kind = FailUnavailable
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
		return apiError(broker, step, kind, err.Error())
	}
	if errors.Is(err, context.Canceled) {
		return apiError(broker, step, FailUnavailable, "요청 취소")
	}
	if isDecodeError(err) {
		return apiError(broker, step, FailResponse, "JSON 아님")
	}
	return apiError(broker, step, FailUnavailable, "연결 실패")
}

const (
	stepIssue        = "토큰 발급"
	stepAccounts     = "계좌 조회"
	stepBalance      = "잔고 조회"
	stepExchangeRate = "환율 조회"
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
	codeMax     = 64
)

// failAttrs is what a failed broker call may log: the kind and detail, and for a 4xx or 5xx
// answer its status, media type, body length, and error code. The body itself, its message
// texts, keys, tokens, and account numbers never go in.
func failAttrs(e *APIError, err error) []any {
	attrs := []any{"kind", e.Kind, "detail", e.Detail}
	var st *httpx.StatusError
	if !errors.As(err, &st) {
		return attrs
	}
	return append(attrs, "status", st.Status, "contentType", mediaType(st.ContentType), "bodyLen", len(st.Body),
		"code", errorCode(st.Body))
}

// mediaType is a Content-Type without its parameters, "" when it is not a plain type/subtype.
func mediaType(contentType string) string {
	mt, _, _ := strings.Cut(contentType, ";")
	mt = strings.ToLower(strings.TrimSpace(mt))
	if len(mt) > codeMax || !identifier(mt, "/+.-") {
		return ""
	}
	return mt
}

// errorCode reads the one short identifier that says why a broker refused: error (a string, or
// an object's code), code, errorCode, error_code, or msg_cd. A body that is not a JSON object is
// "non-json"; one without such a field, or whose value is not an identifier (so it could be
// message text), is "none". At most 64 characters come back.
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
		s, ok := v.(string)
		if !ok || !identifier(s, "_-") {
			continue
		}
		if len(s) > codeMax {
			s = s[:codeMax]
		}
		return s
	}
	return codeNone
}

// identifier is s made of ASCII letters, digits, and the extra characters only.
func identifier(s, extra string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !letter && !strings.ContainsRune(extra, r) {
			return false
		}
	}
	return true
}
