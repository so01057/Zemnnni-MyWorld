package membership

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// The data layer: SQL in, plain rows out. Times are UTC wall clock in TIMESTAMP columns,
// the same values the Java services wrote (their JVMs ran in UTC).

// Grade is one row of the grade master.
type Grade struct {
	Code     string
	Name     string
	Priority int
	UseYn    string
	Creator  *string
	CreateDt *time.Time
	Modifier *string
	ModifyDt *time.Time
}

// PolicyRow is one row of the policy table, active or not.
type PolicyRow struct {
	ID            string
	PathPattern   string
	HTTPMethod    string
	AccessLevel   string
	RequiredGrade *string
	Description   *string
	UseYn         string
	SortOrder     int
	CreateDt      *time.Time
	ModifyDt      *time.Time
}

func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

func (g *Guard) listGrades(ctx context.Context) ([]Grade, error) {
	rows, err := g.pool.Query(ctx, `SELECT grade_code, grade_name, priority, use_yn, creator, create_dt, modifier, modify_dt
		FROM `+g.tables.Grade+` ORDER BY priority, grade_code`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanGrade)
}

func scanGrade(r pgx.CollectableRow) (Grade, error) {
	var x Grade
	err := r.Scan(&x.Code, &x.Name, &x.Priority, &x.UseYn, &x.Creator, &x.CreateDt, &x.Modifier, &x.ModifyDt)
	return x, err
}

func (g *Guard) findGrade(ctx context.Context, code string) (*Grade, error) {
	rows, err := g.pool.Query(ctx, `SELECT grade_code, grade_name, priority, use_yn, creator, create_dt, modifier, modify_dt
		FROM `+g.tables.Grade+` WHERE grade_code = $1`, code)
	if err != nil {
		return nil, err
	}
	x, err := pgx.CollectOneRow(rows, scanGrade)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &x, err
}

func (g *Guard) insertGrade(ctx context.Context, x Grade) error {
	_, err := g.pool.Exec(ctx, `INSERT INTO `+g.tables.Grade+` (grade_code, grade_name, priority, use_yn, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, x.Code, x.Name, x.Priority, x.UseYn, x.Creator, x.CreateDt, x.Modifier, x.ModifyDt)
	return err
}

func (g *Guard) updateGrade(ctx context.Context, x Grade) error {
	_, err := g.pool.Exec(ctx, `UPDATE `+g.tables.Grade+` SET grade_name = $2, priority = $3, use_yn = $4, modifier = $5, modify_dt = $6
		WHERE grade_code = $1`, x.Code, x.Name, x.Priority, x.UseYn, x.Modifier, x.ModifyDt)
	return err
}

// gradeUse counts the members and policies that still use a grade.
func (g *Guard) gradeUse(ctx context.Context, code string) (members, policies int64, err error) {
	err = g.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM `+g.tables.Member+` WHERE grade = $1),
		(SELECT count(*) FROM `+g.tables.Policy+` WHERE required_grade = $1)`, code).Scan(&members, &policies)
	return members, policies, err
}

func (g *Guard) deleteGrade(ctx context.Context, code string) error {
	_, err := g.pool.Exec(ctx, `DELETE FROM `+g.tables.Grade+` WHERE grade_code = $1`, code)
	return err
}

const policyColumns = `policy_id, path_pattern, http_method, access_level, required_grade, description, use_yn, sort_order, create_dt, modify_dt`

func scanPolicy(r pgx.CollectableRow) (PolicyRow, error) {
	var x PolicyRow
	err := r.Scan(&x.ID, &x.PathPattern, &x.HTTPMethod, &x.AccessLevel, &x.RequiredGrade, &x.Description, &x.UseYn, &x.SortOrder, &x.CreateDt, &x.ModifyDt)
	return x, err
}

func (g *Guard) listPolicies(ctx context.Context) ([]PolicyRow, error) {
	rows, err := g.pool.Query(ctx, `SELECT `+policyColumns+` FROM `+g.tables.Policy+` ORDER BY sort_order, policy_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanPolicy)
}

func (g *Guard) findPolicy(ctx context.Context, id string) (*PolicyRow, error) {
	rows, err := g.pool.Query(ctx, `SELECT `+policyColumns+` FROM `+g.tables.Policy+` WHERE policy_id = $1`, id)
	if err != nil {
		return nil, err
	}
	x, err := pgx.CollectOneRow(rows, scanPolicy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &x, err
}

func (g *Guard) insertPolicy(ctx context.Context, x PolicyRow, user string) error {
	_, err := g.pool.Exec(ctx, `INSERT INTO `+g.tables.Policy+` (policy_id, path_pattern, http_method, access_level, required_grade,
		description, use_yn, sort_order, creator, create_dt, modifier, modify_dt) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $9, $11)`,
		x.ID, x.PathPattern, x.HTTPMethod, x.AccessLevel, x.RequiredGrade, x.Description, x.UseYn, x.SortOrder, user, x.CreateDt, x.ModifyDt)
	return err
}

func (g *Guard) updatePolicy(ctx context.Context, x PolicyRow, user string) error {
	_, err := g.pool.Exec(ctx, `UPDATE `+g.tables.Policy+` SET path_pattern = $2, http_method = $3, access_level = $4, required_grade = $5,
		description = $6, use_yn = $7, sort_order = $8, modifier = $9, modify_dt = $10 WHERE policy_id = $1`,
		x.ID, x.PathPattern, x.HTTPMethod, x.AccessLevel, x.RequiredGrade, x.Description, x.UseYn, x.SortOrder, user, x.ModifyDt)
	return err
}

func (g *Guard) deletePolicy(ctx context.Context, id string) (int64, error) {
	tag, err := g.pool.Exec(ctx, `DELETE FROM `+g.tables.Policy+` WHERE policy_id = $1`, id)
	return tag.RowsAffected(), err
}

// memberStatus returns the member's status ('Y' or 'N'), or "" when there is no row.
func (g *Guard) memberStatus(ctx context.Context, userID string) (string, error) {
	var s string
	err := g.pool.QueryRow(ctx, `SELECT status FROM `+g.tables.Member+` WHERE user_id = $1`, userID).Scan(&s)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return s, err
}

func (g *Guard) insertMember(ctx context.Context, userID string, at time.Time) error {
	_, err := g.pool.Exec(ctx, `INSERT INTO `+g.tables.Member+` (user_id, status, grade, creator, join_dt, modifier, modify_dt)
		VALUES ($1, 'Y', $2, $1, $3, $1, $3)`, userID, DefaultGrade, at)
	return err
}

func (g *Guard) setMemberStatus(ctx context.Context, userID, status string, at time.Time) error {
	_, err := g.pool.Exec(ctx, `UPDATE `+g.tables.Member+` SET status = $2, modifier = $1, modify_dt = $3 WHERE user_id = $1`, userID, status, at)
	return err
}
