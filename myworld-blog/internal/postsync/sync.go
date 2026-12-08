// Package postsync copies blog/posts and blog.config.json into the database at startup.
// It is idempotent: running it twice with the same files changes nothing the second time.
package postsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/content"
)

const actor = "blog-sync"

// Result counts what one run changed, for the startup log.
type Result struct {
	Inserted, Updated, Unchanged, Deactivated int
}

// Run writes the code tables first (posts reference them), then every post, then turns
// off posts whose folder is gone. Everything happens in one transaction.
func Run(ctx context.Context, pool *pgxpool.Pool, cfg content.Config, posts []content.Post) (Result, error) {
	var res Result
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := upsertCodes(ctx, tx, cfg); err != nil {
			return err
		}
		slugs := make([]string, 0, len(posts))
		for _, p := range posts {
			state, err := upsertPost(ctx, tx, p)
			if err != nil {
				return fmt.Errorf("post %s: %w", p.Slug, err)
			}
			switch state {
			case inserted:
				res.Inserted++
			case updated:
				res.Updated++
			default:
				res.Unchanged++
			}
			slugs = append(slugs, p.Slug)
		}
		tag, err := tx.Exec(ctx, `
			UPDATE bl_post SET use_yn = 'N', modifier = $2, modify_dt = now()
			 WHERE use_yn = 'Y' AND NOT (slug = ANY($1))`, slugs, actor)
		if err != nil {
			return err
		}
		res.Deactivated = int(tag.RowsAffected())
		return nil
	})
	if err == nil {
		slog.InfoContext(ctx, "[Sync] posts synced", "inserted", res.Inserted, "updated", res.Updated,
			"unchanged", res.Unchanged, "deactivated", res.Deactivated)
	}
	return res, err
}

func upsertCodes(ctx context.Context, tx pgx.Tx, cfg content.Config) error {
	for _, c := range cfg.Categories {
		if _, err := tx.Exec(ctx, `
			INSERT INTO bl_category (category_code, name, sort_order, use_yn, creator, create_dt)
			VALUES ($1, $2, $3, 'Y', $4, now())
			ON CONFLICT (category_code) DO UPDATE
			   SET name = EXCLUDED.name, sort_order = EXCLUDED.sort_order, use_yn = 'Y',
			       modifier = $4, modify_dt = now()
			 WHERE (bl_category.name, bl_category.sort_order, bl_category.use_yn)
			       IS DISTINCT FROM (EXCLUDED.name, EXCLUDED.sort_order, 'Y')`,
			c.Code, c.Name, c.SortOrder, actor); err != nil {
			return fmt.Errorf("category %s: %w", c.Code, err)
		}
	}
	for _, s := range cfg.Series {
		if _, err := tx.Exec(ctx, `
			INSERT INTO bl_series (series_code, title, description, use_yn, creator, create_dt)
			VALUES ($1, $2, $3, 'Y', $4, now())
			ON CONFLICT (series_code) DO UPDATE
			   SET title = EXCLUDED.title, description = EXCLUDED.description, use_yn = 'Y',
			       modifier = $4, modify_dt = now()
			 WHERE (bl_series.title, bl_series.description, bl_series.use_yn)
			       IS DISTINCT FROM (EXCLUDED.title, EXCLUDED.description, 'Y')`,
			s.Code, s.Title, s.Description, actor); err != nil {
			return fmt.Errorf("series %s: %w", s.Code, err)
		}
	}
	return nil
}

type state int

const (
	unchanged state = iota
	inserted
	updated
)

func upsertPost(ctx context.Context, tx pgx.Tx, p content.Post) (state, error) {
	var postID, hash, useYN string
	err := tx.QueryRow(ctx, `SELECT post_id, body_hash, use_yn FROM bl_post WHERE slug = $1`, p.Slug).
		Scan(&postID, &hash, &useYN)
	st := updated
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		postID, st = ids.NewULID(), inserted
		_, err = tx.Exec(ctx, `
			INSERT INTO bl_post (post_id, slug, title, summary, body_source, body_plain, body_hash,
			       source_dir, category_code, series_code, series_order, pr_number, reading_minutes,
			       publish_date, use_yn, creator, create_dt)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, 'Y', $15, now())`,
			postID, p.Slug, p.Title, nullable(p.Summary), p.BodySource, p.BodyPlain, p.BodyHash,
			p.Dir, p.Category, nullable(p.Series), nullableInt(p.SeriesOrder), nullableInt(p.PRNumber),
			p.ReadingMinutes, p.PublishDate, actor)
	case err != nil:
		return unchanged, err
	case hash == p.BodyHash && useYN == ids.Yes:
		return unchanged, nil
	default:
		_, err = tx.Exec(ctx, `
			UPDATE bl_post SET title = $2, summary = $3, body_source = $4, body_plain = $5,
			       body_hash = $6, source_dir = $7, category_code = $8, series_code = $9,
			       series_order = $10, pr_number = $11, reading_minutes = $12, publish_date = $13,
			       use_yn = 'Y', modifier = $14, modify_dt = now()
			 WHERE post_id = $1`,
			postID, p.Title, nullable(p.Summary), p.BodySource, p.BodyPlain, p.BodyHash, p.Dir,
			p.Category, nullable(p.Series), nullableInt(p.SeriesOrder), nullableInt(p.PRNumber),
			p.ReadingMinutes, p.PublishDate, actor)
	}
	if err != nil {
		return unchanged, err
	}
	return st, replaceTags(ctx, tx, postID, p.Tags)
}

func replaceTags(ctx context.Context, tx pgx.Tx, postID string, tags []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM bl_post_tag WHERE post_id = $1`, postID); err != nil {
		return err
	}
	for _, name := range tags {
		var tagID string
		err := tx.QueryRow(ctx, `
			INSERT INTO bl_tag (tag_id, name, creator, create_dt) VALUES ($1, $2, $3, now())
			ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
			RETURNING tag_id`, ids.NewULID(), name, actor).Scan(&tagID)
		if err != nil {
			return fmt.Errorf("tag %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO bl_post_tag (post_id, tag_id) VALUES ($1, $2)`, postID, tagID); err != nil {
			return err
		}
	}
	return nil
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nullableInt(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}
