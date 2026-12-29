package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

const (
	owner = "01OWNER0000000000000000000"
	other = "01OTHER0000000000000000000"
)

// memStore keeps rows in maps. Tx runs on the same maps: the rules under test do not depend
// on rollback.
type memStore struct {
	portfolios map[string]Portfolio
	links      map[string]Link
	linkReads  int
}

func newMem() *memStore {
	return &memStore{portfolios: map[string]Portfolio{}, links: map[string]Link{}}
}

func (m *memStore) Find(_ context.Context, id string) (*Portfolio, error) {
	p, ok := m.portfolios[id]
	if !ok {
		return nil, nil
	}
	return &p, nil
}

func (m *memStore) ListByUser(_ context.Context, userID string) ([]Portfolio, error) {
	var out []Portfolio
	for _, p := range m.portfolios {
		if p.UserID == userID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *memStore) LinksOf(_ context.Context, ids []string) ([]Link, error) {
	m.linkReads++
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []Link
	for _, l := range m.links {
		if want[l.PortfolioID] {
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SortOrder < out[j].SortOrder })
	return out, nil
}

func (m *memStore) Insert(_ context.Context, p Portfolio) error { m.portfolios[p.ID] = p; return nil }
func (m *memStore) Update(_ context.Context, p Portfolio) error { m.portfolios[p.ID] = p; return nil }
func (m *memStore) Delete(_ context.Context, id string) error   { delete(m.portfolios, id); return nil }

func (m *memStore) InsertLinks(_ context.Context, links []Link) error {
	for _, l := range links {
		m.links[l.ID] = l
	}
	return nil
}

func (m *memStore) DeleteLinks(_ context.Context, portfolioID string) error {
	for id, l := range m.links {
		if l.PortfolioID == portfolioID {
			delete(m.links, id)
		}
	}
	return nil
}

func (m *memStore) RemoveUser(context.Context, string) (int64, int64, int64, error) {
	return 0, 0, 0, nil
}
func (m *memStore) Tx(_ context.Context, fn func(Store) error) error { return fn(m) }

func str(s string) *string { return &s }

var (
	ownerUser = authheader.User{ID: owner, Role: authheader.RoleUser}
	otherUser = authheader.User{ID: other, Role: authheader.RoleUser}
	adminUser = authheader.User{ID: other, Role: authheader.RoleAdmin}
)

func newSvc(m *memStore) *Service {
	s := NewService(m)
	s.now = func() time.Time { return time.Date(2026, 12, 9, 1, 2, 3, 0, time.UTC) }
	return s
}

func TestCreateKeepsValuesAndSkipsBlankLinks(t *testing.T) {
	m := newMem()
	links := []LinkInput{
		{LinkType: str("GITHUB"), LinkLabel: str("코드"), LinkURL: str(" https://github.com/x ")},
		{LinkType: str("DEPLOY"), LinkURL: str("  ")},
	}
	out, err := newSvc(m).Create(context.Background(), Input{PortfolioName: str("내 기술주 포트폴리오"), Subtitle: str("부제"),
		TechStack: str("React, Java"), Links: &links}, ownerUser)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.ID) != 26 || out.UserID != owner || out.PortfolioName != "내 기술주 포트폴리오" || *out.Subtitle != "부제" ||
		*out.TechStack != "React, Java" || out.UseYn != "Y" || out.FormattedCreateDt != "2026-12-09 01:02:03" {
		t.Fatalf("response = %+v", out)
	}
	if len(out.Links) != 1 || out.Links[0].LinkURL != "https://github.com/x" || out.Links[0].LinkLabel != "코드" || len(m.links) != 1 {
		t.Fatalf("links = %+v", out.Links)
	}
}

func TestCreateNeedsName(t *testing.T) {
	_, err := newSvc(newMem()).Create(context.Background(), Input{PortfolioName: str(" ")}, ownerUser)
	var e *response.Error
	if !errors.As(err, &e) || e.Code != "COMMON400" {
		t.Fatalf("err = %v", err)
	}
}

func TestLinkWithoutTypeIsEtcAndLabelFallsBackToType(t *testing.T) {
	got := newLinks("P", []LinkInput{{LinkURL: str("https://x")}, {LinkType: str("GITHUB"), LinkURL: str("https://y")}})
	if got[0].Type != "ETC" || got[0].Label != "ETC" || got[1].Label != "GITHUB" || got[1].SortOrder != 1 {
		t.Fatalf("links = %+v", got)
	}
}

