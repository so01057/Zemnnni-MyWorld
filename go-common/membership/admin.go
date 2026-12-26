package membership

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// DefaultGrade is the lowest grade, given to every new member. Each service's migrations put
// it in the grade master.
const DefaultGrade = "MEMBER"

// LocalTime writes a TIMESTAMP the way Jackson writes a Java LocalDateTime:
// 2026-12-09T02:00:22.123456, with the fraction trimmed and no zone.
type LocalTime time.Time

func (t LocalTime) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Time(t).Format("2006-01-02T15:04:05.999999999"))
}

func localTime(t *time.Time) *LocalTime {
	if t == nil {
		return nil
	}
	v := LocalTime(*t)
	return &v
}

// GradeResponse matches the Java GradeMasterResponse.
type GradeResponse struct {
	GradeCode string     `json:"gradeCode"`
	GradeName string     `json:"gradeName"`
	Priority  int        `json:"priority"`
	UseYn     string     `json:"useYn"`
	CreateDt  *LocalTime `json:"createDt"`
	ModifyDt  *LocalTime `json:"modifyDt"`
}

func gradeResponse(x Grade) GradeResponse {
	return GradeResponse{GradeCode: x.Code, GradeName: x.Name, Priority: x.Priority, UseYn: x.UseYn,
		CreateDt: localTime(x.CreateDt), ModifyDt: localTime(x.ModifyDt)}
}

// GradeRequest matches the Java GradeMasterRequest.
type GradeRequest struct {
	GradeCode string  `json:"gradeCode"`
	GradeName *string `json:"gradeName"`
	Priority  int     `json:"priority"`
	UseYn     *string `json:"useYn"`
}

// PolicyResponse matches the Java AccessPolicyResponse.
type PolicyResponse struct {
	PolicyID      string     `json:"policyId"`
	PathPattern   string     `json:"pathPattern"`
	HTTPMethod    string     `json:"httpMethod"`
	AccessLevel   string     `json:"accessLevel"`
	RequiredGrade *string    `json:"requiredGrade"`
	Description   *string    `json:"description"`
	UseYn         string     `json:"useYn"`
	SortOrder     int        `json:"sortOrder"`
	CreateDt      *LocalTime `json:"createDt"`
	ModifyDt      *LocalTime `json:"modifyDt"`
}

func policyResponse(x PolicyRow) PolicyResponse {
	return PolicyResponse{PolicyID: x.ID, PathPattern: x.PathPattern, HTTPMethod: x.HTTPMethod, AccessLevel: x.AccessLevel,
		RequiredGrade: x.RequiredGrade, Description: x.Description, UseYn: x.UseYn, SortOrder: x.SortOrder,
		CreateDt: localTime(x.CreateDt), ModifyDt: localTime(x.ModifyDt)}
}

// PolicyRequest matches the Java AccessPolicyRequest.
type PolicyRequest struct {
	PathPattern   *string `json:"pathPattern"`
	HTTPMethod    *string `json:"httpMethod"`
	AccessLevel   *string `json:"accessLevel"`
	RequiredGrade *string `json:"requiredGrade"`
	Description   *string `json:"description"`
	UseYn         *string `json:"useYn"`
	SortOrder     int     `json:"sortOrder"`
}

func validYn(p *string) bool { return p == nil || *p == ids.Yes || *p == ids.No }

func blankToNil(p *string) *string {
	if p == nil || strings.TrimSpace(*p) == "" {
		return nil
	}
	return p
}

// The admin services. Same rules as the Java GradeMasterService and AccessPolicyService.

func (g *Guard) Grades(ctx context.Context) ([]GradeResponse, error) {
	rows, err := g.listGrades(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]GradeResponse, 0, len(rows))
	for _, x := range rows {
		out = append(out, gradeResponse(x))
	}
	return out, nil
}

func (g *Guard) CreateGrade(ctx context.Context, in GradeRequest, user string) (GradeResponse, error) {
	code := strings.TrimSpace(in.GradeCode)
	if code == "" || len(code) > 20 || in.GradeName == nil || strings.TrimSpace(*in.GradeName) == "" || !validYn(in.UseYn) {
		return GradeResponse{}, response.ErrInvalidRequest
	}
	existing, err := g.findGrade(ctx, code)
	if err != nil {
		return GradeResponse{}, err
	}
	if existing != nil {
		return GradeResponse{}, ErrGradeDuplicated(code)
	}
	t := now()
	x := Grade{Code: code, Name: *in.GradeName, Priority: in.Priority, UseYn: ids.Yes, Creator: &user, CreateDt: &t, Modifier: &user, ModifyDt: &t}
	if in.UseYn != nil {
		x.UseYn = *in.UseYn
	}
	if err := g.insertGrade(ctx, x); err != nil {
		return GradeResponse{}, err
	}
	slog.InfoContext(ctx, "[Guard] 등급 생성", "gradeCode", x.Code, "gradeName", x.Name)
	return gradeResponse(x), nil
}

