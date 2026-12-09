// Package membership is the per-service access control every member service shares: who is a
// service member, which grade they hold, and which access level each path needs. Admins edit
// the policy rows on the admin screen, so the rules live in each service's own tables.
//
// Java counterpart: com.zemnnni.common.membership (DynamicAccessPolicyFilter, PolicyCache,
// ServiceMemberChecker) and the COMMON1xx codes of CommonErrorCode.
package membership

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Access levels, lowest first. The names are stored in the policy table's access_level column.
const (
	Public        = "PUBLIC"
	Authenticated = "AUTHENTICATED"
	ServiceMember = "SERVICE_MEMBER"
	ServiceGrade  = "SERVICE_GRADE"
	Admin         = "ADMIN"
)

// Levels lists every access level in order. The policy table's check constraint allows these.
var Levels = []string{Public, Authenticated, ServiceMember, ServiceGrade, Admin}

// ValidLevel reports whether s is one of Levels.
func ValidLevel(s string) bool {
	for _, l := range Levels {
		if l == s {
			return true
		}
	}
	return false
}

// Errors with the same codes and wording as the Java CommonErrorCode.
var (
	ErrPolicyNotFound = &response.Error{Status: http.StatusNotFound, Code: "COMMON101", Detail: "접근 정책을 찾을 수 없습니다."}
	ErrGradeNotFound  = &response.Error{Status: http.StatusNotFound, Code: "COMMON102", Detail: "등급을 찾을 수 없습니다."}
	ErrMemberNotFound = &response.Error{Status: http.StatusNotFound, Code: "COMMON104", Detail: "정회원 정보를 찾을 수 없습니다."}
	ErrAlreadyMember  = &response.Error{Status: http.StatusConflict, Code: "COMMON105", Detail: "이미 정회원 가입이 완료된 계정입니다."}
	ErrAdminRequired  = &response.Error{Status: http.StatusForbidden, Code: "COMMON106", Detail: "관리자 권한이 필요합니다."}
	ErrGradeMisconfig = &response.Error{Status: http.StatusForbidden, Code: "COMMON107", Detail: "접근 등급 설정이 올바르지 않습니다."}
	ErrMemberRequired = &response.Error{Status: http.StatusForbidden, Code: "COMMON109", Detail: "서비스 정회원 가입이 필요합니다."}
)

// ErrGradeDuplicated is COMMON103 for one grade code.
func ErrGradeDuplicated(code string) error {
	return &response.Error{Status: http.StatusConflict, Code: "COMMON103", Detail: "이미 존재하는 등급 코드입니다: " + code}
}

// ErrGradeRequired is COMMON108: the user's grade is below the one the policy asks for.
func ErrGradeRequired(grade string) error {
	return &response.Error{Status: http.StatusForbidden, Code: "COMMON108", Detail: "'" + grade + "' 이상의 등급이 필요합니다."}
}

// ErrGradeInUse is COMMON110: members or policies still use the grade.
func ErrGradeInUse(code string, members, policies int64) error {
	return &response.Error{Status: http.StatusConflict, Code: "COMMON110",
		Detail: fmt.Sprintf("사용 중인 등급은 삭제할 수 없습니다: %s (정회원 %d명, 접근 정책 %d개)", code, members, policies)}
}

// Tables names a service's membership tables, e.g. pf_service_member, pf_access_policy and
// pf_grade_master. The names go into SQL as text, so New checks them.
type Tables struct {
	Member string
	Policy string
	Grade  string
}

var identifier = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

func (t Tables) check() error {
	for _, n := range []string{t.Member, t.Policy, t.Grade} {
		if !identifier.MatchString(n) {
			return fmt.Errorf("membership 테이블 이름이 올바르지 않다: %q", n)
		}
	}
	return nil
}

// Policy is one active row of the policy table.
type Policy struct {
	ID            string
	PathPattern   string
	HTTPMethod    string
	AccessLevel   string
	RequiredGrade string
}

// Guard decides access for every request. It caches the policy rows for ttl, like the Java
// PolicyCache, and asks the database about membership and grades per request.
type Guard struct {
	pool         *pgxpool.Pool
	tables       Tables
	defaultLevel string
	ttl          time.Duration

	mu       sync.Mutex
	policies []Policy
	loadedAt time.Time
}

