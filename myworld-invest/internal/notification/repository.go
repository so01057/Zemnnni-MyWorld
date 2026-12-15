// Package notification is the morning brief: per-user alert settings with their chosen stocks,
// the Kakao connection, and the e-mail and KakaoTalk sending at each setting's KST time.
//
// Java counterpart: com.zemnnni.invest.domain.notification.
package notification

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Setting is a row of inv_notification_setting. NotifyTime is "HH:mm" in KST.
type Setting struct {
	ID           string
	UserID       string
	Label        *string
	NotifyTime   string
	ActiveYn     string
	EmailYn      string
	EmailAddress *string
	KakaoYn      string
	CreateDt     time.Time
	ModifyDt     *time.Time
}

// WatchStock is a row of inv_watch_stock: one stock chosen for one setting.
type WatchStock struct {
	ID        string
	SettingID string
	StockCode *string
	StockName *string
	Country   *string
	IncludeYn string
	SortOrder *int32
	CreateDt  time.Time
}

// KakaoAuth is a row of inv_user_kakao_auth (one per user). Tokens are stored encrypted.
type KakaoAuth struct {
	ID             string
	UserID         string
	AccessToken    *string
	RefreshToken   *string
	TokenExpiresAt *time.Time
	CreateDt       time.Time
	ModifyDt       *time.Time
}

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Repository is the notification tables.
type Repository struct {
	pool *pgxpool.Pool
	q    querier
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool, q: pool} }

// Tx runs fn in one transaction.
func (r *Repository) Tx(ctx context.Context, fn func(*Repository) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error { return fn(&Repository{pool: r.pool, q: tx}) })
}

const settingColumns = `id, user_id, label, notify_time, active_yn, email_yn, email_address, kakao_yn, create_dt, modify_dt`

func scanSetting(row pgx.CollectableRow) (Setting, error) {
	var s Setting
	err := row.Scan(&s.ID, &s.UserID, &s.Label, &s.NotifyTime, &s.ActiveYn, &s.EmailYn, &s.EmailAddress, &s.KakaoYn, &s.CreateDt, &s.ModifyDt)
	return s, err
}

