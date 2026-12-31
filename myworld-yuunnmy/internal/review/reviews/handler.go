package reviews

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/membership"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/thumb"
)

// Members tells whether a user is an active yuunnmy member. *membership.Guard is the real one.
type Members interface {
	IsMember(ctx context.Context, userID string) (bool, error)
}

// Handler is the HTTP layer of the owner's review API.
type Handler struct {
	svc     *Service
	members Members
}

func NewHandler(svc *Service, members Members) *Handler { return &Handler{svc: svc, members: members} }

/* Body limits: JSON edits, and an upload of the most photos one request may carry, with room for the multipart framing. */
const (
	maxJSON   = 2 << 20
	maxUpload = MaxUploadPhotos*MaxPhotoBytes + 1<<20
)

// Routes mounts the API under the feature path (…/review). Every route needs a signed-in yuunnmy
// member, an admin too, like the guard; the access policy row says the same, and this check holds
// even if the row is changed.
func (h *Handler) Routes(r chi.Router) {
	r.Route("/reviews", func(r chi.Router) {
		r.Use(RequireMember(h.members))
		r.Post("/", h.create)
		r.Get("/", h.list)
		r.Get("/{id}", h.get)
		r.Patch("/{id}", h.update)
		r.Delete("/{id}", h.deleteReview)
		r.Post("/{id}/photos", h.upload)
		r.Patch("/{id}/photos/order", h.reorder)
		r.Post("/{id}/photos/analyze", h.analyze)
		r.Get("/{id}/photos.zip", h.photosZip)
		r.Get("/{id}/photos/{photoId}", h.photo)
		r.Patch("/{id}/photos/{photoId}", h.editPhoto)
		r.Delete("/{id}/photos/{photoId}", h.deletePhoto)
		r.Post("/{id}/drafts", h.startDraft)
		r.Get("/{id}/drafts", h.drafts)
		r.Get("/{id}/drafts/{version}", h.draft)
		r.Put("/{id}/drafts/{version}", h.updateDraft)
		r.Delete("/{id}/drafts/{version}", h.deleteDraft)
		r.Post("/{id}/drafts/{version}/confirm", h.confirm)
		r.Post("/{id}/drafts/{version}/revise", h.reviseDraft)
		r.Get("/{id}/export", h.export)
		r.Post("/{id}/save-results", h.saveResult)
		r.Post("/{id}/publish-claims", h.claimPublish)
		r.Post("/{id}/published", h.markPublished)
		r.Delete("/{id}/published", h.unmarkPublished)
	})
}

// RequireMember lets through a signed-in yuunnmy member only, an admin too: 401 COMMON401 without
// a sign-in, 403 COMMON109 for someone who is not a member. Every member route of the review
// feature uses it, so they hold even if an access policy row is changed.
func RequireMember(members Members) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := authheader.From(r.Context())
			if !u.SignedIn() {
				response.Fail(w, r, response.ErrUnauthorized)
				return
			}
			ok, err := members.IsMember(r.Context(), u.ID)
			if err != nil {
				response.Fail(w, r, err)
				return
			}
			if !ok {
				response.Fail(w, r, membership.ErrMemberRequired)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func actor(r *http.Request) Actor {
	u := authheader.From(r.Context())
	return Actor{ID: u.ID, Admin: u.Admin()}
}

/*
readJSON reads a JSON body into v. Every review route that takes text (store, points, menus,
captions, drafts, feedback) comes through here, so this is the one place a control character the
database cannot store is refused (badControl): 400 COMMON400 naming the field, before any service
sees it.
*/
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSON)
	raw, err := io.ReadAll(r.Body)
	var whole any
	if err == nil {
		err = json.Unmarshal(raw, &whole)
	}
	if err == nil {
		if field, bad := badControl(whole, "body"); bad {
			response.Fail(w, r, badRequest(map[string]string{field: ControlCharMessage}))
			return false
		}
		err = json.Unmarshal(raw, v)
	}
	if err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return false
	}
	return true
}

// ControlCharMessage is the field message of a text with a control character readJSON refuses.
const ControlCharMessage = "글에 넣을 수 없는 제어 문자(NUL 등)가 들어 있습니다. 지우고 다시 보내 주세요."

// HasControlChar reports whether s holds a C0 control character other than tab, line feed and
// carriage return, or DEL: what no review text or admin text may carry.
func HasControlChar(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0x7f })
}

