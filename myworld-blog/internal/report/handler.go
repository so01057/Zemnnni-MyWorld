package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler is the HTTP layer for reports.
type Handler struct {
	svc    *Service
	savers map[string]bool
	slots  *slots
}

// NewHandler takes the ids of the users who may save. With none, nobody saves.
func NewHandler(svc *Service, savers []string) *Handler {
	h := &Handler{svc: svc, savers: map[string]bool{}, slots: newSlots()}
	for _, id := range savers {
		h.savers[id] = true
	}
	return h
}

// Routes mounts /reports under the blog base path. It needs a signed-in user and no role: a
// request with a personal API key carries none, and ADMIN opens nobody else's reports. Only the
// configured users save; everyone reads and deletes their own.
func (h *Handler) Routes(r chi.Router) {
	r.Route("/reports", func(r chi.Router) {
		r.Use(noStore, h.onlySavers, authheader.RequireUser)
		r.NotFound(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, response.ErrNotFound) })
		r.Post("/", h.save)
		r.Get("/", h.list)
		r.Get("/{kind}/{key}", h.get)
		r.Delete("/{kind}/{key}", h.remove)
	})
}

// noStore keeps every answer, errors too, out of browser and proxy caches.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		next.ServeHTTP(w, r)
	})
}

// onlySavers answers a save by anyone else before it takes a slot or reads the body, and closes
// the connection: without that net/http waits for some of the body before it sends the answer.
func (h *Handler) onlySavers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := userID(r)
		if (r.Method != http.MethodPost && r.Method != http.MethodPut) || h.savers[user] {
			next.ServeHTTP(w, r)
			return
		}
		refusal := response.ErrForbidden
		if user == "" {
			refusal = response.ErrUnauthorized
		}
		w.Header().Set("Connection", "close")
		response.Fail(w, r, refusal)
	})
}

func userID(r *http.Request) string { return authheader.From(r.Context()).ID }

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	out, created, err := h.receive(w, r)
	var over *overLimit
	switch {
	case errors.As(err, &over):
		w.Header().Set("Retry-After", retryAfter(over.wait))
		response.Fail(w, r, over.answer)
	case err != nil:
		response.Fail(w, r, err)
	case created:
		response.Created(w, out)
	default:
		response.OK(w, out)
	}
}

// receive reads and stores one report while it holds a slot. Without a free slot it leaves the
// body unread. The slot is free again before the answer goes out, so saves sent one after
// another never wait for each other.
func (h *Handler) receive(w http.ResponseWriter, r *http.Request) (*Saved, bool, error) {
	user := userID(r)
	if !h.slots.enter(user) {
		/* Without this net/http waits for some of the body before it sends the answer. */
		w.Header().Set("Connection", "close")
		return nil, false, &overLimit{answer: errBusy, wait: busyRetry}
	}
	defer h.slots.leave(user)
	/* net/http clears it once the body is read to its end, and before the next request. */
	setReadDeadline(w, r, time.Now().Add(h.slots.readLimit))
	in, err := readInput(w, r)
	if err != nil {
		return nil, false, err
	}
	return h.svc.Save(r.Context(), user, in)
}

// retryAfter is wait in whole seconds, rounded up: a client that waits this long is not refused
// again for the same window.
func retryAfter(wait time.Duration) string {
	return strconv.FormatInt(int64((wait+time.Second-1)/time.Second), 10)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.svc.List(r.Context(), userID(r), q.Get("kind"), q.Get("service"), q.Get("before"), q.Get("limit"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Get(r.Context(), userID(r), chi.URLParam(r, "kind"), chi.URLParam(r, "key"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), userID(r), chi.URLParam(r, "kind"), chi.URLParam(r, "key")); err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, nil)
}

// maxRequest leaves room for a full body in JSON, where one byte can take six (\u0009).
const maxRequest = 6*maxBody + 16<<10

// readInput reads the body strictly: a field it does not know is refused, not ignored. Broken
// UTF-8 is refused here because the JSON decoder would quietly replace it.
func readInput(w http.ResponseWriter, r *http.Request) (Input, error) {
	var in Input
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return in, errReadTimeout
	}
	if err != nil {
		return in, response.ErrInvalidRequest
	}
	var fields map[string]json.RawMessage
	if !utf8.Valid(raw) || json.Unmarshal(raw, &fields) != nil {
		return in, response.ErrInvalidRequest
	}
	known := map[string]any{"kind": &in.Kind, "key": &in.Key, "service": &in.Service, "reportDate": &in.ReportDate,
		"title": &in.Title, "summary": &in.Summary, "body": &in.Body, "notify": &in.Notify}
	bad := map[string]string{}
	for name, value := range fields {
		to, ok := known[name]
		switch {
		case !ok:
			bad[name] = "모르는 칸이다"
		case bytes.Equal(value, []byte("null")):
			/* The same as leaving it out. */
		case json.Unmarshal(value, to) != nil:
			bad[name] = "값의 꼴이 올바르지 않다"
		}
	}
	if len(bad) > 0 {
		return in, invalid(bad)
	}
	return in, nil
}