func (g *Guard) UpdateGrade(ctx context.Context, code string, in GradeRequest, user string) (GradeResponse, error) {
	if !validYn(in.UseYn) {
		return GradeResponse{}, response.ErrInvalidRequest
	}
	x, err := g.findGrade(ctx, code)
	if err != nil {
		return GradeResponse{}, err
	}
	if x == nil {
		return GradeResponse{}, ErrGradeNotFound
	}
	if in.GradeName != nil {
		x.Name = *in.GradeName
	}
	if in.UseYn != nil {
		x.UseYn = *in.UseYn
	}
	if in.Priority > 0 {
		x.Priority = in.Priority
	}
	t := now()
	x.Modifier, x.ModifyDt = &user, &t
	if err := g.updateGrade(ctx, *x); err != nil {
		return GradeResponse{}, err
	}
	slog.InfoContext(ctx, "[Guard] 등급 수정", "gradeCode", code)
	return gradeResponse(*x), nil
}

// DeleteGrade refuses a grade that members or policies still use (COMMON110), before the
// foreign keys would.
func (g *Guard) DeleteGrade(ctx context.Context, code string) error {
	x, err := g.findGrade(ctx, code)
	if err != nil {
		return err
	}
	if x == nil {
		return ErrGradeNotFound
	}
	members, policies, err := g.gradeUse(ctx, code)
	if err != nil {
		return err
	}
	if members > 0 || policies > 0 {
		return ErrGradeInUse(code, members, policies)
	}
	if err := g.deleteGrade(ctx, code); err != nil {
		return err
	}
	slog.InfoContext(ctx, "[Guard] 등급 삭제", "gradeCode", code)
	return nil
}

func (g *Guard) Policies(ctx context.Context) ([]PolicyResponse, error) {
	rows, err := g.listPolicies(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PolicyResponse, 0, len(rows))
	for _, x := range rows {
		out = append(out, policyResponse(x))
	}
	return out, nil
}

func (g *Guard) CreatePolicy(ctx context.Context, in PolicyRequest, user string) (PolicyResponse, error) {
	if in.PathPattern == nil || strings.TrimSpace(*in.PathPattern) == "" || in.AccessLevel == nil || !ValidLevel(*in.AccessLevel) || !validYn(in.UseYn) {
		return PolicyResponse{}, response.ErrInvalidRequest
	}
	t := now()
	x := PolicyRow{ID: ids.NewULID(), PathPattern: *in.PathPattern, HTTPMethod: "ANY", AccessLevel: *in.AccessLevel,
		RequiredGrade: blankToNil(in.RequiredGrade), Description: in.Description, UseYn: ids.Yes, SortOrder: in.SortOrder,
		CreateDt: &t, ModifyDt: &t}
	if in.HTTPMethod != nil {
		x.HTTPMethod = *in.HTTPMethod
	}
	if in.UseYn != nil {
		x.UseYn = *in.UseYn
	}
	if err := g.insertPolicy(ctx, x, user); err != nil {
		return PolicyResponse{}, gradeReference(err)
	}
	g.Refresh(ctx)
	slog.InfoContext(ctx, "[Guard] 접근 정책 생성", "policyId", x.ID, "pattern", x.PathPattern)
	return policyResponse(x), nil
}

func (g *Guard) UpdatePolicy(ctx context.Context, id string, in PolicyRequest, user string) (PolicyResponse, error) {
	if (in.AccessLevel != nil && !ValidLevel(*in.AccessLevel)) || !validYn(in.UseYn) {
		return PolicyResponse{}, response.ErrInvalidRequest
	}
	x, err := g.findPolicy(ctx, id)
	if err != nil {
		return PolicyResponse{}, err
	}
	if x == nil {
		return PolicyResponse{}, ErrPolicyNotFound
	}
	if in.PathPattern != nil {
		x.PathPattern = *in.PathPattern
	}
	if in.HTTPMethod != nil {
		x.HTTPMethod = *in.HTTPMethod
	}
	if in.AccessLevel != nil {
		x.AccessLevel = *in.AccessLevel
	}
	if in.Description != nil {
		x.Description = in.Description
	}
	if in.UseYn != nil {
		x.UseYn = *in.UseYn
	}
	/* Like the Java service: the required grade is always replaced, so leaving it out clears it. */
	x.RequiredGrade = blankToNil(in.RequiredGrade)
	if in.SortOrder > 0 {
		x.SortOrder = in.SortOrder
	}
	t := now()
	x.ModifyDt = &t
	if err := g.updatePolicy(ctx, *x, user); err != nil {
		return PolicyResponse{}, gradeReference(err)
	}
	g.Refresh(ctx)
	slog.InfoContext(ctx, "[Guard] 접근 정책 수정", "policyId", id)
	return policyResponse(*x), nil
}

func (g *Guard) DeletePolicy(ctx context.Context, id string) error {
	n, err := g.deletePolicy(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrPolicyNotFound
	}
	g.Refresh(ctx)
	slog.InfoContext(ctx, "[Guard] 접근 정책 삭제", "policyId", id)
	return nil
}

