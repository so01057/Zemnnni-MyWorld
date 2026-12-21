package concepts

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

func TestInputIsCleanedAndBounded(t *testing.T) {
	in, err := Input{Name: "  지어낸 \n 컨셉 ", Description: " 설명 ", WriterPrompt: " 지시 "}.check()
	if err != nil || in.Name != "지어낸 컨셉" || in.Description != "설명" || in.WriterPrompt != "지시" {
		t.Fatalf("in = %+v, %v", in, err)
	}
	_, err = Input{Name: strings.Repeat("가", MaxName+1), WriterPrompt: strings.Repeat("a", MaxPrompt+1)}.check()
	var re *response.Error
	if !errors.As(err, &re) || len(re.Fields) != 3 || re.Fields["name"] == "" || re.Fields["description"] == "" || re.Fields["writerPrompt"] == "" {
		t.Fatalf("err = %+v", err)
	}
}

func TestSameSet(t *testing.T) {
	for _, c := range []struct {
		live, order []string
		want        bool
	}{
		{[]string{"a", "b"}, []string{"b", "a"}, true},
		{[]string{"a", "b"}, []string{"a", "a"}, false},
		{[]string{"a", "b"}, []string{"a"}, false},
		{[]string{"a"}, []string{"x"}, false},
		{nil, nil, true},
	} {
		if got := sameSet(c.live, c.order); got != c.want {
			t.Fatalf("sameSet(%v, %v) = %v", c.live, c.order, got)
		}
	}
}

type members map[string]bool

func (m members) IsMember(_ context.Context, id string) (bool, error) { return m[id], nil }

/* The admin half answers 403 to a member and the member half 403 to a non-member admin, before any store call. */
func TestRoutesCheckRoleAndMembership(t *testing.T) {
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewHandler(NewService(nil), members{"member": true}).Routes(r)
	for _, c := range []struct {
		method, path, user, role string
		want                     int
	}{
		{http.MethodGet, "/concepts", "", "", http.StatusUnauthorized},
		{http.MethodGet, "/concepts", "admin", "ADMIN", http.StatusForbidden},
		{http.MethodGet, "/admin/concepts", "member", "USER", http.StatusForbidden},
		{http.MethodPost, "/admin/concepts", "member", "USER", http.StatusForbidden},
		{http.MethodPut, "/admin/concepts/order", "member", "USER", http.StatusForbidden},
		{http.MethodPost, "/admin/concepts/x/archive", "", "", http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader("{}"))
		if c.user != "" {
			req.Header.Set(authheader.HeaderUserID, c.user)
			req.Header.Set(authheader.HeaderUserRole, c.role)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != c.want {
			t.Fatalf("%s %s as %q = %d, want %d", c.method, c.path, c.role, w.Code, c.want)
		}
	}
}

func TestInputRejectsNUL(t *testing.T) {
	for _, in := range []Input{
		{Name: "지어낸\x00컨셉", Description: "설명", WriterPrompt: "지시"},
		{Name: "컨셉", Description: "설\x00명", WriterPrompt: "지시"},
		{Name: "컨셉", Description: "설명", WriterPrompt: "지\x00시"},
		{Name: "컨셉", Description: "설명", WriterPrompt: "지시", EditorPrompt: "\x00"},
		{Name: "지어낸\x01컨셉", Description: "설명", WriterPrompt: "지시"},
		{Name: "컨셉", Description: "설\x1f명", WriterPrompt: "지시"},
		{Name: "컨셉", Description: "설명", WriterPrompt: "지\x7f시"},
		{Name: "컨셉", Description: "설명", WriterPrompt: "지시", EditorPrompt: "\x08"},
	} {
		_, err := in.check()
		var e *response.Error
		if !errors.As(err, &e) || e.Status != http.StatusBadRequest {
			t.Errorf("check(%q) err = %v, want 400", in, err)
		}
	}
}
