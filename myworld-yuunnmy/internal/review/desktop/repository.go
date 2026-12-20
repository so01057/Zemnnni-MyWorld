package desktop

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

/* now is Korea's wall clock, how the service stores times. */
func now() time.Time { return time.Now().In(post.KST) }

// Repository is the data layer of yu_review_desktop_release.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const columns = `release_id, version, file_name, object_key, byte_size, sha256, note, active_yn, create_dt, modify_dt`

func scan(row pgx.Row) (Release, error) {
	var r Release
	err := row.Scan(&r.ReleaseID, &r.Version, &r.FileName, &r.ObjectKey, &r.ByteSize, &r.SHA256, &r.Note, &r.ActiveYn,
		&r.CreatedAt, &r.ModifiedAt)
	if err != nil {
		return r, err
	}
	r.CreatedAt = *post.InKST(&r.CreatedAt)
	r.ModifiedAt = *post.InKST(&r.ModifiedAt)
	return r, nil
}

func (r *Repository) one(ctx context.Context, where string, args ...any) (*Release, error) {
	rel, err := scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM yu_review_desktop_release WHERE `+where, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rel, nil
}

// List is every release, newest first.
func (r *Repository) List(ctx context.Context) ([]Release, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM yu_review_desktop_release ORDER BY create_dt DESC, release_id DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Release, error) { return scan(row) })
}

// Active is the active release, or nil.
func (r *Repository) Active(ctx context.Context) (*Release, error) {
	return r.one(ctx, `active_yn = 'Y'`)
}

// Get is one release, or nil.
func (r *Repository) Get(ctx context.Context, id string) (*Release, error) {
	return r.one(ctx, `release_id = $1`, id)
}

// VersionExists tells whether version is registered.
func (r *Repository) VersionExists(ctx context.Context, version string) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM yu_review_desktop_release WHERE version = $1)`, version).Scan(&ok)
	return ok, err
}

func (r *Repository) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

/* lock serializes the changes of the releases' active flags and their removal. */
func lock(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('yu_review_desktop_release_active'))`)
	return err
}

/* lockActive takes the lock and turns every release off, so two changes never both turn one on. */
func lockActive(ctx context.Context, tx pgx.Tx, actor string, at time.Time) error {
	if err := lock(ctx, tx); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE yu_review_desktop_release SET active_yn = 'N', modifier = $1, modify_dt = $2 WHERE active_yn = 'Y'`,
		actor, at)
	return err
}

// Register adds rel as the active release and turns the others off. A taken version or key is errDuplicate.
func (r *Repository) Register(ctx context.Context, rel Release, actor string) error {
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		at := now()
		if err := lockActive(ctx, tx, actor, at); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO yu_review_desktop_release (release_id, version, file_name, object_key, byte_size, sha256, note,
				active_yn, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'Y', $8, $9, $8, $9)`,
			rel.ReleaseID, rel.Version, rel.FileName, rel.ObjectKey, rel.ByteSize, rel.SHA256, rel.Note, actor, at)
		return err
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return errDuplicate
	}
	return err
}

// Activate turns release id on and the others off. It reports false for an unknown id.
func (r *Repository) Activate(ctx context.Context, id, actor string) (bool, error) {
	found := false
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		at := now()
		if err := lockActive(ctx, tx, actor, at); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE yu_review_desktop_release SET active_yn = 'Y', modifier = $2, modify_dt = $3 WHERE release_id = $1`,
			id, actor, at)
		if err != nil {
			return err
		}
		found = tag.RowsAffected() == 1
		if !found {
			return pgx.ErrNoRows
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return found, err
}

// Deactivate turns release id off, leaving no release on when it was the active one. It reports false for an unknown id.
func (r *Repository) Deactivate(ctx context.Context, id, actor string) (bool, error) {
	found := false
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE yu_review_desktop_release SET active_yn = 'N', modifier = $2, modify_dt = $3 WHERE release_id = $1`,
			id, actor, now())
		found = tag.RowsAffected() == 1
		return err
	})
	return found, err
}

/*
Delete removes release id when it is off, calling removeFiles before the commit, so a failure to
remove the files keeps the row. It gives the release removed, nil for an unknown id, and
errActive, removing nothing, for the active one.
*/
func (r *Repository) Delete(ctx context.Context, id string, removeFiles func(Release) error) (*Release, error) {
	var gone *Release
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx); err != nil {
			return err
		}
		rel, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM yu_review_desktop_release WHERE release_id = $1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if rel.ActiveYn == "Y" {
			return errActive
		}
		if _, err := tx.Exec(ctx, `DELETE FROM yu_review_desktop_release WHERE release_id = $1`, id); err != nil {
			return err
		}
		if err := removeFiles(rel); err != nil {
			return err
		}
		gone = &rel
		return nil
	})
	if err != nil {
		return nil, err
	}
	return gone, nil
}
