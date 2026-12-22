package app

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/*
TestIntegrationDraftTagsCoverMigration migrates to 00017 with a review, a photo and a draft in it,
checks that 00018 gives the old draft tags [] and no cover, that tags hold an array of at most 20,
that the cover must be a photo and deleting that photo clears it, that down drops both columns and
that up runs again.
*/
func TestIntegrationDraftTagsCoverMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_draft_tags")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 17); err != nil {
		t.Fatal(err)
	}
	const review, draft = "01JITDRAFTTAGS000000000001", "01JITDRAFTTAGS000000000002"
	photo := func(round int) string { return "01JITDRAFTTAGSPHOTO00000" + string(rune('0'+round)) + "0" }
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ($1, 'u', '지어낸')`, review); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review_draft (draft_id, review_id, version, title, blocks, editor_report, style_guide_version)
		VALUES ($1, $2, 1, '지어낸 제목', '[]', '{}', 1)`, draft, review); err != nil {
		t.Fatal(err)
	}
	columns := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'yu_review_draft' AND column_name IN ('tags', 'cover_photo_id')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec := func(sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 18); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if columns() != 2 {
			t.Fatalf("up %d: no tags or cover_photo_id", round)
		}
		var tags string
		var cover *string
		if err := pool.QueryRow(ctx, `SELECT tags::text, cover_photo_id FROM yu_review_draft WHERE draft_id = $1`, draft).Scan(&tags, &cover); err != nil ||
			tags != "[]" || cover != nil {
			t.Fatalf("up %d: an old draft has no tags and no cover: %q %v %v", round, tags, cover, err)
		}
		if err := exec(`UPDATE yu_review_draft SET tags = '["지어낸국수","가상역맛집"]' WHERE draft_id = $1`, draft); err != nil {
			t.Fatalf("up %d: two tags fit: %v", round, err)
		}
		for _, bad := range []string{`{"a":1}`, `"지어낸"`, `["1","2","3","4","5","6","7","8","9","10","11","12","13","14","15","16","17","18","19","20","21"]`} {
			if exec(`UPDATE yu_review_draft SET tags = $2::jsonb WHERE draft_id = $1`, draft, bad) == nil {
				t.Fatalf("up %d: tags %s must be rejected", round, bad)
			}
		}
		if exec(`UPDATE yu_review_draft SET cover_photo_id = 'NOPHOTO' WHERE draft_id = $1`, draft) == nil {
			t.Fatalf("up %d: a cover that is no photo must be rejected", round)
		}
		id := photo(round)
		if err := exec(`INSERT INTO yu_review_photo (photo_id, review_id, sort_order, object_key, original_name, content_type, file_size)
			VALUES ($1, $2, 1, $3, 'a.jpg', 'image/jpeg', 1)`, id, review, "reviews/"+review+"/"+id); err != nil {
			t.Fatal(err)
		}
		if err := exec(`UPDATE yu_review_draft SET cover_photo_id = $2 WHERE draft_id = $1`, draft, id); err != nil {
			t.Fatalf("up %d: a photo is a cover: %v", round, err)
		}
		if err := exec(`DELETE FROM yu_review_photo WHERE photo_id = $1`, id); err != nil {
			t.Fatalf("up %d: deleting the cover photo: %v", round, err)
		}
		if err := pool.QueryRow(ctx, `SELECT cover_photo_id FROM yu_review_draft WHERE draft_id = $1`, draft).Scan(&cover); err != nil || cover != nil {
			t.Fatalf("up %d: deleting the photo clears the cover: %v %v", round, cover, err)
		}
		if _, err := p.DownTo(ctx, 17); err != nil {
			t.Fatalf("00018 must go down cleanly: %v", err)
		}
		if columns() != 0 {
			t.Fatalf("down %d: the columns are still there", round)
		}
	}
}
