package concepts

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

/* now is Korea's wall clock, how the service stores times. */
func now() time.Time { return time.Now().In(post.KST) }

// Repository is the data layer of yu_review_concept.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const columns = `concept_id, origin_id, version, name, description, writer_prompt, editor_prompt, status, sort_order, create_dt, modify_dt`

func scan(row pgx.Row) (Concept, error) {
	var c Concept
	err := row.Scan(&c.ConceptID, &c.OriginID, &c.Version, &c.Name, &c.Description, &c.WriterPrompt, &c.EditorPrompt, &c.Status,
		&c.SortOrder, &c.CreatedAt, &c.ModifiedAt)
	if err != nil {
		return c, err
	}
	c.CreatedAt = *post.InKST(&c.CreatedAt)
	c.ModifiedAt = *post.InKST(&c.ModifiedAt)
	return c, nil
}

// List gives the live concepts in their order, and with activeOnly false every archived version after them, newest first.
func (r *Repository) List(ctx context.Context, activeOnly bool) ([]Concept, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM yu_review_concept WHERE (NOT $1 OR status = 'ACTIVE')
		ORDER BY CASE WHEN status = 'ACTIVE' THEN 0 ELSE 1 END, sort_order, origin_id, version DESC`, activeOnly)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Concept, error) { return scan(row) })
}

// Get is one version, or nil.
func (r *Repository) Get(ctx context.Context, id string) (*Concept, error) {
	c, err := scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM yu_review_concept WHERE concept_id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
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

/* lockOrder serializes everything that changes the order or the live set. */
func lockOrder(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('yu_review_concept_order'))`)
	return err
}

func insert(ctx context.Context, tx pgx.Tx, c Concept, actor string) error {
	at := now()
	_, err := tx.Exec(ctx, `INSERT INTO yu_review_concept (concept_id, origin_id, version, name, description, writer_prompt, editor_prompt,
			status, sort_order, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $10, $11)`,
		c.ConceptID, c.OriginID, c.Version, c.Name, c.Description, c.WriterPrompt, c.EditorPrompt, c.Status, c.SortOrder, actor, at)
	return err
}

// Create adds version 1 after the last live concept.
func (r *Repository) Create(ctx context.Context, c Concept, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockOrder(ctx, tx); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(sort_order), 0) + 1 FROM yu_review_concept WHERE status = 'ACTIVE'`).
			Scan(&c.SortOrder); err != nil {
			return err
		}
		return insert(ctx, tx, c, actor)
	})
}

/*
Revise archives the live version id and adds next as the following version of the same concept
in the same place of the order, in one step. An id that is not a live version is errNotActive.
*/
func (r *Repository) Revise(ctx context.Context, id string, next Concept, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockOrder(ctx, tx); err != nil {
			return err
		}
		var cur Concept
		err := tx.QueryRow(ctx, `SELECT origin_id, version, sort_order FROM yu_review_concept WHERE concept_id = $1 AND status = 'ACTIVE'
			FOR UPDATE`, id).Scan(&cur.OriginID, &cur.Version, &cur.SortOrder)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotActive
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE yu_review_concept SET status = 'ARCHIVED', modifier = $2, modify_dt = $3 WHERE concept_id = $1`,
			id, actor, now()); err != nil {
			return err
		}
		next.OriginID, next.SortOrder = cur.OriginID, cur.SortOrder
		if err := tx.QueryRow(ctx, `SELECT max(version) + 1 FROM yu_review_concept WHERE origin_id = $1`, cur.OriginID).
			Scan(&next.Version); err != nil {
			return err
		}
		return insert(ctx, tx, next, actor)
	})
}

// Archive takes a live version out of use. Anything else is errNotActive.
func (r *Repository) Archive(ctx context.Context, id, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockOrder(ctx, tx); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE yu_review_concept SET status = 'ARCHIVED', modifier = $2, modify_dt = $3
			WHERE concept_id = $1 AND status = 'ACTIVE'`, id, actor, now())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotActive
		}
		return nil
	})
}

// Reorder numbers the live concepts 1..n in the order of ids, which must hold each of them once.
func (r *Repository) Reorder(ctx context.Context, ids []string, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockOrder(ctx, tx); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT concept_id FROM yu_review_concept WHERE status = 'ACTIVE'`)
		if err != nil {
			return err
		}
		live, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if !sameSet(live, ids) {
			return ErrBadOrder
		}
		at := now()
		for i, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE yu_review_concept SET sort_order = $2, modifier = $3, modify_dt = $4 WHERE concept_id = $1`,
				id, i+1, actor, at); err != nil {
				return err
			}
		}
		return nil
	})
}

/* sameSet reports whether order names every id of live exactly once. */
func sameSet(live, order []string) bool {
	if len(live) != len(order) {
		return false
	}
	have := map[string]bool{}
	for _, id := range live {
		have[id] = true
	}
	for _, id := range order {
		if !have[id] {
			return false
		}
		delete(have, id)
	}
	return true
}
