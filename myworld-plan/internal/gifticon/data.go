package gifticon

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/* The data layer: SQL only, no rules. */

const columns = `id, calendar_id, uploader_id, title, expire_date, content_type, byte_size, width, height, image_version, used_yn, used_by, used_dt, create_dt`

func scan(r pgx.CollectableRow) (Gifticon, error) {
	var g Gifticon
	err := r.Scan(&g.ID, &g.CalendarID, &g.UploaderID, &g.Title, &g.ExpireDate, &g.ContentType, &g.ByteSize, &g.Width, &g.Height,
		&g.ImageVersion, &g.UsedYn, &g.UsedBy, &g.UsedDt, &g.CreateDt)
	return g, err
}

/* lockBox serializes changes to one calendar's gifticons until the transaction ends, so the unused limit holds and a gifticon is marked used once. */
func lockBox(ctx context.Context, db platform.DB, calendarID string) error {
	_, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "pl_gifticons:"+calendarID)
	return err
}

/* find returns the gifticon of that calendar, PLAN051 when there is none. */
func find(ctx context.Context, db platform.DB, calendarID, id string) (Gifticon, error) {
	if id == "" {
		return Gifticon{}, planerr.New(planerr.GifticonNotFound)
	}
	rows, err := db.Query(ctx, `SELECT `+columns+` FROM pl_gifticons WHERE id = $1 AND calendar_id = $2`, id, calendarID)
	if err != nil {
		return Gifticon{}, err
	}
	g, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return Gifticon{}, planerr.New(planerr.GifticonNotFound)
	}
	return g, err
}

/* findUploaded returns the gifticon the user stored in the calendar with that upload key, nil when there is none. */
func findUploaded(ctx context.Context, db platform.DB, calendarID, uploaderID string, uploadKey *string) (*Gifticon, error) {
	if uploadKey == nil {
		return nil, nil
	}
	rows, err := query(ctx, db, `calendar_id = $1 AND uploader_id = $2 AND upload_key = $3`, calendarID, uploaderID, *uploadKey)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func countUnused(ctx context.Context, db platform.DB, calendarID string) (int64, error) {
	return platform.Count(ctx, db, `SELECT count(*) FROM pl_gifticons WHERE calendar_id = $1 AND used_yn = 'N'`, calendarID)
}

/* unusedRows reads the unused gifticons after the cursor: nearest expiry first, no expiry last. */
func unusedRows(ctx context.Context, db platform.DB, calendarID string, after *Cursor, limit int) ([]Gifticon, error) {
	where, args := ``, []any{calendarID, limit}
	switch {
	case after == nil:
	case after.ExpireDate == nil:
		where = ` AND expire_date IS NULL AND id > $3`
		args = append(args, after.ID)
	default:
		where = ` AND (expire_date IS NULL OR (expire_date, id) > ($3::date, $4))`
		args = append(args, *after.ExpireDate, after.ID)
	}
	return query(ctx, db, `calendar_id = $1 AND used_yn = 'N'`+where+` ORDER BY expire_date ASC NULLS LAST, id ASC LIMIT $2`, args...)
}

/* usedRows reads the used gifticons after the cursor, the latest used first. */
func usedRows(ctx context.Context, db platform.DB, calendarID string, after *Cursor, limit int) ([]Gifticon, error) {
	where, args := ``, []any{calendarID, limit}
	if after != nil {
		where = ` AND (used_dt, id) < ($3::timestamp, $4)`
		args = append(args, after.UsedDt, after.ID)
	}
	return query(ctx, db, `calendar_id = $1 AND used_yn = 'Y'`+where+` ORDER BY used_dt DESC, id DESC LIMIT $2`, args...)
}

func query(ctx context.Context, db platform.DB, where string, args ...any) ([]Gifticon, error) {
	rows, err := db.Query(ctx, `SELECT `+columns+` FROM pl_gifticons WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scan)
}

func insert(ctx context.Context, db platform.DB, g Gifticon, uploadKey *string, actor string) error {
	_, err := db.Exec(ctx, `INSERT INTO pl_gifticons (`+columns+`, creator, modifier, modify_dt, upload_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $15, $14, $16)`,
		g.ID, g.CalendarID, g.UploaderID, g.Title, g.ExpireDate, g.ContentType, g.ByteSize, g.Width, g.Height, g.ImageVersion,
		g.UsedYn, g.UsedBy, g.UsedDt, g.CreateDt, actor, uploadKey)
	return err
}

/* update writes what a member can change: the title, the expiry and the used mark. */
func update(ctx context.Context, db platform.DB, g Gifticon, actor string, now time.Time) error {
	_, err := db.Exec(ctx, `UPDATE pl_gifticons SET title = $2, expire_date = $3, used_yn = $4, used_by = $5, used_dt = $6,
		modifier = $7, modify_dt = $8 WHERE id = $1`, g.ID, g.Title, g.ExpireDate, g.UsedYn, g.UsedBy, g.UsedDt, actor, now)
	return err
}

func remove(ctx context.Context, db platform.DB, id string) error {
	_, err := db.Exec(ctx, `DELETE FROM pl_gifticons WHERE id = $1`, id)
	return err
}
