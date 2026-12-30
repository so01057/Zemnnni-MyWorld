package app

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/*
TestIntegrationPhotoKindSideMigration migrates to 00023 with a made-up photo, checks that 00024 lets
kind_override be side and still rejects an unknown kind, that down turns side back into food and
rejects side again, and that up runs again.
*/
func TestIntegrationPhotoKindSideMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_photo_kind_side")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 23); err != nil {
		t.Fatal(err)
	}
	const id, photoID = "01JITKINDSIDE0000000000001", "01JITKINDSIDEPHOTO00000001"
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ($1, 'u', '지어낸')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review_photo (photo_id, review_id, sort_order, object_key, original_name, content_type, file_size)
		VALUES ($1, $2, 1, 'reviews/x/y', 'a.jpg', 'image/jpeg', 10)`, photoID, id); err != nil {
		t.Fatal(err)
	}
	set := func(kind any) error {
		_, err := pool.Exec(ctx, `UPDATE yu_review_photo SET kind_override = $2 WHERE photo_id = $1`, photoID, kind)
		return err
	}
	for round := 1; round <= 2; round++ {
		if err := set("side"); err == nil {
			t.Fatalf("round %d: side must not fit before 00024", round)
		}
		if _, err := p.UpTo(ctx, 24); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if err := set("dessert"); err == nil {
			t.Fatalf("up %d: an unknown kind must be rejected", round)
		}
		for _, k := range []any{"exterior", "interior", "menuboard", "food", "other", nil, "side"} {
			if err := set(k); err != nil {
				t.Fatalf("up %d: kind %v must fit: %v", round, k, err)
			}
		}
		if _, err := p.DownTo(ctx, 23); err != nil {
			t.Fatalf("00024 must go down cleanly: %v", err)
		}
		var kind string
		if err := pool.QueryRow(ctx, `SELECT kind_override FROM yu_review_photo WHERE photo_id = $1`, photoID).Scan(&kind); err != nil || kind != "food" {
			t.Fatalf("down %d: kind = %q, %v, want food", round, kind, err)
		}
	}
}
