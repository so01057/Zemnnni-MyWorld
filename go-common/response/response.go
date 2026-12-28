// Package response writes the JSON shapes every myworld service returns, so web apps
// read Go and Java services the same way.
//
// Success: {"success": true, "data": ...}            (Java: ApiResponse)
// Page:    {"items": [...], "page", "size", ...}     (Java: PageResponse, inside data)
// Failure: RFC 7807 problem+json with code, traceId  (Java: ProblemDetails)
package response

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/so01057/Zemnnni-MyWorld/go-common/redact"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"
)

type envelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data"`
}

// Page mirrors the Java PageResponse field names.
type Page[T any] struct {
	Items         []T   `json:"items"`
	Page          int   `json:"page"`
	Size          int   `json:"size"`
	HasNext       bool  `json:"hasNext"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int   `json:"totalPages"`
}

// NewPage builds a Page from one page of items and the total count. page is zero-based.
func NewPage[T any](items []T, page, size int, total int64) Page[T] {
	if items == nil {
		items = []T{}
	}
	pages := 0
	if size > 0 {
		pages = int((total + int64(size) - 1) / int64(size))
	}
	return Page[T]{Items: items, Page: page, Size: size, HasNext: page+1 < pages, TotalElements: total, TotalPages: pages}
}

// OK writes 200 with the success envelope.
func OK(w http.ResponseWriter, data any) {
	write(w, http.StatusOK, "application/json", envelope{Success: true, Data: data})
}

// Created writes 201 with the success envelope.
func Created(w http.ResponseWriter, data any) {
	write(w, http.StatusCreated, "application/json", envelope{Success: true, Data: data})
}

// Problem is the error body. Field names match Spring's ProblemDetail plus the
// myworld extensions (code, traceId, errors).
type Problem struct {
	Type     string            `json:"type"`
	Title    string            `json:"title"`
	Status   int               `json:"status"`
	Detail   string            `json:"detail"`
	Instance string            `json:"instance"`
	Code     string            `json:"code"`
	TraceID  string            `json:"traceId"`
	Errors   map[string]string `json:"errors,omitempty"`
}

// Error is a failure a handler can return. Code follows the Java ErrorCode values
// (COMMON404, BLOG001, ...). Detail is shown to the user, so keep it plain.
type Error struct {
	Status int
	Code   string
	Detail string
	Fields map[string]string
}

func (e *Error) Error() string { return e.Code + ": " + e.Detail }

// Common errors shared with myworld-common's CommonErrorCode.
var (
	ErrInvalidRequest = &Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다."}
	ErrUnauthorized   = &Error{Status: http.StatusUnauthorized, Code: "COMMON401", Detail: "로그인이 필요합니다."}
	ErrForbidden      = &Error{Status: http.StatusForbidden, Code: "COMMON403", Detail: "권한이 없습니다."}
	ErrNotFound       = &Error{Status: http.StatusNotFound, Code: "COMMON404", Detail: "대상을 찾을 수 없습니다."}
	ErrInternal       = &Error{Status: http.StatusInternalServerError, Code: "COMMON500", Detail: "서버에서 문제가 생겼습니다."}
)

// StatusClientClosedRequest is the status (nginx's 499) for a request its client canceled.
const StatusClientClosedRequest = 499

// Fail writes err as problem+json. An error that is not *Error becomes COMMON500 and is
// logged; its message never reaches the client. The log names the route (redact.Route), not the
// address; the response body keeps the path as requested.
//
// When the request was canceled and err comes from that cancellation, nobody is waiting for
// an answer: it writes status 499 without a body and logs at Debug. Both must hold, so a
// cancellation inside the server, or a deadline, stays a logged 500.
func Fail(w http.ResponseWriter, r *http.Request, err error) {
	e, ok := err.(*Error)
	if !ok {
		if errors.Is(r.Context().Err(), context.Canceled) && errors.Is(err, context.Canceled) {
			slog.DebugContext(r.Context(), "[response] request canceled by client", "route", redact.Route(r))
			w.WriteHeader(StatusClientClosedRequest)
			return
		}
		slog.ErrorContext(r.Context(), "[response] unhandled error", "route", redact.Route(r), "error", err)
		e = ErrInternal
	}
	write(w, e.Status, "application/problem+json", Problem{
		Type:     "about:blank",
		Title:    http.StatusText(e.Status),
		Status:   e.Status,
		Detail:   e.Detail,
		Instance: r.URL.Path,
		Code:     e.Code,
		TraceID:  trace.FromContext(r.Context()),
		Errors:   e.Fields,
	})
}

func write(w http.ResponseWriter, status int, contentType string, body any) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("[response] write failed", "error", err)
	}
}
