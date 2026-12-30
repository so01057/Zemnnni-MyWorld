package inbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// What a user's own notification (POST /send) is stored as, and its limits.
const (
	SentType = "api.message"
	/* Keeps a user's keys apart from those myworld services use in the same room. */
	sentKeyPrefix = "api:"
	/* Counted in characters, before the prefix. */
	MaxSentKey = 100

	SendLimit  = 60
	SendWindow = time.Minute

	maxSendBody = 16 << 10

	/* Bounds the storing of one request, which goes on when the caller goes away. */
	sendStoreTimeout = 10 * time.Second
)

var (
	errSendTooLarge = &response.Error{Status: http.StatusRequestEntityTooLarge, Code: "COMMON413", Detail: "요청 본문은 16KB를 넘을 수 없습니다."}
	errSendTooMany  = &response.Error{Status: http.StatusTooManyRequests, Code: "COMMON429",
		Detail: fmt.Sprintf("알림은 1분에 %d번까지 보낼 수 있습니다. 잠시 후 다시 보내 주세요.", SendLimit)}
	errSendTooManyToday = &response.Error{Status: http.StatusTooManyRequests, Code: "NOTIFY001", Detail: "오늘 보낼 수 있는 알림 수를 넘었습니다. 내일 다시 보내 주세요."}
	errSendUnavailable  = &response.Error{Status: http.StatusServiceUnavailable, Code: "COMMON503", Detail: "지금은 알림을 보낼 수 없습니다. 잠시 후 다시 보내 주세요."}
)

/* SendInput is the body of POST /send. There is no recipient: it is always the caller. */
type SendInput struct {
	Title     string
	Body      string
	Level     string
	DedupeKey string
}

/* Sent is the answer: the id of the notification, the earlier one's on a repeat. */
type Sent struct {
	ID string `json:"id"`
}

/* refusal is a limit the user went over: how long until it opens again, and whether it is the daily one. The zero value is no refusal. */
type refusal struct {
	wait  time.Duration
	daily bool
}

/* sendLimiter counts a user's send requests over all pods. */
type sendLimiter interface {
	Take(ctx context.Context, userID string) (refusal, error)
}

/*
Send stores a notification the user sends to themselves in the "system" room, through the same
path as a received event. It reports whether a new one was stored; a repeat of a dedupe key
answers with the id of the one already there. Only the newest sendKeep of them stay.
*/
func (s *Service) Send(ctx context.Context, userID string, in SendInput) (*Sent, bool, error) {
	key := in.DedupeKey
	switch {
	case key == "":
		key = ids.NewULID()
	case strings.TrimSpace(key) == "":
		return nil, false, badField(notifyevent.FieldDedupeKey, "비어 있다")
	case utf8.RuneCountInString(key) > MaxSentKey:
		return nil, false, badField(notifyevent.FieldDedupeKey, fmt.Sprintf("%d자를 넘는다", MaxSentKey))
	}
	level := in.Level
	if level == "" {
		level = notifyevent.LevelInfo
	}
	e := notifyevent.Event{Version: notifyevent.Version, EventID: ids.NewULID(), UserID: userID,
		Service: notifyevent.ServiceSystem, Type: SentType, Title: in.Title, Body: in.Body, Level: level,
		DedupeKey: sentKeyPrefix + key, OccurredAt: s.now()}
	if err := e.Validate(); err != nil {
		return nil, false, contractError(err)
	}
	/* A caller that leaves halfway must not leave a stored notification nobody was told about. */
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendStoreTimeout)
	defer cancel()
	/* A second round only when the earlier one was deleted between the insert and the lookup. */
	for range 2 {
		id, stored, err := s.save(ctx, e, s.sendKeep)
		if err != nil {
			return nil, false, err
		}
		if stored {
			return &Sent{ID: id}, true, nil
		}
		id, found, err := s.repo.IDByKey(ctx, userID, e.Service, e.DedupeKey)
		if err != nil {
			return nil, false, err
		}
		if found {
			return &Sent{ID: id}, false, nil
		}
	}
	return nil, false, errors.New("inbox: notification with the same dedupe key keeps disappearing")
}

func badField(field, why string) error {
	return &response.Error{Status: response.ErrInvalidRequest.Status, Code: response.ErrInvalidRequest.Code,
		Detail: response.ErrInvalidRequest.Detail, Fields: map[string]string{field: why}}
}

/* contractError turns "<ErrInvalid>: <field>: <why>" into a 400 that names the field. The contract's messages never hold the value. */
func contractError(err error) error {
	rest, _ := strings.CutPrefix(err.Error(), notifyevent.ErrInvalid.Error()+": ")
	field, why, ok := strings.Cut(rest, ": ")
	if !ok {
		return response.ErrInvalidRequest
	}
	return badField(field, why)
}

/*
send counts the request before it reads the body, so bad requests are limited too. Without Redis
there is no count, and it refuses instead of letting everything through.
*/
func (h *Handler) send(w http.ResponseWriter, r *http.Request) {
	userID := authheader.From(r.Context()).ID
	over, err := h.limit.Take(r.Context(), userID)
	if err != nil {
		if r.Context().Err() == nil {
			slog.WarnContext(r.Context(), "[inbox] 요청 수를 세지 못해 알림 보내기를 거절", "error", err.Error())
			err = errSendUnavailable
		}
		response.Fail(w, r, err)
		return
	}
	if over.wait > 0 {
		/* Rounded up: a client that waits this long is never refused again for the same window. */
		w.Header().Set("Retry-After", strconv.FormatInt(int64((over.wait+time.Second-1)/time.Second), 10))
		if over.daily {
			response.Fail(w, r, errSendTooManyToday)
		} else {
			response.Fail(w, r, errSendTooMany)
		}
		return
	}
	in, err := readSendInput(w, r)
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	out, stored, err := h.svc.Send(r.Context(), userID, in)
	switch {
	case err != nil:
		response.Fail(w, r, err)
	case stored:
		response.Created(w, out)
	default:
		response.OK(w, out)
	}
}

/*
readSendInput reads the body strictly: a field it does not know (path, userId) is refused and not
ignored, so nobody believes it had an effect. Broken UTF-8 is refused here because the JSON
decoder would quietly replace it.
*/
func readSendInput(w http.ResponseWriter, r *http.Request) (SendInput, error) {
	var in SendInput
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSendBody))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return in, errSendTooLarge
		}
		return in, response.ErrInvalidRequest
	}
	var fields map[string]json.RawMessage
	if !utf8.Valid(raw) || json.Unmarshal(raw, &fields) != nil {
		return in, response.ErrInvalidRequest
	}
	known := map[string]*string{
		notifyevent.FieldTitle: &in.Title, notifyevent.FieldBody: &in.Body,
		notifyevent.FieldLevel: &in.Level, notifyevent.FieldDedupeKey: &in.DedupeKey,
	}
	bad := map[string]string{}
	for name, value := range fields {
		to, ok := known[name]
		switch {
		case !ok:
			bad[name] = "모르는 칸이다"
		case bytes.Equal(value, []byte("null")):
			/* The same as leaving it out. */
		case json.Unmarshal(value, to) != nil:
			bad[name] = "문자열이 아니다"
		}
	}
	if len(bad) > 0 {
		return in, &response.Error{Status: response.ErrInvalidRequest.Status, Code: response.ErrInvalidRequest.Code,
			Detail: response.ErrInvalidRequest.Detail, Fields: bad}
	}
	return in, nil
}
