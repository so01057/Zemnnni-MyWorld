// Package httpx holds what every invest handler shares: the INV error codes, reading request
// bodies and parameters with Spring's leniency, and writing results.
//
// Java counterpart: InvestErrorCode and messages.properties, plus the Spring MVC exceptions the
// common GlobalExceptionHandler turned into problem+json.
package httpx

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
)

// INV codes with the same status and wording as InvestErrorCode and messages.properties.
var (
	ErrBrokerKeyNotFound   = &response.Error{Status: http.StatusNotFound, Code: "INV001", Detail: "등록된 증권사 키를 찾을 수 없습니다."}
	ErrBrokerKeyInactive   = &response.Error{Status: http.StatusBadRequest, Code: "INV002", Detail: "비활성화된 증권사 키입니다."}
	ErrOrderTypeInvalid    = &response.Error{Status: http.StatusBadRequest, Code: "INV004", Detail: "주문 유형은 BUY 또는 SELL이어야 합니다."}
	ErrOrderQuantity       = &response.Error{Status: http.StatusBadRequest, Code: "INV005", Detail: "주문 수량은 1 이상이어야 합니다."}
	ErrSettingNotFound     = &response.Error{Status: http.StatusNotFound, Code: "INV006", Detail: "알림 설정을 찾을 수 없습니다."}
	ErrWatchStockNotFound  = &response.Error{Status: http.StatusNotFound, Code: "INV007", Detail: "등록된 종목을 찾을 수 없습니다."}
	ErrKakaoNotConfigured  = &response.Error{Status: http.StatusServiceUnavailable, Code: "INV008", Detail: "카카오 연동이 설정되지 않아 사용할 수 없습니다."}
	ErrNotificationSendErr = &response.Error{Status: http.StatusInternalServerError, Code: "INV009", Detail: "알림 발송 중 오류가 발생했습니다. 잠시 후 다시 시도해 주세요."}
)

// INV011 onward are the hand-written holdings (internal/holding); the Java service had none.
var (
	ErrManualHoldingNotFound  = &response.Error{Status: http.StatusNotFound, Code: "INV011", Detail: "직접 입력한 종목을 찾을 수 없습니다."}
	ErrManualHoldingDuplicate = &response.Error{Status: http.StatusConflict, Code: "INV013", Detail: "같은 계좌 묶음에 이미 있는 종목입니다."}
	ErrManualHoldingLimit     = &response.Error{Status: http.StatusBadRequest, Code: "INV014", Detail: "직접 입력은 200줄까지 할 수 있습니다."}
)

// ErrUnsupportedBroker is INV003 for the broker code as the client sent it.
func ErrUnsupportedBroker(code string) error {
	return &response.Error{Status: http.StatusBadRequest, Code: "INV003", Detail: "지원하지 않는 증권사입니다: " + code}
}

// ErrNotifyTimeInvalid is INV010. Java's MessageFormat prints a null argument as "null".
func ErrNotifyTimeInvalid(raw *string) error {
	v := "null"
	if raw != nil {
		v = *raw
	}
	return &response.Error{Status: http.StatusBadRequest, Code: "INV010", Detail: "알림 시각은 HH:mm 형식(00:00~23:59)이어야 합니다: " + v}
}

// Spring MVC failures, with the detail common-messages.properties gives them (code COMMON400).
var (
	ErrUnreadable   = &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 본문을 읽을 수 없습니다."}
	ErrTypeMismatch = &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값의 형식이 올바르지 않습니다."}
)

// ErrMissingParam is MissingServletRequestParameterException for one parameter.
func ErrMissingParam(name string) error {
	return &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "필수 요청 값이 없습니다: " + name}
}

// Body reads a JSON object body (@RequestBody). Anything unreadable is ErrUnreadable.
func Body(w http.ResponseWriter, r *http.Request) (jv.Body, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		return nil, ErrUnreadable
	}
	b, err := jv.ReadBody(raw)
	if err != nil {
		return nil, ErrUnreadable
	}
	return b, nil
}

// Param is a required @RequestParam: present (even empty) or ErrMissingParam.
func Param(r *http.Request, name string) (string, error) {
	q := r.URL.Query()
	if !q.Has(name) {
		return "", ErrMissingParam(name)
	}
	return q.Get(name), nil
}

// IntParam is an int @RequestParam with a defaultValue: absent or empty gives the default, a
// non-integer is ErrTypeMismatch.
func IntParam(r *http.Request, name string, def int) (int, error) {
	q := r.URL.Query()
	if q.Get(name) == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(q.Get(name), 10, 32)
	if err != nil {
		return 0, ErrTypeMismatch
	}
	return int(n), nil
}

// Reply writes 200 with the success envelope, or the error as problem+json.
func Reply(w http.ResponseWriter, r *http.Request, out any, err error) {
	if err != nil {
		fail(w, r, err)
		return
	}
	response.OK(w, out)
}

// fail answers as response.Fail does, but writes the line of an unexpected error itself: the
// common line holds the request path, which has the stock code in it, and the text of the error.
// This one holds the route pattern and the kind of the error.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	if _, coded := err.(*response.Error); coded {
		response.Fail(w, r, err)
		return
	}
	route := ""
	if rc := chi.RouteContext(r.Context()); rc != nil {
		route = rc.RoutePattern()
	}
	if errors.Is(r.Context().Err(), context.Canceled) && errors.Is(err, context.Canceled) {
		slog.DebugContext(r.Context(), "[InvestController] 클라이언트가 요청을 취소함", "route", route)
		w.WriteHeader(response.StatusClientClosedRequest)
		return
	}
	slog.ErrorContext(r.Context(), "[InvestController] 처리하지 못한 오류", "route", route, "error", logsafe.Error(err))
	response.Fail(w, r, response.ErrInternal)
}

// Field reports a body field that could not be coerced (Jackson's InvalidFormatException).
func Field(err error) error {
	if err != nil {
		return ErrUnreadable
	}
	return nil
}

// Now is LocalDateTime.now() on the Java service: UTC wall clock (the JVM ran in UTC) at
// microsecond precision, the precision of the TIMESTAMP(6) columns.
func Now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// StrParam is a String @RequestParam with a defaultValue: absent or empty gives the default.
func StrParam(r *http.Request, name, def string) string {
	if v := r.URL.Query().Get(name); v != "" {
		return v
	}
	return def
}

// PathVar is a decoded @PathVariable. chi matches on the raw path, so an escaped segment
// ("BRK%2EB") is decoded here as Spring did.
func PathVar(r *http.Request, name string) string {
	v := chi.URLParam(r, name)
	if d, err := url.PathUnescape(v); err == nil {
		return d
	}
	return v
}