/*
badControl finds the first string (key or value) in a decoded JSON value that HasControlChar
refuses: NUL, which PostgreSQL refuses in text and in JSONB, and the rest of C0 and DEL that have
no place in a review's text. It returns where it is, as body.points[1].
*/
func badControl(v any, at string) (string, bool) {
	switch x := v.(type) {
	case string:
		return at, HasControlChar(x)
	case []any:
		for i, e := range x {
			if f, bad := badControl(e, fmt.Sprintf("%s[%d]", at, i)); bad {
				return f, true
			}
		}
	case map[string]any:
		for k, e := range x {
			if _, bad := badControl(k, at); bad {
				return at, true
			}
			if f, bad := badControl(e, strings.TrimPrefix(at+"."+k, "body.")); bad {
				return f, true
			}
		}
	}
	return "", false
}

func reply(w http.ResponseWriter, r *http.Request) func(any, error) {
	return func(out any, err error) {
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		response.OK(w, out)
	}
}

/* create answers 201 with a new review, 200 with the one an earlier request with the same requestKey made. */
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !readJSON(w, r, &in) {
		return
	}
	out, made, err := h.svc.Create(r.Context(), actor(r), in)
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	if !made {
		response.OK(w, out)
		return
	}
	response.Created(w, out)
}

/* list takes ?status=CONFIRMED,SAVED so the desktop app picks the reviews it should save. */
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	statuses, err := ParseStatuses(r.URL.Query().Get("status"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	reply(w, r)(h.svc.List(r.Context(), actor(r), statuses))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Get(r.Context(), actor(r), chi.URLParam(r, "id")))
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !readJSON(w, r, &in) {
		return
	}
	reply(w, r)(h.svc.Update(r.Context(), actor(r), chi.URLParam(r, "id"), in))
}

/* deleteReview removes the review with its photos, drafts and files; see Service.DeleteReview. */
func (h *Handler) deleteReview(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.DeleteReview(r.Context(), actor(r), chi.URLParam(r, "id")))
}

/* multipartParts reads the file parts of a multipart body one at a time; other fields are skipped. */
type multipartParts struct {
	mr  *multipart.Reader
	cur *multipart.Part
}

func (m *multipartParts) Next() (*Part, error) {
	if m.cur != nil {
		_ = m.cur.Close()
	}
	for {
		p, err := m.mr.NextPart()
		if err != nil {
			return nil, err
		}
		if p.FileName() == "" {
			_ = p.Close()
			continue
		}
		m.cur = p
		return &Part{Name: p.FileName(), Body: p}, nil
	}
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "multipart/form-data" {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	out, err := h.svc.AddPhotos(r.Context(), actor(r), chi.URLParam(r, "id"), &multipartParts{mr: mr})
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

// OrderInput is the photo order body.
type OrderInput struct {
	PhotoIDs []string `json:"photoIds"`
}

func (h *Handler) reorder(w http.ResponseWriter, r *http.Request) {
	var in OrderInput
	if !readJSON(w, r, &in) {
		return
	}
	reply(w, r)(h.svc.Reorder(r.Context(), actor(r), chi.URLParam(r, "id"), in.PhotoIDs))
}

/* analyze starts reading the review's photos again in the background and answers with the photos. */
func (h *Handler) analyze(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.AnalyzePhotos(r.Context(), actor(r), chi.URLParam(r, "id")))
}

/* editPhoto sets a photo's caption and menu tag; a key left out keeps its value. */
func (h *Handler) editPhoto(w http.ResponseWriter, r *http.Request) {
	var in PhotoInput
	if !readJSON(w, r, &in) {
		return
	}
	reply(w, r)(h.svc.UpdatePhoto(r.Context(), actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "photoId"), in))
}

func (h *Handler) deletePhoto(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeletePhoto(r.Context(), actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "photoId")); err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, nil)
}

