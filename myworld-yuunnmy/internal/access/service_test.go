package access

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/membership"
)

/* memStore keeps requests in memory with the same rules as the SQL. */
type memStore struct {
	byUser map[string]*Request
	seq    int
}

func newMemStore() *memStore { return &memStore{byUser: map[string]*Request{}} }

func (m *memStore) copyOf(x *Request) *Request {
	if x == nil {
		return nil
	}
	c := *x
	return &c
}

func (m *memStore) Apply(_ context.Context, userID, note string, at time.Time) (*Request, error) {
	x := m.byUser[userID]
	if x == nil {
		m.seq++
		x = &Request{RequestID: "req-" + string(rune('0'+m.seq)), UserID: userID, CreatedAt: &at}
		m.byUser[userID] = x
	} else if x.Status == Approved {
		return nil, nil
	}
	x.Note, x.Status, x.DecidedBy, x.DecidedAt, x.ModifiedAt = &note, Pending, nil, nil, &at
	return m.copyOf(x), nil
}

func (m *memStore) FindByUser(_ context.Context, userID string) (*Request, error) {
	return m.copyOf(m.byUser[userID]), nil
}

func (m *memStore) FindByID(_ context.Context, id string) (*Request, error) {
	for _, x := range m.byUser {
		if x.RequestID == id {
			return m.copyOf(x), nil
		}
	}
	return nil, nil
}

func (m *memStore) List(_ context.Context, status string) ([]Request, error) {
	out := []Request{}
	for _, x := range m.byUser {
		if x.Status == status {
			out = append(out, *x)
		}
	}
	return out, nil
}

func (m *memStore) Decide(_ context.Context, id string, from []string, status, by string, at time.Time) (*Request, error) {
	for _, x := range m.byUser {
		if x.RequestID != id {
			continue
		}
		for _, f := range from {
			if x.Status == f {
				x.Status, x.DecidedBy, x.DecidedAt = status, &by, &at
				return m.copyOf(x), nil
			}
		}
	}
	return nil, nil
}

func (m *memStore) Revoke(_ context.Context, userID, by string, at time.Time) (*Request, error) {
	x := m.byUser[userID]
	if x == nil {
		m.seq++
		x = &Request{RequestID: "req-" + string(rune('0'+m.seq)), UserID: userID}
		m.byUser[userID] = x
	}
	x.Status, x.DecidedBy, x.DecidedAt = Revoked, &by, &at
	return m.copyOf(x), nil
}

func (m *memStore) Members(context.Context) ([]Member, error) { return nil, nil }

/* memMembers mimics the guard's Join and Withdraw rules. */
type memMembers map[string]bool

func (m memMembers) Join(_ context.Context, userID string) error {
	if m[userID] {
		return membership.ErrAlreadyMember
	}
	m[userID] = true
	return nil
}

func (m memMembers) Withdraw(_ context.Context, userID string) error {
	if !m[userID] {
		return membership.ErrMemberNotFound
	}
	m[userID] = false
	return nil
}

func (m memMembers) IsMember(_ context.Context, userID string) (bool, error) { return m[userID], nil }

func newTestService() (*Service, *memStore, memMembers) {
	store, members := newMemStore(), memMembers{}
	return NewService(store, members), store, members
}

func TestCleanNote(t *testing.T) {
	ok := []string{"블로그 주인", "  a  ", strings.Repeat("가", MaxNote), "<b>me</b> & co"}
	for _, s := range ok {
		if _, err := cleanNote(s); err != nil {
			t.Errorf("cleanNote(%q) = %v", s, err)
		}
	}
	bad := []string{"", "   ", strings.Repeat("가", MaxNote+1), "one\ntwo", "tab\there", "esc\x1b[31m", "line sep", "\xff"}
	for _, s := range bad {
		if _, err := cleanNote(s); !errors.Is(err, ErrNote) {
			t.Errorf("cleanNote(%q) = %v, want ACCESS001", s, err)
		}
	}
}