// New builds a Guard. defaultLevel applies to paths no policy matches.
func New(pool *pgxpool.Pool, tables Tables, defaultLevel string, ttl time.Duration) (*Guard, error) {
	if err := tables.check(); err != nil {
		return nil, err
	}
	if !ValidLevel(defaultLevel) {
		return nil, fmt.Errorf("기본 접근 레벨이 올바르지 않다: %q", defaultLevel)
	}
	return &Guard{pool: pool, tables: tables, defaultLevel: defaultLevel, ttl: ttl}, nil
}

// Tables returns the table names the guard was built with.
func (g *Guard) Tables() Tables { return g.tables }

// Refresh reloads the policy rows now. On a database error the old rows stay in use.
func (g *Guard) Refresh(ctx context.Context) {
	rows, err := g.pool.Query(ctx, `SELECT policy_id, path_pattern, http_method, access_level, COALESCE(required_grade, '')
		FROM `+g.tables.Policy+` WHERE use_yn = 'Y' ORDER BY sort_order ASC`)
	var loaded []Policy
	if err == nil {
		loaded, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Policy, error) {
			var p Policy
			err := r.Scan(&p.ID, &p.PathPattern, &p.HTTPMethod, &p.AccessLevel, &p.RequiredGrade)
			return p, err
		})
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if err != nil {
		slog.WarnContext(ctx, "[Guard] 접근 정책을 읽지 못해 이전 정책을 계속 쓴다", "error", err.Error())
		return
	}
	g.policies, g.loadedAt = loaded, time.Now()
}

func (g *Guard) current(ctx context.Context) []Policy {
	g.mu.Lock()
	stale := time.Since(g.loadedAt) > g.ttl
	g.mu.Unlock()
	if stale {
		g.Refresh(ctx)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.policies
}

// Resolve returns the access level a request needs and the policy that set it (nil when the
// default or the admin-path rule applied). A path with an /admin segment always needs ADMIN.
func (g *Guard) Resolve(ctx context.Context, method, p string) (string, *Policy) {
	var matched *Policy
	for _, x := range g.current(ctx) {
		if (strings.EqualFold(x.HTTPMethod, "ANY") || strings.EqualFold(x.HTTPMethod, method)) && MatchPath(x.PathPattern, p) {
			matched = &x
			break
		}
	}
	switch {
	case MatchPath("/**/admin/**", p):
		return Admin, matched
	case matched != nil:
		return matched.AccessLevel, matched
	default:
		return g.defaultLevel, nil
	}
}

// Middleware enforces the policies. Put it after authheader.Optional.
func (g *Guard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := g.check(r); err != nil {
			response.Fail(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (g *Guard) check(r *http.Request) error {
	ctx := r.Context()
	level, policy := g.Resolve(ctx, r.Method, r.URL.Path)
	if level == Public {
		return nil
	}
	u := authheader.From(ctx)
	if !u.SignedIn() {
		return response.ErrUnauthorized
	}
	switch level {
	case Authenticated:
		return nil
	case Admin:
		if !u.Admin() {
			return ErrAdminRequired
		}
		return nil
	case ServiceGrade:
		if u.Admin() {
			return nil
		}
		if policy == nil || strings.TrimSpace(policy.RequiredGrade) == "" {
			return ErrGradeMisconfig
		}
		ok, err := g.HasGrade(ctx, u.ID, policy.RequiredGrade)
		if err != nil {
			return err
		}
		if !ok {
			return ErrGradeRequired(policy.RequiredGrade)
		}
		return nil
	default:
		ok, err := g.IsMember(ctx, u.ID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrMemberRequired
		}
		return nil
	}
}

// IsMember reports whether the user is an active service member.
func (g *Guard) IsMember(ctx context.Context, userID string) (bool, error) {
	if userID == "" {
		return false, nil
	}
	var ok bool
	err := g.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+g.tables.Member+` WHERE user_id = $1 AND status = 'Y')`, userID).Scan(&ok)
	return ok, err
}

// HasGrade reports whether the member's grade priority is at least the required grade's.
func (g *Guard) HasGrade(ctx context.Context, userID, grade string) (bool, error) {
	if userID == "" || grade == "" {
		return false, nil
	}
	var ok bool
	err := g.pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM `+g.tables.Member+` m
		JOIN `+g.tables.Grade+` ug ON m.grade = ug.grade_code AND ug.use_yn = 'Y'
		WHERE m.user_id = $1 AND m.status = 'Y'
		  AND ug.priority >= (SELECT rg.priority FROM `+g.tables.Grade+` rg WHERE rg.grade_code = $2 AND rg.use_yn = 'Y' LIMIT 1))`,
		userID, grade).Scan(&ok)
	return ok, err
}