// gradeReference turns a foreign key failure on required_grade (a grade that does not exist)
// into 400 instead of a server error.
func gradeReference(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.",
			Fields: map[string]string{"requiredGrade": "등급 마스터에 없는 등급입니다."}}
	}
	return err
}

// The member services. Same rules as the Java ServiceMemberService.

func (g *Guard) Join(ctx context.Context, userID string) error {
	status, err := g.memberStatus(ctx, userID)
	if err != nil {
		return err
	}
	switch status {
	case ids.Yes:
		return ErrAlreadyMember
	case "":
		err = g.insertMember(ctx, userID, now())
	default:
		err = g.setMemberStatus(ctx, userID, ids.Yes, now())
	}
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "[Guard] 정회원 가입 완료", "userId", userID)
	return nil
}

func (g *Guard) Withdraw(ctx context.Context, userID string) error {
	status, err := g.memberStatus(ctx, userID)
	if err != nil {
		return err
	}
	if status != ids.Yes {
		return ErrMemberNotFound
	}
	if err := g.setMemberStatus(ctx, userID, ids.No, now()); err != nil {
		return err
	}
	slog.InfoContext(ctx, "[Guard] 서비스 탈퇴 완료", "userId", userID)
	return nil
}

// Routes mounts the member API under memberPath (POST join, DELETE withdraw, GET status) and
// the admin API under adminPath (grades and access-policies). The Guard middleware already
// decides who may call them: adminPath contains an /admin segment, so it needs ADMIN.
func (g *Guard) Routes(r chi.Router, memberPath, adminPath string) {
	r.Route(memberPath, func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Post("/join", g.handle(func(r *http.Request, u authheader.User) (any, error) { return nil, g.Join(r.Context(), u.ID) }))
		r.Delete("/withdraw", g.handle(func(r *http.Request, u authheader.User) (any, error) { return nil, g.Withdraw(r.Context(), u.ID) }))
		r.Get("/status", g.handle(func(r *http.Request, u authheader.User) (any, error) { return g.IsMember(r.Context(), u.ID) }))
	})
	r.Route(adminPath, func(r chi.Router) {
		r.Use(authheader.RequireAdmin)
		r.Get("/grades", g.handle(func(r *http.Request, _ authheader.User) (any, error) { return g.Grades(r.Context()) }))
		r.Post("/grades", g.handle(func(r *http.Request, u authheader.User) (any, error) {
			var in GradeRequest
			if err := decode(r, &in); err != nil {
				return nil, err
			}
			return g.CreateGrade(r.Context(), in, u.ID)
		}))
		r.Put("/grades/{code}", g.handle(func(r *http.Request, u authheader.User) (any, error) {
			var in GradeRequest
			if err := decode(r, &in); err != nil {
				return nil, err
			}
			return g.UpdateGrade(r.Context(), chi.URLParam(r, "code"), in, u.ID)
		}))
		r.Delete("/grades/{code}", g.handle(func(r *http.Request, _ authheader.User) (any, error) {
			return nil, g.DeleteGrade(r.Context(), chi.URLParam(r, "code"))
		}))
		r.Get("/access-policies", g.handle(func(r *http.Request, _ authheader.User) (any, error) { return g.Policies(r.Context()) }))
		r.Post("/access-policies", g.handle(func(r *http.Request, u authheader.User) (any, error) {
			var in PolicyRequest
			if err := decode(r, &in); err != nil {
				return nil, err
			}
			return g.CreatePolicy(r.Context(), in, u.ID)
		}))
		r.Post("/access-policies/refresh", g.handle(func(r *http.Request, _ authheader.User) (any, error) {
			g.Refresh(r.Context())
			return nil, nil
		}))
		r.Put("/access-policies/{id}", g.handle(func(r *http.Request, u authheader.User) (any, error) {
			var in PolicyRequest
			if err := decode(r, &in); err != nil {
				return nil, err
			}
			return g.UpdatePolicy(r.Context(), chi.URLParam(r, "id"), in, u.ID)
		}))
		r.Delete("/access-policies/{id}", g.handle(func(r *http.Request, _ authheader.User) (any, error) {
			return nil, g.DeletePolicy(r.Context(), chi.URLParam(r, "id"))
		}))
	})
}

func (g *Guard) handle(fn func(*http.Request, authheader.User) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out, err := fn(r, authheader.From(r.Context()))
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		response.OK(w, out)
	}
}

// decode reads the JSON body into v. A missing or broken body is COMMON400, and so is one with
// a NUL character in any of its text, which Postgres cannot store.
func decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 64<<10)
	var body json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || hasNUL(body) || json.Unmarshal(body, v) != nil {
		return response.ErrInvalidRequest
	}
	return nil
}

// hasNUL reports whether any string or key of the JSON value holds a NUL, at any depth and in
// fields v does not have. JSON can only write one as the escape \u0000, so a body without those
// characters is not read again; with them, the tokens tell a NUL from an escaped backslash
// before "u0000".
func hasNUL(body []byte) bool {
	if !bytes.Contains(body, []byte(`\u0000`)) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	for {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		if s, ok := tok.(string); ok && strings.ContainsRune(s, 0) {
			return true
		}
	}
}
