package app

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/*
TestIntegrationDraftCoverByMigration migrates to 00025 with a made-up draft that has a cover and one
that has none, checks that 00026 makes the first the owner's and leaves the second NULL, that only
AUTO and OWNER fit, that down drops the column and keeps the cover, and that up runs again.
*/
func TestIntegrationDraftCoverByMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_cover_by")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 25); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ('r', 'u', '지어낸')`,
		`INSERT INTO yu_review_photo (photo_id, review_id, sort_order, object_key, original_name, content_type, file_size)
			VALUES ('p', 'r', 1, 'reviews/r/p', 'a.jpg', 'image/jpeg', 1)`,
		`INSERT INTO yu_review_draft (draft_id, review_id, version, title, blocks, editor_report, style_guide_version, cover_photo_id)
			VALUES ('with', 'r', 1, '지어낸', '[]', '{}', 1, 'p'), ('without', 'r', 2, '지어낸', '[]', '{}', 1, NULL)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 26); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		var with, without *string
		if err := pool.QueryRow(ctx, `SELECT (SELECT cover_by FROM yu_review_draft WHERE draft_id = 'with'),
			(SELECT cover_by FROM yu_review_draft WHERE draft_id = 'without')`).Scan(&with, &without); err != nil {
			t.Fatal(err)
		}
		if with == nil || *with != reviews.CoverOwner || without != nil {
			t.Fatalf("up %d: cover_by = %v, %v; want OWNER and NULL", round, with, without)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review_draft SET cover_by = 'APP' WHERE draft_id = 'with'`); err == nil {
			t.Fatalf("up %d: only AUTO and OWNER fit", round)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review_draft SET cover_by = 'AUTO' WHERE draft_id = 'with'`); err != nil {
			t.Fatalf("up %d: AUTO fits: %v", round, err)
		}
		if _, err := p.DownTo(ctx, 25); err != nil {
			t.Fatalf("00026 must go down cleanly: %v", err)
		}
		var columns, covers int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM information_schema.columns
				WHERE table_name = 'yu_review_draft' AND column_name = 'cover_by'),
			(SELECT count(*) FROM yu_review_draft WHERE cover_photo_id = 'p')`).Scan(&columns, &covers); err != nil || columns != 0 || covers != 1 {
			t.Fatalf("down %d: columns %d, covers %d, %v", round, columns, covers, err)
		}
	}
}

/*
TestIntegrationDraftCoverByIsStored keeps who decided the cover through a real Postgres: saved, read
in the list and alone, updated, and cleared with the cover when its photo or the version is deleted.
*/
func TestIntegrationDraftCoverByIsStored(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_cover_by_repo")
	if _, err := Prepare(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := reviews.NewRepository(pool)
	const id, photo = "01JTESTREVIEWCOVERBY000001", "01JTESTREVIEWCOVERBY000002"
	if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: id, OwnerUserID: "user-test", Status: reviews.StatusUploaded,
		StoreName: "지어낸 가게", SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review_photo (photo_id, review_id, sort_order, object_key, original_name, content_type, file_size)
		VALUES ($1, $2, 1, $3, 'a.jpg', 'image/jpeg', 1)`, photo, id, "reviews/"+id+"/"+photo); err != nil {
		t.Fatal(err)
	}
	doc := []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 본문</p>"}}
	draft := func(cover, by *string) reviews.Draft {
		return reviews.Draft{ReviewID: id, Version: 1, Title: "지어낸 초안", Blocks: doc, Report: &compose.Report{}, CoverPhotoID: cover, CoverBy: by}
	}
	text := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	want := func(step string, version int, cover, by string) {
		t.Helper()
		one, err := repo.Draft(ctx, id, version)
		if err != nil || one == nil {
			t.Fatalf("%s: %v, %v", step, one, err)
		}
		if text(one.CoverPhotoID) != cover || text(one.CoverBy) != by {
			t.Fatalf("%s: cover %q by %q, want %q by %q", step, text(one.CoverPhotoID), text(one.CoverBy), cover, by)
		}
		list, err := repo.Drafts(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range list {
			if d.Version == version && text(d.CoverBy) != by {
				t.Fatalf("%s: the list says %q", step, text(d.CoverBy))
			}
		}
	}
	for range 2 {
		if _, err := repo.SaveDraft(ctx, draft(new(photo), new(reviews.CoverAuto)), "it"); err != nil {
			t.Fatal(err)
		}
	}
	want("saved", 1, photo, reviews.CoverAuto)
	if err := repo.UpdateDraft(ctx, draft(nil, new(reviews.CoverOwner)), "it"); err != nil {
		t.Fatal(err)
	}
	want("taken off", 1, "", reviews.CoverOwner)
	if err := repo.DeleteDraft(ctx, id, 2, "it"); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_review_draft
		WHERE version = 2 AND (cover_photo_id IS NOT NULL OR cover_by IS NOT NULL)`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("a deleted version keeps no cover: %d, %v", left, err)
	}
	if _, err := repo.SaveDraft(ctx, draft(new(photo), new(reviews.CoverOwner)), "it"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.DeletePhoto(ctx, id, photo, "it"); err != nil {
		t.Fatal(err)
	}
	want("the photo was deleted", 3, "", "")
	want("a cover taken off by hand stays so", 1, "", reviews.CoverOwner)
}