/*
photo serves the image through the service: the bucket is private and never handed out, so a
photo is only ever seen by its owner or an admin. nosniff keeps a browser from reading it as
anything but the image type its bytes were checked to be. Without a size it is the original as
an attachment under its export name, the file the desktop app saves. ?size=thumb or ?size=preview
(the names in thumb.Sizes) serves that smaller JPEG inline, which never changes for its photo id,
so the browser may keep it for a year.
*/
func (h *Handler) photo(w http.ResponseWriter, r *http.Request) {
	load, contentType, cache := h.svc.PhotoData, "", "private, max-age=300"
	size := r.URL.Query().Get("size")
	if size != "" {
		if _, ok := thumb.Sizes[size]; !ok {
			response.Fail(w, r, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.",
				Fields: map[string]string{"size": "thumb나 preview만 넣을 수 있습니다."}})
			return
		}
		load = func(ctx context.Context, a Actor, id, photoID string) (Photo, []byte, error) {
			return h.svc.PhotoSized(ctx, a, id, photoID, size)
		}
		contentType, cache = "image/jpeg", "private, max-age=31536000, immutable"
	}
	p, data, err := load(r.Context(), actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "photoId"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	name, disposition := p.FileName, "attachment"
	if contentType == "" {
		contentType = p.ContentType
	} else {
		name, disposition = strings.TrimSuffix(name, path.Ext(name))+"_"+size+".jpg", "inline"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", ContentDisposition(disposition, name))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

/*
photosZip streams the review's originals as one zip in the draft's order (see PhotosZip), named
review-<id>.zip so no store name reaches a file name or a log. ?draftVersion picks the draft;
anything but a positive number answers 400. Errors before the first byte answer as JSON; one
after it breaks the response, so a half zip never looks whole.
*/
func (h *Handler) photosZip(w http.ResponseWriter, r *http.Request) {
	id, v := chi.URLParam(r, "id"), 0
	if raw := r.URL.Query().Get("draftVersion"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			response.Fail(w, r, badRequest(map[string]string{"draftVersion": "1 이상의 초안 버전을 넣어 주세요."}))
			return
		}
		v = n
	}
	photos, err := h.svc.PhotosZip(r.Context(), actor(r), id, v)
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", ContentDisposition("attachment", "review-"+id+".zip"))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if err := h.svc.WriteZip(r.Context(), id, photos, w); err != nil {
		slog.WarnContext(r.Context(), "[Handler] 사진 zip 내려주다 끊김", "reviewId", id, "err", err)
		panic(http.ErrAbortHandler)
	}
}

func (h *Handler) startDraft(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.StartDraft(r.Context(), actor(r), chi.URLParam(r, "id"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) drafts(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Drafts(r.Context(), actor(r), chi.URLParam(r, "id")))
}

func version(w http.ResponseWriter, r *http.Request) (int, bool) {
	v, err := strconv.Atoi(chi.URLParam(r, "version"))
	if err != nil || v < 1 {
		response.Fail(w, r, ErrDraftNotFound)
		return 0, false
	}
	return v, true
}

func (h *Handler) draft(w http.ResponseWriter, r *http.Request) {
	v, ok := version(w, r)
	if !ok {
		return
	}
	reply(w, r)(h.svc.Draft(r.Context(), actor(r), chi.URLParam(r, "id"), v))
}

func (h *Handler) updateDraft(w http.ResponseWriter, r *http.Request) {
	v, ok := version(w, r)
	if !ok {
		return
	}
	var in DraftInput
	if !readJSON(w, r, &in) {
		return
	}
	reply(w, r)(h.svc.UpdateDraft(r.Context(), actor(r), chi.URLParam(r, "id"), v, in))
}

/* deleteDraft deletes one DRAFT version and answers with the review after it. */
func (h *Handler) deleteDraft(w http.ResponseWriter, r *http.Request) {
	v, ok := version(w, r)
	if !ok {
		return
	}
	reply(w, r)(h.svc.DeleteDraft(r.Context(), actor(r), chi.URLParam(r, "id"), v))
}

func (h *Handler) reviseDraft(w http.ResponseWriter, r *http.Request) {
	v, ok := version(w, r)
	if !ok {
		return
	}
	var in FeedbackInput
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.ReviseDraft(r.Context(), actor(r), chi.URLParam(r, "id"), v, in)
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) confirm(w http.ResponseWriter, r *http.Request) {
	v, ok := version(w, r)
	if !ok {
		return
	}
	reply(w, r)(h.svc.Confirm(r.Context(), actor(r), chi.URLParam(r, "id"), v))
}

// ContentDisposition names a download the RFC 5987 way, so a Korean or spaced name survives every
// client: each byte outside the unreserved set is percent-encoded from UTF-8.
func ContentDisposition(kind, name string) string {
	var b strings.Builder
	for _, c := range []byte(name) {
		if c < 0x80 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~", c) >= 0) {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return kind + "; filename*=UTF-8''" + b.String()
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Export(r.Context(), actor(r), chi.URLParam(r, "id")))
}

func (h *Handler) saveResult(w http.ResponseWriter, r *http.Request) {
	var in SaveResultInput
	if !readJSON(w, r, &in) {
		return
	}
	reply(w, r)(h.svc.ReportSave(r.Context(), actor(r), chi.URLParam(r, "id"), in))
}

func (h *Handler) claimPublish(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ClaimPublish(r.Context(), actor(r), chi.URLParam(r, "id"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

/* markPublished and unmarkPublished answer with the review after it. */
func (h *Handler) markPublished(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.MarkPublished(r.Context(), actor(r), chi.URLParam(r, "id")))
}

func (h *Handler) unmarkPublished(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.UnmarkPublished(r.Context(), actor(r), chi.URLParam(r, "id")))
}