func seeded(t *testing.T) (*memStore, string) {
	t.Helper()
	m := newMem()
	links := []LinkInput{{LinkType: str("GITHUB"), LinkLabel: str("코드"), LinkURL: str("https://github.com/x")}}
	out, err := newSvc(m).Create(context.Background(), Input{PortfolioName: str("반도체 집중 포트"), TechStack: str("C++"), Links: &links}, ownerUser)
	if err != nil {
		t.Fatal(err)
	}
	return m, out.ID
}

func TestGetByOwnerAndAdminButNotOthers(t *testing.T) {
	m, id := seeded(t)
	svc := newSvc(m)
	for _, u := range []authheader.User{ownerUser, adminUser} {
		out, err := svc.Get(context.Background(), id, u)
		if err != nil || out.UserID != owner || len(out.Links) != 1 {
			t.Fatalf("Get by %s = %+v, %v", u.Role, out, err)
		}
	}
	if _, err := svc.Get(context.Background(), id, otherUser); err != response.ErrForbidden {
		t.Fatalf("other user err = %v", err)
	}
	if _, err := svc.Get(context.Background(), "missing", ownerUser); err != ErrNotFound {
		t.Fatalf("missing err = %v", err)
	}
}

func TestMineGroupsLinksPerPortfolio(t *testing.T) {
	m, first := seeded(t)
	svc := newSvc(m)
	if _, err := svc.Create(context.Background(), Input{PortfolioName: str("포트2")}, ownerUser); err != nil {
		t.Fatal(err)
	}
	m.linkReads = 0
	list, err := svc.Mine(context.Background(), owner)
	if err != nil || len(list) != 2 || m.linkReads != 1 {
		t.Fatalf("list = %+v, reads = %d, err = %v", list, m.linkReads, err)
	}
	for _, p := range list {
		want := 0
		if p.ID == first {
			want = 1
		}
		if len(p.Links) != want || p.FormattedCreateDt != "2026-12-09" {
			t.Fatalf("portfolio %s = %+v", p.ID, p)
		}
	}
}

func TestMineEmptyReadsNoLinks(t *testing.T) {
	m := newMem()
	list, err := newSvc(m).Mine(context.Background(), owner)
	if err != nil || len(list) != 0 || list == nil || m.linkReads != 0 {
		t.Fatalf("list = %#v, reads = %d", list, m.linkReads)
	}
}

func TestUpdateKeepsLinksWhenNotGivenAndBlocksOthers(t *testing.T) {
	m, id := seeded(t)
	svc := newSvc(m)
	if _, err := svc.Update(context.Background(), id, Input{PortfolioName: str("가로채기")}, otherUser); err != response.ErrForbidden {
		t.Fatalf("other user err = %v", err)
	}
	if m.portfolios[id].Name != "반도체 집중 포트" {
		t.Fatal("other user's update was stored")
	}
	out, err := svc.Update(context.Background(), id, Input{PortfolioName: str("새 이름"), UseYn: str("X")}, ownerUser)
	if err != nil || out.PortfolioName != "새 이름" || *out.TechStack != "C++" || len(out.Links) != 1 || out.UseYn != "Y" {
		t.Fatalf("update = %+v, %v", out, err)
	}
	empty := []LinkInput{}
	if out, err = svc.Update(context.Background(), id, Input{Links: &empty}, ownerUser); err != nil || len(out.Links) != 0 || len(m.links) != 0 {
		t.Fatalf("empty links must remove all: %+v, %v", out, err)
	}
}

// optionalFields lists the fields a blank value clears, by JSON name.
var optionalFields = map[string]func(*Response) *string{
	"subtitle":    func(r *Response) *string { return r.Subtitle },
	"description": func(r *Response) *string { return r.Description },
	"techStack":   func(r *Response) *string { return r.TechStack },
	"startDt":     func(r *Response) *string { return r.StartDt },
	"endDt":       func(r *Response) *string { return r.EndDt },
	"projectRole": func(r *Response) *string { return r.ProjectRole },
}

// input decodes a request body the way the handler does, so null and a missing key are both covered.
func input(t *testing.T, body map[string]any) Input {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var in Input
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	return in
}

