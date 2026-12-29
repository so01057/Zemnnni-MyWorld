package dayphoto

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/* The data layer: SQL only, no rules. */

const photoColumns = `id, calendar_id, photo_date, uploader_id, content_type, byte_size, width, height, image_version, cover_yn, create_dt,
	image_folder, image_folder_version`

func scanPhoto(r pgx.CollectableRow) (Photo, error) {
	var p Photo
	err := r.Scan(&p.ID, &p.CalendarID, &p.Date, &p.UploaderID, &p.ContentType, &p.ByteSize, &p.Width, &p.Height, &p.ImageVersion, &p.CoverYn, &p.CreateDt,
		&p.ImageFolder, &p.ImageFolderVersion)
	return p, err
}

/* lockDay serializes changes to one calendar date until the transaction ends, so two first uploads cannot both become the cover. */
func lockDay(ctx context.Context, db platform.DB, calendarID string, date time.Time) error {
	_, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "pl_day_photos:"+calendarID+":"+jtime.FormatDate(date))
	return err
}

func loadDay(ctx context.Context, db platform.DB, calendarID string, date time.Time) (Day, error) {
	rows, err := db.Query(ctx, `SELECT `+photoColumns+` FROM pl_day_photos WHERE calendar_id = $1 AND photo_date = $2
		ORDER BY create_dt ASC, id ASC`, calendarID, date)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanPhoto)
}

/* findPhoto returns the photo of that calendar, PLAN045 when there is none. */
func findPhoto(ctx context.Context, db platform.DB, calendarID, photoID string) (Photo, error) {
	if photoID == "" {
		return Photo{}, planerr.New(planerr.DayPhotoNotFound)
	}
	rows, err := db.Query(ctx, `SELECT `+photoColumns+` FROM pl_day_photos WHERE id = $1 AND calendar_id = $2`, photoID, calendarID)
	if err != nil {
		return Photo{}, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, scanPhoto)
	if errors.Is(err, pgx.ErrNoRows) {
		return Photo{}, planerr.New(planerr.DayPhotoNotFound)
	}
	return p, err
}

