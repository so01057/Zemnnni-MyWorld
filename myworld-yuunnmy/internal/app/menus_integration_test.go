package app

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/*
TestIntegrationMenusPlace migrates a fresh database to 00007, adds a made-up review, and checks
that 00008 gives it an empty dish list and no place and adds the store search's policy row, that
down takes both columns and the row away, and that up runs again.
*/
func TestIntegrationMenusPlace(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_menus")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ('01JITMENUS0000000000000001', 'u', '지어낸')`); err != nil {
		t.Fatal(err)
	}
	state := func() (columns, policies int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'yu_review' AND column_name IN ('menus', 'place')`).Scan(&columns); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_access_policy
			WHERE path_pattern = '/api/v1/yuunnmy/review/places/**' AND access_level = 'SERVICE_MEMBER'`).Scan(&policies); err != nil {
			t.Fatal(err)
		}
		return columns, policies
	}
	for round := 1; round <= 2; round++ {
		if _, err := Prepare(ctx, pool, false); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if c, n := state(); c != 2 || n != 1 {
			t.Fatalf("up %d: columns %d, policy rows %d", round, c, n)
		}
		var menus string
		var place *string
		if err := pool.QueryRow(ctx, `SELECT menus::text, place::text FROM yu_review WHERE review_id = '01JITMENUS0000000000000001'`).
			Scan(&menus, &place); err != nil || menus != "[]" || place != nil {
			t.Fatalf("an old review has no menus and no place: %q %v %v", menus, place, err)
		}
		if _, err := p.DownTo(ctx, 7); err != nil {
			t.Fatalf("00008 must go down cleanly: %v", err)
		}
		if c, n := state(); c != 0 || n != 0 {
			t.Fatalf("down %d: columns %d, policy rows %d", round, c, n)
		}
	}
}
