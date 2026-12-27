package sponsortemplates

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

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* A made-up template: sponsor.example.test is no real site. */
const madeUp = `<a href="https://sponsor.example.test/go/made-up"><img src="https://sponsor.example.test/t.php?c=MADEUP"></a>`

/* memStore keeps templates in memory with the live-name rule of the unique index. */
type memStore struct{ ts []Template }

func (m *memStore) taken(t Template) bool {
	for _, x := range m.ts {
		if x.UseYn == "Y" && x.Name == t.Name && x.TemplateID != t.TemplateID {
			return true
		}
	}
	return false
}

func (m *memStore) List(_ context.Context, liveOnly bool) ([]Template, error) {
	var out []Template
	for _, t := range m.ts {
		if !liveOnly || t.UseYn == "Y" {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *memStore) Get(_ context.Context, id string) (*Template, error) {
	for _, t := range m.ts {
		if t.TemplateID == id {
			return &t, nil
		}
	}
	return nil, nil
}

func (m *memStore) Create(_ context.Context, t Template, _ string) error {
	if m.taken(t) {
		return errDuplicate
	}
	m.ts = append(m.ts, t)
	return nil
}

func (m *memStore) Update(_ context.Context, t Template, _ string) (bool, error) {
	for i, x := range m.ts {
		if x.TemplateID == t.TemplateID {
			t.UseYn = x.UseYn
			if t.UseYn == "Y" && m.taken(t) {
				return false, errDuplicate
			}
			m.ts[i] = t
			return true, nil
		}
	}
	return false, nil
}

func (m *memStore) Disable(_ context.Context, id, _ string) (bool, error) {
	for i, x := range m.ts {
		if x.TemplateID == id {
			m.ts[i].UseYn = "N"
			return true, nil
		}
	}
	return false, nil
}

func errCode(err error) string {
	var re *response.Error
	if errors.As(err, &re) {
		return re.Code
	}
	return ""
}

func TestTemplateRules(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&memStore{})
	for name, in := range map[string]Input{
		"no name":        {Name: " ", HTML: madeUp},
		"no html":        {Name: "지어낸 사이트", HTML: " "},
		"no link":        {Name: "지어낸 사이트", HTML: `<p>글자만</p>`},
		"javascript":     {Name: "지어낸 사이트", HTML: `<a href="javascript:alert(1)">x</a>`},
		"too long":       {Name: "지어낸 사이트", HTML: madeUp + strings.Repeat("가", blocks.MaxSponsorCode)},
		"NUL":            {Name: "지어낸 사이트", HTML: madeUp + "\x00"},
		"long hint":      {Name: "지어낸 사이트", HTML: madeUp, CodeHint: strPtr(strings.Repeat("가", MaxCodeHint+1))},
		"negative order": {Name: "지어낸 사이트", HTML: madeUp, SortOrder: -1},
	} {
		if _, err := svc.Create(ctx, in, "admin"); errCode(err) != "COMMON400" {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	/* {{code}} as it is, and written as character references, which only filtering turns into it. */
	placeholders := []string{
		`<a href="https://sponsor.example.test/{{code}}">x</a>`,
		`<a href="https://sponsor.example.test/&#123;&#123;code&#125;&#125;">x</a>`,
	}
	const placeholderLeft = "{{code}} 없이 사이트에서 받은 HTML을 그대로 넣어 주세요."
	for _, html := range placeholders {
		var re *response.Error
		if _, err := svc.Create(ctx, Input{Name: "지어낸 사이트", HTML: html}, "admin"); !errors.As(err, &re) || re.Fields["html"] != placeholderLeft {
			t.Fatalf("create with %s = %v", html, err)
		}
	}
	a, err := svc.Create(ctx, Input{Name: " 지어낸   사이트 ", HTML: madeUp, CodeHint: strPtr(" 캠페인 화면의 코드 ")}, "admin")
	if err != nil || a.Name != "지어낸 사이트" || a.UseYn != "Y" || *a.CodeHint != "캠페인 화면의 코드" {
		t.Fatalf("create = %+v %v", a, err)
	}
	if _, err := svc.Create(ctx, Input{Name: "지어낸 사이트", HTML: madeUp}, "admin"); errCode(err) != "REVIEW045" {
		t.Fatalf("a live name is taken: %v", err)
	}
	b, err := svc.Create(ctx, Input{Name: "다른 사이트", HTML: madeUp, SortOrder: 2}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, b.TemplateID, Input{Name: "지어낸 사이트", HTML: madeUp}, "admin"); errCode(err) != "REVIEW045" {
		t.Fatalf("an edit cannot take a live name: %v", err)
	}
	for _, html := range placeholders {
		var re *response.Error
		if _, err := svc.Update(ctx, b.TemplateID, Input{Name: "다른 사이트", HTML: html}, "admin"); !errors.As(err, &re) || re.Fields["html"] != placeholderLeft {
			t.Fatalf("edit with %s = %v", html, err)
		}
	}
	if _, err := svc.Update(ctx, "none", Input{Name: "새 이름", HTML: madeUp}, "admin"); errCode(err) != "REVIEW044" {
		t.Fatalf("unknown = %v", err)
	}
	if _, err := svc.Disable(ctx, "none", "admin"); errCode(err) != "REVIEW044" {
		t.Fatalf("unknown = %v", err)
	}
	off, err := svc.Disable(ctx, a.TemplateID, "admin")
	if err != nil || off.UseYn != "N" {
		t.Fatalf("disable = %+v %v", off, err)
	}
	cs, err := svc.Choices(ctx)
	if err != nil || len(cs) != 1 || cs[0].TemplateID != b.TemplateID {
		t.Fatalf("members see only the live ones: %+v %v", cs, err)
	}
	if _, err := svc.Create(ctx, Input{Name: "지어낸 사이트", HTML: madeUp}, "admin"); err != nil {
		t.Fatalf("a turned-off template frees its name: %v", err)
	}
	if all, _ := svc.List(ctx); len(all) != 3 {
		t.Fatalf("admins see all: %d", len(all))
	}
}

func strPtr(s string) *string { return &s }

type members map[string]bool

func (m members) IsMember(_ context.Context, id string) (bool, error) { return m[id], nil }

/* The admin half answers 403 to a member and the member half 403 to a non-member, before any store call. */
func TestRoutesCheckRoleAndMembership(t *testing.T) {
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewHandler(NewService(&memStore{}), members{"member": true}).Routes(r)
	for _, c := range []struct {
		method, path, user, role string
		want                     int
	}{
		{http.MethodGet, "/sponsor-templates", "", "", http.StatusUnauthorized},
		{http.MethodGet, "/sponsor-templates", "stranger", "USER", http.StatusForbidden},
		{http.MethodGet, "/sponsor-templates", "member", "USER", http.StatusOK},
		{http.MethodGet, "/admin/sponsor-templates", "member", "USER", http.StatusForbidden},
		{http.MethodPost, "/admin/sponsor-templates", "member", "USER", http.StatusForbidden},
		{http.MethodPut, "/admin/sponsor-templates/x", "member", "USER", http.StatusForbidden},
		{http.MethodPost, "/admin/sponsor-templates/x/disable", "", "", http.StatusUnauthorized},
		{http.MethodGet, "/admin/sponsor-templates", "admin", "ADMIN", http.StatusOK},
		{http.MethodPost, "/admin/sponsor-templates/x/disable", "admin", "ADMIN", http.StatusNotFound},
	} {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader("{}"))
		if c.user != "" {
			req.Header.Set(authheader.HeaderUserID, c.user)
			req.Header.Set(authheader.HeaderUserRole, c.role)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != c.want {
			t.Fatalf("%s %s as %q = %d, want %d", c.method, c.path, c.user, w.Code, c.want)
		}
	}
}