/* findUploaded returns the photo the user stored in the calendar with that upload key, nil when there is none. */
func findUploaded(ctx context.Context, db platform.DB, calendarID, uploaderID string, uploadKey *string) (*Photo, error) {
	if uploadKey == nil {
		return nil, nil
	}
	rows, err := db.Query(ctx, `SELECT `+photoColumns+` FROM pl_day_photos WHERE calendar_id = $1 AND uploader_id = $2 AND upload_key = $3`,
		calendarID, uploaderID, *uploadKey)
	if err != nil {
		return nil, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, scanPhoto)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

/*
 * insertPhoto adds the photo and reports whether it did: false when the user's upload key is taken
 * in this calendar. While another transaction is storing the same key it waits for that one to end.
 * Only the key's index is skipped over; a second cover is still an error.
 */
func insertPhoto(ctx context.Context, db platform.DB, p Photo, uploadKey *string, actor string) (bool, error) {
	n, err := platform.Affected(ctx, db, `INSERT INTO pl_day_photos (`+photoColumns+`, creator, modifier, modify_dt, upload_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14, $11, $15)
		ON CONFLICT (calendar_id, uploader_id, upload_key) WHERE upload_key IS NOT NULL DO NOTHING`,
		p.ID, p.CalendarID, p.Date, p.UploaderID, p.ContentType, p.ByteSize, p.Width, p.Height, p.ImageVersion, p.CoverYn, p.CreateDt,
		p.ImageFolder, p.ImageFolderVersion, actor, uploadKey)
	return n > 0, err
}

func updateImage(ctx context.Context, db platform.DB, p Photo, actor string, now time.Time) error {
	_, err := db.Exec(ctx, `UPDATE pl_day_photos SET content_type = $2, byte_size = $3, width = $4, height = $5, image_version = $6,
		image_folder = $7, image_folder_version = $8, modifier = $9, modify_dt = $10 WHERE id = $1`,
		p.ID, p.ContentType, p.ByteSize, p.Width, p.Height, p.ImageVersion, p.ImageFolder, p.ImageFolderVersion, actor, now)
	return err
}

/* moveCover clears the date's cover first, so the one-cover unique index never sees two. */
func moveCover(ctx context.Context, db platform.DB, calendarID string, date time.Time, photoID, actor string, now time.Time) error {
	if _, err := db.Exec(ctx, `UPDATE pl_day_photos SET cover_yn = 'N', modifier = $3, modify_dt = $4
		WHERE calendar_id = $1 AND photo_date = $2 AND cover_yn = 'Y'`, calendarID, date, actor, now); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE pl_day_photos SET cover_yn = 'Y', modifier = $2, modify_dt = $3 WHERE id = $1`, photoID, actor, now)
	return err
}

func deletePhotos(ctx context.Context, db platform.DB, photoIDs []string) error {
	_, err := db.Exec(ctx, `DELETE FROM pl_day_photos WHERE id = ANY($1)`, photoIDs)
	return err
}

/* photoDates is the dates the photos are on, oldest first; IDs of other calendars are ignored. */
func photoDates(ctx context.Context, db platform.DB, calendarID string, photoIDs []string) ([]time.Time, error) {
	rows, err := db.Query(ctx, `SELECT DISTINCT photo_date FROM pl_day_photos WHERE calendar_id = $1 AND id = ANY($2)
		ORDER BY photo_date`, calendarID, photoIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[time.Time])
}

/*
 * albumRows reads the calendar's photos after the cursor in album order. Reading
 * idx_pl_day_photos_calendar_id_photo_date backwards gives this order, so there is no
 * separate descending index.
 */
func albumRows(ctx context.Context, db platform.DB, calendarID string, after *Cursor, limit int) ([]Photo, error) {
	where, args := `calendar_id = $1`, []any{calendarID, limit}
	if after != nil {
		where += ` AND (photo_date, create_dt, id) < ($3::date, $4::timestamp, $5)`
		args = append(args, after.Date, after.CreateDt, after.ID)
	}
	rows, err := db.Query(ctx, `SELECT `+photoColumns+` FROM pl_day_photos WHERE `+where+`
		ORDER BY photo_date DESC, create_dt DESC, id DESC LIMIT $2`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanPhoto)
}

func monthCounts(ctx context.Context, db platform.DB, calendarID string) ([]MonthCount, error) {
	rows, err := db.Query(ctx, `SELECT to_char(photo_date, 'YYYY-MM') AS month, count(*) FROM pl_day_photos
		WHERE calendar_id = $1 GROUP BY month ORDER BY month DESC`, calendarID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MonthCount])
}

func insertLog(ctx context.Context, db platform.DB, p Photo, action, actor string, now time.Time) error {
	_, err := db.Exec(ctx, `INSERT INTO pl_day_photo_logs (id, calendar_id, photo_date, photo_id, action_code, actor_id, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $6, $7, $6, $7)`, newID(), p.CalendarID, p.Date, p.ID, action, actor, now)
	return err
}

/* covers is one row per date in the range that has photos: the count and the cover. */
func covers(ctx context.Context, db platform.DB, calendarID string, from, to time.Time) ([]CoverResponse, error) {
	rows, err := db.Query(ctx, `SELECT p.photo_date, count(*), max(CASE WHEN p.cover_yn = 'Y' THEN p.id END),
			max(CASE WHEN p.cover_yn = 'Y' THEN p.image_version END)
		FROM pl_day_photos p WHERE p.calendar_id = $1 AND p.photo_date BETWEEN $2 AND $3
		GROUP BY p.photo_date ORDER BY p.photo_date`, calendarID, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (CoverResponse, error) {
		var date time.Time
		var count int
		var coverID *string
		var version *int
		if err := r.Scan(&date, &count, &coverID, &version); err != nil {
			return CoverResponse{}, err
		}
		return coverOf(calendarID, date, count, coverID, version), nil
	})
}

/* logs is the date's history, newest first, with each action's name from the code table. */
func logs(ctx context.Context, db platform.DB, calendarID string, date time.Time, limit int) ([]LogResponse, error) {
	rows, err := db.Query(ctx, `SELECT l.id, l.photo_id, l.action_code, a.action_name, l.actor_id, l.create_dt
		FROM pl_day_photo_logs l JOIN pl_day_photo_actions a ON a.action_code = l.action_code
		WHERE l.calendar_id = $1 AND l.photo_date = $2 ORDER BY l.create_dt DESC, l.id DESC LIMIT $3`, calendarID, date, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (LogResponse, error) {
		var x LogResponse
		var created time.Time
		err := r.Scan(&x.ID, &x.PhotoID, &x.Action, &x.ActionName, &x.ActorID, &created)
		x.CreateDt = jtime.DateTimePtr(&created)
		return x, err
	})
}