func TestRequestLifecycle(t *testing.T) {
	ctx := context.Background()
	svc, _, members := newTestService()
	const user, admin = "user-a", "admin-1"

	mine, _ := svc.Mine(ctx, user)
	if mine.Status != None || mine.Member {
		t.Fatalf("before asking = %+v", mine)
	}
	first, err := svc.Apply(ctx, user, "첫 신청")
	if err != nil || first.Status != Pending {
		t.Fatalf("apply = %+v, %v", first, err)
	}
	again, err := svc.Apply(ctx, user, "고친 소개")
	if err != nil || again.RequestID != first.RequestID || *again.Note != "고친 소개" || again.Status != Pending {
		t.Fatalf("re-apply while pending = %+v, %v", again, err)
	}

	if _, err := svc.Reject(ctx, first.RequestID, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reject(ctx, first.RequestID, admin); !errors.Is(err, ErrStatusChanged) {
		t.Fatalf("reject twice = %v", err)
	}
	if _, err := svc.Reject(ctx, "missing", admin); !errors.Is(err, ErrRequestNotFound) {
		t.Fatalf("reject missing = %v", err)
	}
	reopened, err := svc.Apply(ctx, user, "다시")
	if err != nil || reopened.Status != Pending || reopened.DecidedBy != nil {
		t.Fatalf("re-apply after reject = %+v, %v", reopened, err)
	}

	approved, err := svc.Approve(ctx, first.RequestID, admin)
	if err != nil || approved.Status != Approved || *approved.DecidedBy != admin || !members[user] {
		t.Fatalf("approve = %+v, %v, member %v", approved, err, members[user])
	}
	if _, err := svc.Approve(ctx, first.RequestID, admin); err != nil {
		t.Fatalf("approving again only makes sure of membership: %v", err)
	}
	if _, err := svc.Apply(ctx, user, "또"); !errors.Is(err, ErrAlreadyApproved) {
		t.Fatalf("apply when approved = %v", err)
	}
	mine, _ = svc.Mine(ctx, user)
	if mine.Status != Approved || !mine.Member {
		t.Fatalf("after approval = %+v", mine)
	}

	revoked, err := svc.Revoke(ctx, user, admin)
	if err != nil || revoked.Status != Revoked || members[user] {
		t.Fatalf("revoke = %+v, %v, member %v", revoked, err, members[user])
	}
	if _, err := svc.Revoke(ctx, user, admin); !errors.Is(err, ErrNotMember) {
		t.Fatalf("revoke twice = %v", err)
	}
	if _, err := svc.Approve(ctx, first.RequestID, admin); !errors.Is(err, ErrStatusChanged) {
		t.Fatalf("a revoked request must be asked again before approval: %v", err)
	}
	if x, err := svc.Apply(ctx, user, "돌아왔어요"); err != nil || x.Status != Pending {
		t.Fatalf("re-apply after revoke = %+v, %v", x, err)
	}
	if _, err := svc.Approve(ctx, "missing", admin); !errors.Is(err, ErrRequestNotFound) {
		t.Fatalf("approve missing = %v", err)
	}
}

func TestRevokeLegacyMember(t *testing.T) {
	ctx := context.Background()
	svc, store, members := newTestService()
	members["old"] = true
	x, err := svc.Revoke(ctx, "old", "admin-1")
	if err != nil || x.Status != Revoked || members["old"] || store.byUser["old"].Note != nil {
		t.Fatalf("revoke legacy = %+v, %v", x, err)
	}
	if _, err := svc.Revoke(ctx, "nobody", "admin-1"); !errors.Is(err, ErrNotMember) {
		t.Fatalf("revoke nobody = %v", err)
	}
}

func TestListStatusFilter(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newTestService()
	_, _ = svc.Apply(ctx, "u1", "하나")
	if xs, err := svc.List(ctx, ""); err != nil || len(xs) != 1 {
		t.Fatalf("default list = %+v, %v", xs, err)
	}
	if xs, err := svc.List(ctx, Approved); err != nil || len(xs) != 0 {
		t.Fatalf("approved list = %+v, %v", xs, err)
	}
	if _, err := svc.List(ctx, "pending'--"); !errors.Is(err, ErrStatusFilter) {
		t.Fatalf("bad filter = %v", err)
	}
}

/* router mounts the access API and a stand-in for the go-common join route behind the gate. */
func router(svc *Service) http.Handler {
	h := NewHandler(svc)
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	r.Route("/base/access", h.Routes)
	r.Group(func(r chi.Router) {
		r.Use(h.JoinGate("/base/membership/join"))
		r.Post("/base/membership/join", func(w http.ResponseWriter, r *http.Request) {
			if err := svc.members.Join(r.Context(), authheader.From(r.Context()).ID); err != nil {
				w.WriteHeader(http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusOK)
		})
		r.Delete("/base/membership/withdraw", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	})
	return r
}

func send(t *testing.T, h http.Handler, method, target, user, role, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if user != "" {
		req.Header.Set(authheader.HeaderUserID, user)
		req.Header.Set(authheader.HeaderUserRole, role)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestJoinNeedsApproval(t *testing.T) {
	ctx := context.Background()
	svc, store, members := newTestService()
	h := router(svc)

	if rec := send(t, h, http.MethodPost, "/base/membership/join", "user-a", "USER", ""); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "ACCESS003") {
		t.Errorf("join before approval = %d %s", rec.Code, rec.Body)
	}
	/* Other spellings never reach the join route: the router does not route them. */
	for _, p := range []string{"/base/membership/join/", "/base/membership//join", "/base/membership/%6Aoin",
		"/base/MEMBERSHIP/join", "/base/x/../membership/join", "/base/membership/join;x=1"} {
		if rec := send(t, h, http.MethodPost, p, "user-a", "USER", ""); rec.Code == http.StatusOK || members["user-a"] {
			t.Errorf("POST %s before approval = %d, member %v", p, rec.Code, members["user-a"])
		}
	}
	if !samePath(&url.URL{Path: "/base/membership/join", RawPath: "/base/membership/%6Aoin"}, "/base/membership/join") ||
		!samePath(&url.URL{Path: "/base/x/../MEMBERSHIP//join/"}, "/base/membership/join") {
		t.Error("samePath must compare decoded, cleaned and without case")
	}
	if rec := send(t, h, http.MethodPost, "/base/membership/join", "admin-1", "ADMIN", ""); rec.Code != http.StatusForbidden {
		t.Errorf("an admin without approval = %d", rec.Code)
	}
	if rec := send(t, h, http.MethodDelete, "/base/membership/withdraw", "user-a", "USER", ""); rec.Code != http.StatusOK {
		t.Errorf("withdraw passes the gate = %d", rec.Code)
	}

	x, _ := svc.Apply(ctx, "user-a", "소개")
	if rec := send(t, h, http.MethodPost, "/base/membership/join", "user-a", "USER", ""); rec.Code != http.StatusForbidden {
		t.Errorf("pending join = %d", rec.Code)
	}
	if _, err := svc.Approve(ctx, x.RequestID, "admin-1"); err != nil {
		t.Fatal(err)
	}
	members["user-a"] = false
	if rec := send(t, h, http.MethodPost, "/base/membership/join", "user-a", "USER", ""); rec.Code != http.StatusOK || !members["user-a"] {
		t.Errorf("approved join = %d, member %v", rec.Code, members["user-a"])
	}

	/* A revoke that lands after the gate let the join through is undone right after. */
	members["user-a"] = false
	store.byUser["user-a"].Status = Approved
	settle := svc.members
	svc.members = revokeDuring{memMembers: members, revoke: func() { store.byUser["user-a"].Status = Revoked }}
	send(t, h, http.MethodPost, "/base/membership/join", "user-a", "USER", "")
	svc.members = settle
	if members["user-a"] {
		t.Error("a join racing a revoke must not leave a member")
	}
}

/* revokeDuring revokes the request while the join runs. */
type revokeDuring struct {
	memMembers
	revoke func()
}

func (r revokeDuring) Join(ctx context.Context, userID string) error {
	r.revoke()
	return r.memMembers.Join(ctx, userID)
}

func TestAccessRoutesRoles(t *testing.T) {
	svc, _, _ := newTestService()
	h := router(svc)
	for _, c := range []struct {
		method, path string
	}{
		{http.MethodGet, "/base/access/admin/requests"},
		{http.MethodPost, "/base/access/admin/requests/req-1/approve"},
		{http.MethodPost, "/base/access/admin/requests/req-1/reject"},
		{http.MethodGet, "/base/access/admin/members"},
		{http.MethodPost, "/base/access/admin/members/user-a/revoke"},
	} {
		if rec := send(t, h, c.method, c.path, "", "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s anonymous = %d", c.method, c.path, rec.Code)
		}
		if rec := send(t, h, c.method, c.path, "user-a", "USER", ""); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s as USER = %d", c.method, c.path, rec.Code)
		}
	}
	if rec := send(t, h, http.MethodPost, "/base/access/requests", "", "", `{"note":"x"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous apply = %d", rec.Code)
	}
	rec := send(t, h, http.MethodPost, "/base/access/requests", "user-a", "USER", `{"note":"<script>x</script>"}`)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "<script>") || !strings.Contains(rec.Body.String(), `\u003cscript\u003e`) {
		t.Errorf("apply = %d %s (the note must come back escaped)", rec.Code, rec.Body)
	}
	if rec := send(t, h, http.MethodPost, "/base/access/requests", "user-b", "USER", `{"note":""}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "ACCESS001") {
		t.Errorf("empty note = %d %s", rec.Code, rec.Body)
	}
	if rec := send(t, h, http.MethodGet, "/base/access/requests/me", "user-a", "USER", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"status":"PENDING"`) {
		t.Errorf("mine = %d %s", rec.Code, rec.Body)
	}
	if rec := send(t, h, http.MethodGet, "/base/access/admin/requests?status=PENDING", "admin-1", "ADMIN", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), "user-a") {
		t.Errorf("admin list = %d %s", rec.Code, rec.Body)
	}
}

/* revokeBeforeJoin lets another admin's revoke land between Approve's Decide and its Join. */
type revokeBeforeJoin struct {
	memMembers
	svc *Service
}

func (m *revokeBeforeJoin) Join(ctx context.Context, userID string) error {
	if _, err := m.svc.Revoke(ctx, userID, "admin-2"); err != nil {
		return err
	}
	return m.memMembers.Join(ctx, userID)
}

func TestApproveRacingRevokeLeavesNoMember(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	members := &revokeBeforeJoin{memMembers: memMembers{}}
	svc := NewService(store, members)
	members.svc = svc
	x, err := svc.Apply(ctx, "u1", "블로그 주인")
	if err != nil {
		t.Fatalf("apply = %v", err)
	}
	if _, err := svc.Approve(ctx, x.RequestID, "admin-1"); !errors.Is(err, ErrStatusChanged) {
		t.Fatalf("approve racing revoke = %v, want ACCESS005", err)
	}
	if members.memMembers["u1"] {
		t.Fatal("a revoked user must not stay a member")
	}
	if got := store.byUser["u1"].Status; got != Revoked {
		t.Fatalf("status = %s, want REVOKED", got)
	}
}
