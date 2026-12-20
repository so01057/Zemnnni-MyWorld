package app

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/*
TestIntegrationPhotoAnalysisMigration migrates to 00013 with a made-up review and photo, checks
that 00015 adds analysis, analysis_at, kind_override and use_override as NULL with the two CHECKs
(the five kinds; IN or OUT), that an analysis JSON round-trips, that down drops them all, and that
up runs again.
*/
func TestIntegrationPhotoAnalysisMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_photo_analysis")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 13); err != nil {
		t.Fatal(err)
	}
	const id, photoID = "01JITANALYSIS0000000000001", "01JITANALYSISPHOTO00000001"
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ($1, 'u', '지어낸')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review_photo (photo_id, review_id, sort_order, object_key, original_name, content_type, file_size)
		VALUES ($1, $2, 1, 'reviews/x/y', 'a.jpg', 'image/jpeg', 10)`, photoID, id); err != nil {
		t.Fatal(err)
	}
	columns := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'yu_review_photo'
			AND column_name IN ('analysis', 'analysis_at', 'kind_override', 'use_override')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	set := func(column string, v any) error {
		_, err := pool.Exec(ctx, `UPDATE yu_review_photo SET `+column+` = $2 WHERE photo_id = $1`, photoID, v)
		return err
	}
	last := int64(15)
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, last); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if columns() != 4 {
			t.Fatalf("up %d: columns = %d", round, columns())
		}
		var analysis, kind, use *string
		if err := pool.QueryRow(ctx, `SELECT analysis::text, kind_override, use_override FROM yu_review_photo WHERE photo_id = $1`, photoID).
			Scan(&analysis, &kind, &use); err != nil || analysis != nil || kind != nil || use != nil {
			t.Fatalf("up %d: an old photo has none: %v %v %v %v", round, analysis, kind, use, err)
		}
		for _, k := range []any{"exterior", "interior", "menuboard", "food", "other", nil} {
			if err := set("kind_override", k); err != nil {
				t.Fatalf("up %d: kind %v must fit: %v", round, k, err)
			}
		}
		for _, k := range []string{"dessert", "Food", ""} {
			if err := set("kind_override", k); err == nil {
				t.Fatalf("up %d: kind %q must be rejected", round, k)
			}
		}
		for _, u := range []any{"IN", "OUT", nil} {
			if err := set("use_override", u); err != nil {
				t.Fatalf("up %d: use %v must fit: %v", round, u, err)
			}
		}
		for _, u := range []string{"in", "MAYBE", ""} {
			if err := set("use_override", u); err == nil {
				t.Fatalf("up %d: use %q must be rejected", round, u)
			}
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review_photo SET analysis = $2, analysis_at = now() WHERE photo_id = $1`, photoID,
			[]byte(`{"kind":"food","menu":"지어낸 짬뽕","confidence":0.9,"score":4,"note":"지어낸 한 줄"}`)); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		var menu string
		if err := pool.QueryRow(ctx, `SELECT analysis->>'menu' FROM yu_review_photo WHERE photo_id = $1`, photoID).Scan(&menu); err != nil || menu != "지어낸 짬뽕" {
			t.Fatalf("up %d: analysis = %q %v", round, menu, err)
		}
		if _, err := p.DownTo(ctx, 13); err != nil {
			t.Fatalf("00015 must go down cleanly: %v", err)
		}
		if columns() != 0 {
			t.Fatalf("down %d: columns are still there", round)
		}
	}
}