func TestUpdateClearsOnlyTheBlankField(t *testing.T) {
	ctx := context.Background()
	for field := range optionalFields {
		for _, tc := range []struct {
			name    string
			body    map[string]any
			cleared bool
		}{
			{"empty", map[string]any{field: ""}, true},
			{"spaces", map[string]any{field: " \t "}, true},
			{"null", map[string]any{field: nil}, false},
			{"missing", map[string]any{}, false},
		} {
			t.Run(field+"/"+tc.name, func(t *testing.T) {
				svc := newSvc(newMem())
				full := map[string]any{"portfolioName": "이름"}
				for f := range optionalFields {
					full[f] = "값 " + f
				}
				created, err := svc.Create(ctx, input(t, full), ownerUser)
				if err != nil {
					t.Fatal(err)
				}
				updated, err := svc.Update(ctx, created.ID, input(t, tc.body), ownerUser)
				if err != nil {
					t.Fatal(err)
				}
				read, err := svc.Get(ctx, created.ID, ownerUser)
				if err != nil {
					t.Fatal(err)
				}
				list, err := svc.Mine(ctx, owner)
				if err != nil || len(list) != 1 {
					t.Fatalf("list = %+v, %v", list, err)
				}
				for where, r := range map[string]*Response{"update": &updated, "get": &read, "list": &list[0]} {
					for f, get := range optionalFields {
						got := get(r)
						if f == field && tc.cleared {
							if got != nil {
								t.Errorf("%s: %s = %q, want nil", where, f, *got)
							}
						} else if got == nil || *got != "값 "+f {
							t.Errorf("%s: %s changed, want it kept", where, f)
						}
					}
				}
			})
		}
	}
}

func TestCreateStoresBlankOptionalFieldsAsNil(t *testing.T) {
	for _, v := range []string{"", "  "} {
		body := map[string]any{"portfolioName": "이름"}
		for f := range optionalFields {
			body[f] = v
		}
		out, err := newSvc(newMem()).Create(context.Background(), input(t, body), ownerUser)
		if err != nil {
			t.Fatal(err)
		}
		for f, get := range optionalFields {
			if got := get(&out); got != nil {
				t.Errorf("%q: %s = %q, want nil", v, f, *got)
			}
		}
	}
}

func TestUpdateRefusesBlankNameLikeCreate(t *testing.T) {
	m, id := seeded(t)
	svc := newSvc(m)
	for _, name := range []string{"", "  "} {
		_, createErr := svc.Create(context.Background(), Input{PortfolioName: str(name)}, ownerUser)
		_, err := svc.Update(context.Background(), id, Input{PortfolioName: str(name), TechStack: str("")}, ownerUser)
		var e *response.Error
		if !errors.As(err, &e) || e.Status != 400 || e.Code != "COMMON400" || !reflect.DeepEqual(err, createErr) {
			t.Fatalf("name %q: update err = %v, create err = %v", name, err, createErr)
		}
	}
	if p := m.portfolios[id]; p.Name != "반도체 집중 포트" || p.TechStack == nil {
		t.Fatalf("a refused update was stored: %+v", p)
	}
	for _, body := range []map[string]any{{"portfolioName": nil}, {}} {
		if _, err := svc.Update(context.Background(), id, input(t, body), ownerUser); err != nil || m.portfolios[id].Name != "반도체 집중 포트" {
			t.Fatalf("%v must keep the name: %q, %v", body, m.portfolios[id].Name, err)
		}
	}
}

func TestToggleAndDelete(t *testing.T) {
	m, id := seeded(t)
	svc := newSvc(m)
	if err := svc.Toggle(context.Background(), id, ownerUser); err != nil || m.portfolios[id].UseYn != "N" {
		t.Fatalf("toggle: %v %+v", err, m.portfolios[id])
	}
	if err := svc.Delete(context.Background(), id, otherUser); err != response.ErrForbidden {
		t.Fatalf("other delete err = %v", err)
	}
	if err := svc.Delete(context.Background(), id, ownerUser); err != nil || len(m.portfolios) != 0 || len(m.links) != 0 {
		t.Fatalf("delete: %v, portfolios %d, links %d", err, len(m.portfolios), len(m.links))
	}
}
