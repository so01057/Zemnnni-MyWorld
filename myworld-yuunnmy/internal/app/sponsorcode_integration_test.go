package app

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/* A made-up sponsor code: sponsor.example.test is no real site, the campaign value is invented. */
const (
	itSponsorCode  = `<a href="https://sponsor.example.test" target="_blank"><img src="https://sponsor.example.test/traffic.php?code=MADEUP-IT&amp;v=1" onerror="x()"></a>`
	itSponsorClean = `<a href="https://sponsor.example.test" target="_blank" rel="noopener noreferrer"><img src="https://sponsor.example.test/traffic.php?code=MADEUP-IT&amp;v=1"></a>`
)

/*
sponsorCodeFlow is the review's sponsor code against Postgres: a sponsored review keeps the cleaned
code, a code on a review that is not sponsored and a paste with no link or image answer 400, no key
keeps it and an empty string clears it.
*/
func sponsorCodeFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, call userCall, owner string) {
	t.Helper()
	review := func(yn, code string) map[string]any {
		return map[string]any{"storeName": "지어낸 식당", "points": []string{"가상 국수"}, "menus": itMenus, "conceptId": itSeedConcept,
			"sponsoredYn": yn, "sponsorCode": code}
	}
	call(owner, "USER", http.MethodPost, "/review/reviews", review("N", itSponsorCode), http.StatusBadRequest)
	call(owner, "USER", http.MethodPost, "/review/reviews", review("Y", "코드가 아닌 글"), http.StatusBadRequest)
	var made struct {
		Data struct {
			ReviewID    string  `json:"reviewId"`
			SponsorCode *string `json:"sponsorCode"`
		} `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", review("Y", itSponsorCode), http.StatusCreated), &made)
	if made.Data.SponsorCode == nil || *made.Data.SponsorCode != itSponsorClean {
		t.Fatalf("created code = %v", made.Data.SponsorCode)
	}
	r := "/review/reviews/" + made.Data.ReviewID
	decode(t, call(owner, "USER", http.MethodPatch, r, map[string]any{"storeName": "새 이름"}, http.StatusOK), &made)
	var stored *string
	if err := pool.QueryRow(ctx, `SELECT sponsor_code_html FROM yu_review WHERE review_id = $1`, made.Data.ReviewID).Scan(&stored); err != nil ||
		stored == nil || *stored != itSponsorClean || made.Data.SponsorCode == nil {
		t.Fatalf("no key keeps the code: %v %v", stored, err)
	}
	decode(t, call(owner, "USER", http.MethodPatch, r, map[string]any{"sponsorCode": ""}, http.StatusOK), &made)
	if err := pool.QueryRow(ctx, `SELECT sponsor_code_html FROM yu_review WHERE review_id = $1`, made.Data.ReviewID).Scan(&stored); err != nil ||
		stored != nil || made.Data.SponsorCode != nil {
		t.Fatalf("an empty string clears the code: %v %v", stored, err)
	}
}

/*
TestIntegrationSponsorCodeMigration migrates to 00011 with a review in it, checks that 00012 adds
sponsor_code_html as NULL with its length CHECK (1 to 8000 characters), that down drops it, and that
up runs again.
*/
func TestIntegrationSponsorCodeMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_sponsor_code")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 11); err != nil {
		t.Fatal(err)
	}
	const id = "01JITSPONSORCODE0000000001"
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ($1, 'u', '지어낸')`, id); err != nil {
		t.Fatal(err)
	}
	columns := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'yu_review' AND column_name = 'sponsor_code_html'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	set := func(v any) error {
		_, err := pool.Exec(ctx, `UPDATE yu_review SET sponsor_code_html = $2 WHERE review_id = $1`, id, v)
		return err
	}
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 12); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if columns() != 1 {
			t.Fatalf("up %d: no sponsor_code_html", round)
		}
		var code *string
		if err := pool.QueryRow(ctx, `SELECT sponsor_code_html FROM yu_review WHERE review_id = $1`, id).Scan(&code); err != nil || code != nil {
			t.Fatalf("up %d: an old review has no code: %v %v", round, code, err)
		}
		if err := set(itSponsorClean); err != nil {
			t.Fatalf("up %d: a code fits: %v", round, err)
		}
		if err := set(strings.Repeat("가", 8000)); err != nil {
			t.Fatalf("up %d: 8000 characters fit: %v", round, err)
		}
		for _, bad := range []string{"", strings.Repeat("가", 8001)} {
			if err := set(bad); err == nil {
				t.Fatalf("up %d: a code of %d characters must be rejected", round, len([]rune(bad)))
			}
		}
		if err := set(nil); err != nil {
			t.Fatal(err)
		}
		if err := set(itSponsorClean); err != nil {
			t.Fatal(err)
		}
		if _, err := p.DownTo(ctx, 11); err != nil {
			t.Fatalf("00012 must go down cleanly: %v", err)
		}
		if columns() != 0 {
			t.Fatalf("down %d: sponsor_code_html is still there", round)
		}
	}
}