func (r *Repository) settings(ctx context.Context, where string, args ...any) ([]Setting, error) {
	rows, err := r.q.Query(ctx, `SELECT `+settingColumns+` FROM inv_notification_setting WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanSetting)
}

// SettingsOf is findAllByUserIdOrderByCreateDtAsc.
func (r *Repository) SettingsOf(ctx context.Context, userID string) ([]Setting, error) {
	return r.settings(ctx, `user_id = $1 ORDER BY create_dt ASC`, userID)
}

// ActiveAt is findAllByActiveYnAndNotifyTime("Y", hhmm).
func (r *Repository) ActiveAt(ctx context.Context, hhmm string) ([]Setting, error) {
	return r.settings(ctx, `active_yn = 'Y' AND notify_time = $1`, hhmm)
}

func (r *Repository) FindSetting(ctx context.Context, id string) (*Setting, error) {
	list, err := r.settings(ctx, `id = $1`, id)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func (r *Repository) InsertSetting(ctx context.Context, s Setting) error {
	_, err := r.q.Exec(ctx, `INSERT INTO inv_notification_setting (`+settingColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		s.ID, s.UserID, s.Label, s.NotifyTime, s.ActiveYn, s.EmailYn, s.EmailAddress, s.KakaoYn, s.CreateDt, s.ModifyDt)
	return err
}

func (r *Repository) SaveSetting(ctx context.Context, s Setting) error {
	_, err := r.q.Exec(ctx, `UPDATE inv_notification_setting SET user_id = $2, label = $3, notify_time = $4, active_yn = $5,
		email_yn = $6, email_address = $7, kakao_yn = $8, create_dt = $9, modify_dt = $10 WHERE id = $1`,
		s.ID, s.UserID, s.Label, s.NotifyTime, s.ActiveYn, s.EmailYn, s.EmailAddress, s.KakaoYn, s.CreateDt, s.ModifyDt)
	return err
}

func (r *Repository) DeleteSetting(ctx context.Context, id string) error {
	_, err := r.q.Exec(ctx, `DELETE FROM inv_notification_setting WHERE id = $1`, id)
	return err
}

const watchColumns = `id, setting_id, stock_code, stock_name, country, include_yn, sort_order, create_dt`

func scanWatch(row pgx.CollectableRow) (WatchStock, error) {
	var w WatchStock
	err := row.Scan(&w.ID, &w.SettingID, &w.StockCode, &w.StockName, &w.Country, &w.IncludeYn, &w.SortOrder, &w.CreateDt)
	return w, err
}

func (r *Repository) watches(ctx context.Context, where string, args ...any) ([]WatchStock, error) {
	rows, err := r.q.Query(ctx, `SELECT `+watchColumns+` FROM inv_watch_stock WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanWatch)
}

// WatchList is findAllBySettingIdOrderBySortOrderAscCreateDtAsc.
func (r *Repository) WatchList(ctx context.Context, settingID string) ([]WatchStock, error) {
	return r.watches(ctx, `setting_id = $1 ORDER BY sort_order ASC, create_dt ASC`, settingID)
}

// FindWatchByCode is findBySettingIdAndStockCode; a null code matches rows whose code is null.
func (r *Repository) FindWatchByCode(ctx context.Context, settingID string, code *string) (*WatchStock, error) {
	list, err := r.watches(ctx, `setting_id = $1 AND stock_code IS NOT DISTINCT FROM $2`, settingID, code)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	if len(list) > 1 {
		return nil, errNotUnique
	}
	return &list[0], nil
}

// errNotUnique is IncorrectResultSizeDataAccessException: the pair is not unique in the schema.
var errNotUnique = errors.New("[WatchStockRepository] more than one row for the setting and stock code")

func (r *Repository) FindWatch(ctx context.Context, id string) (*WatchStock, error) {
	list, err := r.watches(ctx, `id = $1`, id)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// UpsertWatch inserts a new row or writes every column of an existing one (JPA merge).
func (r *Repository) UpsertWatch(ctx context.Context, w WatchStock, isNew bool) error {
	if isNew {
		_, err := r.q.Exec(ctx, `INSERT INTO inv_watch_stock (`+watchColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			w.ID, w.SettingID, w.StockCode, w.StockName, w.Country, w.IncludeYn, w.SortOrder, w.CreateDt)
		return err
	}
	_, err := r.q.Exec(ctx, `UPDATE inv_watch_stock SET setting_id = $2, stock_code = $3, stock_name = $4, country = $5,
		include_yn = $6, sort_order = $7, create_dt = $8 WHERE id = $1`,
		w.ID, w.SettingID, w.StockCode, w.StockName, w.Country, w.IncludeYn, w.SortOrder, w.CreateDt)
	return err
}

func (r *Repository) DeleteWatch(ctx context.Context, id string) error {
	_, err := r.q.Exec(ctx, `DELETE FROM inv_watch_stock WHERE id = $1`, id)
	return err
}

func (r *Repository) DeleteWatchesOf(ctx context.Context, settingID string) error {
	_, err := r.q.Exec(ctx, `DELETE FROM inv_watch_stock WHERE setting_id = $1`, settingID)
	return err
}

const kakaoColumns = `id, user_id, kakao_access_token, kakao_refresh_token, kakao_token_expires_at, create_dt, modify_dt`

// KakaoAuthOf is findByUserId.
func (r *Repository) KakaoAuthOf(ctx context.Context, userID string) (*KakaoAuth, error) {
	rows, err := r.q.Query(ctx, `SELECT `+kakaoColumns+` FROM inv_user_kakao_auth WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	a, err := pgx.CollectOneRow(rows, func(row pgx.CollectableRow) (KakaoAuth, error) {
		var a KakaoAuth
		err := row.Scan(&a.ID, &a.UserID, &a.AccessToken, &a.RefreshToken, &a.TokenExpiresAt, &a.CreateDt, &a.ModifyDt)
		return a, err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &a, err
}

// SaveKakaoAuth inserts or rewrites the user's row.
func (r *Repository) SaveKakaoAuth(ctx context.Context, a KakaoAuth) error {
	_, err := r.q.Exec(ctx, `INSERT INTO inv_user_kakao_auth (`+kakaoColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (id) DO UPDATE SET user_id = EXCLUDED.user_id, kakao_access_token = EXCLUDED.kakao_access_token,
		kakao_refresh_token = EXCLUDED.kakao_refresh_token, kakao_token_expires_at = EXCLUDED.kakao_token_expires_at,
		create_dt = EXCLUDED.create_dt, modify_dt = EXCLUDED.modify_dt`,
		a.ID, a.UserID, a.AccessToken, a.RefreshToken, a.TokenExpiresAt, a.CreateDt, a.ModifyDt)
	return err
}

// PutState stores a one-time OAuth state after clearing expired ones. now is the UTC wall
// clock the Java service compared against (its JDBC session ran in UTC).
func (r *Repository) PutState(ctx context.Context, state, userID string, now, expiresAt time.Time) error {
	if _, err := r.q.Exec(ctx, `DELETE FROM inv_kakao_oauth_state WHERE expires_at < $1`, now); err != nil {
		return err
	}
	_, err := r.q.Exec(ctx, `INSERT INTO inv_kakao_oauth_state (state, user_id, expires_at, create_dt) VALUES ($1, $2, $3, $4)`,
		state, userID, expiresAt, now)
	return err
}

// TakeState removes a live state and returns its user, or nil when it is unknown or expired.
func (r *Repository) TakeState(ctx context.Context, state *string, now time.Time) (*string, error) {
	rows, err := r.q.Query(ctx, `DELETE FROM inv_kakao_oauth_state WHERE state = $1 AND expires_at >= $2 RETURNING user_id`, state, now)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	return &ids[0], nil
}
