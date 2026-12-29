package dayphoto

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Limits on uploads handled at the same time.
const (
	MaxUploads     = 8
	MaxUserUploads = 3
	// uploadReadLimit is how long a client may take to send one upload's body.
	uploadReadLimit   = 2 * time.Minute
	uploadRetrySecond = 3
)

// Uploads bounds how many image uploads run at once, in all and for one user. Day photos and
// gifticons share one Uploads.
type Uploads struct {
	readLimit time.Duration
	mu        sync.Mutex
	all       int
	byUser    map[string]int
	/* left is closed, and replaced, each time a slot becomes free. */
	left chan struct{}
}

func NewUploads() *Uploads {
	return &Uploads{readLimit: uploadReadLimit, byUser: map[string]int{}, left: make(chan struct{})}
}

// Serve answers one upload: it takes a slot, reads the form (readForm, with the text parts named in
// fields) and runs save. Without a free slot it answers PLAN055 at once and leaves the body unread.
// The slot is free again before the answer goes out, so uploads sent one after another never wait
// for each other.
func (u *Uploads) Serve(w http.ResponseWriter, r *http.Request, fields []string, save func(data []byte, form map[string]string) (any, error)) {
	out, err := u.Receive(w, r, Form{Fields: fields}, save)
	web.Reply(w, r, out, err)
}

// Receive is Serve without the answer, for a route that writes its own: it takes a slot, reads the
// form and runs save. data is nil when the form may come without a file and did. Without a free slot
// it waits up to form.Wait for one, with the body unread, before it answers PLAN055.
func (u *Uploads) Receive(w http.ResponseWriter, r *http.Request, form Form, save func(data []byte, values map[string]string) (any, error)) (any, error) {
	userID := web.UserID(r)
	if !u.enterWithin(r.Context(), userID, form.Wait) {
		/* Without this net/http waits for some of the body before it sends the answer. */
		w.Header().Set("Connection", "close")
		w.Header().Set("Retry-After", strconv.Itoa(uploadRetrySecond))
		return nil, planerr.New(planerr.UploadsBusy)
	}
	defer u.leave(userID)
	setReadDeadline(w, r, time.Now().Add(u.readLimit))
	body := &timedBody{ReadCloser: r.Body}
	r.Body = body
	data, values, err := readForm(w, r, form)
	if body.timedOut {
		err = errReadTimeout
	}
	if err != nil {
		/* The deadline stays for what net/http still reads of the body; it clears it before the next request. */
		return nil, err
	}
	setReadDeadline(w, r, time.Time{})
	return save(data, values)
}

/* errReadTimeout answers a client that did not send its whole body in time. */
var errReadTimeout = &response.Error{Status: http.StatusRequestTimeout, Code: "COMMON408", Detail: "사진을 받는 시간이 너무 오래 걸려 멈췄습니다. 다시 시도해 주세요."}

/*
 * timedBody remembers that a read hit the deadline: the multipart reader can report that as a
 * malformed form, and readForm does not mind an error after the form.
 */
type timedBody struct {
	io.ReadCloser
	timedOut bool
}

func (b *timedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		b.timedOut = true
	}
	return n, err
}

/* enterWithin takes a slot, waiting for one up to wait. */
func (u *Uploads) enterWithin(ctx context.Context, userID string, wait time.Duration) bool {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		u.mu.Lock()
		left := u.left
		u.mu.Unlock()
		if u.enter(userID) {
			return true
		}
		select {
		case <-left:
		case <-ctx.Done():
			return false
		}
	}
}

func (u *Uploads) enter(userID string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.all >= MaxUploads || u.byUser[userID] >= MaxUserUploads {
		return false
	}
	u.all++
	u.byUser[userID]++
	return true
}

func (u *Uploads) leave(userID string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.all--
	if u.byUser[userID]--; u.byUser[userID] == 0 {
		delete(u.byUser, userID)
	}
	close(u.left)
	u.left = make(chan struct{})
}

func setReadDeadline(w http.ResponseWriter, r *http.Request, t time.Time) {
	if err := http.NewResponseController(w).SetReadDeadline(t); err != nil {
		slog.WarnContext(r.Context(), "[Uploads] 본문 읽기 제한 시간을 바꾸지 못함", "error", err)
	}
}
