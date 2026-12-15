package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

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

var failMessages = map[FailKind]string{
	FailAuth:        "증권사 인증에 실패했습니다. 등록한 증권사 키(앱 키·시크릿)를 확인해 주세요.",
	FailAccount:     "증권사 계좌를 찾지 못했습니다. 등록한 계좌번호를 확인해 주세요.",
	FailUnavailable: "증권사 서버가 잠시 응답하지 않습니다. 잠시 후 다시 시도됩니다.",
	FailResponse:    "증권사 응답을 읽지 못했습니다. 잠시 후 다시 시도됩니다.",
}

// APIError is a broker call that failed. Its text carries the broker, the step, and an HTTP
// status or a broker message code, never keys, tokens, account numbers, or response bodies.
type APIError struct {
	Broker string
	Step   string
	Kind   FailKind
	Detail string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("[%s] %s 실패 (%s): %s", e.Broker, e.Step, e.Kind, e.Detail)
}

// UserMessage is the text the screen shows for this failure.
func (e *APIError) UserMessage() string { return failMessages[e.Kind] }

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
		detail := fmt.Sprintf("HTTP %d", st.Status)
		switch {
		case st.Status == http.StatusUnauthorized || st.Status == http.StatusForbidden:
			return apiError(broker, step, FailAuth, detail)
		case step == stepIssue && st.Status >= 400 && st.Status < 500:
			return apiError(broker, step, FailAuth, detail)
		case st.Status >= 500 || st.Status == http.StatusTooManyRequests:
			return apiError(broker, step, FailUnavailable, detail)
		default:
			return apiError(broker, step, FailResponse, detail)
		}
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
