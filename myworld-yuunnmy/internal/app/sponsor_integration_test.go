package app

import (
	"archive/zip"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/*
sponsorFlow is what is left of sponsors after T-40bg, against Postgres and the local bucket folder:
the sponsor paths are gone (404 for members and admins), sponsoredYn, sponsorId and sponsorText
keys are ignored and only the sponsor code makes a review sponsored, a draft opens with the code
alone (no notice), the zip and the export carry 00_협찬코드.html and no banner, and a draft stored
with an old sponsor banner block reads without it. All values are made up.
*/
func sponsorFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, svc Service, call userCall, owner, adminID string) {
	t.Helper()
	for _, x := range []struct{ user, role, method, path string }{
		{owner, "USER", http.MethodGet, "/review/sponsors"},
		{owner, "USER", http.MethodGet, "/review/sponsors/01jyuunnmysponsor000000001/banner"},
		{adminID, "ADMIN", http.MethodGet, "/review/admin/sponsors"},
		{adminID, "ADMIN", http.MethodPost, "/review/admin/sponsors"},
		{adminID, "ADMIN", http.MethodPatch, "/review/admin/sponsors/01jyuunnmysponsor000000001"},
		{adminID, "ADMIN", http.MethodPut, "/review/admin/sponsors/01jyuunnmysponsor000000001/banner"},
		{adminID, "ADMIN", http.MethodDelete, "/review/admin/sponsors/01jyuunnmysponsor000000001/banner"},
	} {
		call(x.user, x.role, x.method, x.path, map[string]string{"name": "지어낸협찬"}, http.StatusNotFound)
	}

	type itReview struct {
		ReviewID    string  `json:"reviewId"`
		SponsoredYn string  `json:"sponsoredYn"`
		SponsorCode *string `json:"sponsorCode"`
	}
	var made struct {
		Data itReview `json:"data"`
	}
	old := map[string]any{"storeName": "지어낸 식당", "points": []string{"가상 국수"}, "menus": itMenus, "conceptId": itSeedConcept,
		"sponsoredYn": "Y", "sponsorId": "01jyuunnmysponsor000000001", "sponsorText": "지어낸 협찬 문구"}
	body := call(owner, "USER", http.MethodPost, "/review/reviews", old, http.StatusCreated)
	decode(t, body, &made)
	if made.Data.SponsoredYn != "N" || made.Data.SponsorCode != nil || strings.Contains(body, "sponsorId") || strings.Contains(body, "sponsorText") {
		t.Fatalf("the old keys are ignored and a review without a code is not sponsored: %s", body)
	}
	var row struct {
		yn   string
		text *string
	}
	if err := pool.QueryRow(ctx, `SELECT sponsored_yn, sponsor_text FROM yu_review WHERE review_id = $1`, made.Data.ReviewID).
		Scan(&row.yn, &row.text); err != nil || row.yn != "N" || row.text != nil {
		t.Fatalf("stored = %+v %v", row, err)
	}
	r := "/review/reviews/" + made.Data.ReviewID
	decode(t, call(owner, "USER", http.MethodPatch, r, map[string]any{"sponsorCode": itSponsorCode, "sponsoredYn": "N"}, http.StatusOK), &made)
	if made.Data.SponsoredYn != "Y" || made.Data.SponsorCode == nil {
		t.Fatalf("the code makes it sponsored, whatever sponsoredYn says: %+v", made.Data)
	}
	if err := pool.QueryRow(ctx, `SELECT sponsored_yn FROM yu_review WHERE review_id = $1`, made.Data.ReviewID).Scan(&row.yn); err != nil || row.yn != "Y" {
		t.Fatalf("sponsored_yn follows the code: %q %v", row.yn, err)
	}

	call(owner, "USER", http.MethodPost, r+"/photos", []itFile{{"c.webp", itWEBP}, {"a.jpg", itJPEG}, {"b.png", itPNG}}, http.StatusCreated)
	if _, err := pool.Exec(ctx, `DELETE FROM yu_llm_call`); err != nil {
		t.Fatal(err)
	}
	call(owner, "USER", http.MethodPost, r+"/drafts", nil, http.StatusCreated)
	svc.Wait()
	var d struct {
		Data struct {
			Blocks []itBlock `json:"blocks"`
		} `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodGet, r+"/drafts/1", nil, http.StatusOK), &d)
	top := d.Data.Blocks
	if len(top) < 2 || top[0].Type != "sponsorBanner" || top[0].Code != itSponsorClean || top[1].Type == "sponsorBanner" ||
		strings.Contains(top[1].HTML, "제공받아") {
		t.Fatalf("draft top = %+v", top)
	}

	/* A draft stored before T-40bg with a sponsor banner block reads without it; the code block stays. */
	if _, err := pool.Exec(ctx, `UPDATE yu_review_draft SET blocks = jsonb_insert(blocks, '{1}',
		'{"type":"sponsorBanner","sponsorId":"01jyuunnmysponsor000000001","name":"지어낸협찬","bannerFile":"00_협찬배너.png"}')
		WHERE review_id = $1 AND version = 1`, made.Data.ReviewID); err != nil {
		t.Fatal(err)
	}
	legacy := call(owner, "USER", http.MethodGet, r+"/drafts/1", nil, http.StatusOK)
	decode(t, legacy, &d)
	if len(d.Data.Blocks) != len(top) || d.Data.Blocks[0].Code != itSponsorClean || strings.Contains(legacy, "00_협찬배너") {
		t.Fatalf("legacy draft = %+v", d.Data.Blocks)
	}
	call(owner, "USER", http.MethodPost, r+"/drafts/1/confirm", nil, http.StatusOK)

	zipBody := call(owner, "USER", http.MethodGet, r+"/photos.zip", nil, http.StatusOK)
	zr, err := zip.NewReader(strings.NewReader(zipBody), int64(len(zipBody)))
	if err != nil || len(zr.File) != 4 || zr.File[0].Name != "00_협찬코드.html" || zr.File[1].Name != "01_c.webp" {
		var names []string
		for _, f := range zr.File {
			names = append(names, f.Name)
		}
		t.Fatalf("photos.zip = %v %q", err, names)
	}
	rc, _ := zr.File[0].Open()
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(got) != itSponsorClean {
		t.Fatalf("the zip's first entry is the cleaned code: %s", got)
	}

	var x struct {
		Data struct {
			SponsoredYn    string          `json:"sponsoredYn"`
			SponsorText    *string         `json:"sponsorText"`
			SponsorInDraft bool            `json:"sponsorInDraft"`
			Sponsor        *map[string]any `json:"sponsor"`
			SponsorCode    *struct {
				FileName string `json:"fileName"`
				Content  string `json:"content"`
			} `json:"sponsorCode"`
			Photos []struct {
				FileName string `json:"fileName"`
			} `json:"photos"`
		} `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodGet, r+"/export", nil, http.StatusOK), &x)
	if x.Data.SponsoredYn != "Y" || !x.Data.SponsorInDraft || x.Data.SponsorText != nil || x.Data.Sponsor != nil || x.Data.SponsorCode == nil ||
		x.Data.SponsorCode.FileName != "00_협찬코드.html" || x.Data.SponsorCode.Content != itSponsorClean || len(x.Data.Photos) != 3 ||
		x.Data.Photos[0].FileName != "01_c.webp" {
		t.Fatalf("export = %+v", x.Data)
	}

	/* Without a code: no sponsor block, no 00_ file. */
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", map[string]any{"storeName": "지어낸 식당", "points": []string{"가상 국수"},
		"menus": itMenus, "conceptId": itSeedConcept}, http.StatusCreated), &made)
	plain := "/review/reviews/" + made.Data.ReviewID
	call(owner, "USER", http.MethodPost, plain+"/photos", []itFile{{"a.jpg", itJPEG}}, http.StatusCreated)
	if _, err := pool.Exec(ctx, `DELETE FROM yu_llm_call`); err != nil {
		t.Fatal(err)
	}
	call(owner, "USER", http.MethodPost, plain+"/drafts", nil, http.StatusCreated)
	svc.Wait()
	body = call(owner, "USER", http.MethodGet, plain+"/drafts/1", nil, http.StatusOK)
	if strings.Contains(body, "sponsorBanner") || strings.Contains(body, "제공받아") {
		t.Fatalf("a draft without a code has no sponsor top: %s", body)
	}
	zipBody = call(owner, "USER", http.MethodGet, plain+"/photos.zip?draftVersion=1", nil, http.StatusOK)
	if zr, err := zip.NewReader(strings.NewReader(zipBody), int64(len(zipBody))); err != nil || len(zr.File) != 1 || zr.File[0].Name != "01_a.jpg" {
		t.Fatalf("photos.zip without a code = %v %+v", err, zr)
	}
	sponsorCodeFlow(t, ctx, pool, call, owner)
	extraRequestFlow(t, ctx, pool, call, owner)
	vlogFlow(t, ctx, pool, call, owner)
}

/*
TestIntegrationDropSponsorMigration migrates to 00013 with a sponsor picked by one review and a
code on another, checks that 00014 drops yu_review_sponsor, yu_review.sponsor_id (and its foreign
key) and the members' policy row and keeps sponsored_yn, sponsor_text and the code, that down
brings 00011's table back with the two seed names, an empty sponsor_id with its foreign key and
the policy row, and that up runs again.
*/
func TestIntegrationDropSponsorMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_sponsor_drop")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 13); err != nil {
		t.Fatal(err)
	}
	const picked, coded = "01JITSPONSORDROP0000000001", "01JITSPONSORDROP0000000002"
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name, sponsored_yn, sponsor_text, sponsor_id, sponsor_code_html)
		VALUES ($1, 'u', '지어낸', 'Y', '지어낸 문구', '01jyuunnmysponsor000000001', NULL),
		       ($2, 'u', '지어낸', 'Y', NULL, NULL, $3)`, picked, coded, itSponsorClean); err != nil {
		t.Fatal(err)
	}
	count := func(q string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const (
		tables   = `SELECT count(*) FROM information_schema.tables WHERE table_name = 'yu_review_sponsor'`
		columns  = `SELECT count(*) FROM information_schema.columns WHERE table_name = 'yu_review' AND column_name = 'sponsor_id'`
		fks      = `SELECT count(*) FROM information_schema.table_constraints WHERE constraint_name = 'fk_yu_review_sponsor_id'`
		policies = `SELECT count(*) FROM yu_access_policy WHERE policy_id = '01jyuunnmypolicysponsor000'
			AND path_pattern = '/api/v1/yuunnmy/review/sponsors/**' AND access_level = 'SERVICE_MEMBER'`
		kept = `SELECT count(*) FROM yu_review WHERE review_id IN ('01JITSPONSORDROP0000000001', '01JITSPONSORDROP0000000002')
			AND sponsored_yn = 'Y'`
	)
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 14); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if n := count(tables) + count(columns) + count(fks) + count(policies); n != 0 {
			t.Fatalf("up %d: %d sponsor objects are left", round, n)
		}
		var text, code *string
		if err := pool.QueryRow(ctx, `SELECT (SELECT sponsor_text FROM yu_review WHERE review_id = $1),
			(SELECT sponsor_code_html FROM yu_review WHERE review_id = $2)`, picked, coded).Scan(&text, &code); err != nil ||
			text == nil || code == nil || *code != itSponsorClean || count(kept) != 2 {
			t.Fatalf("up %d: sponsored_yn, sponsor_text and the code stay: %v %v %v", round, text, code, err)
		}
		if _, err := p.DownTo(ctx, 13); err != nil {
			t.Fatalf("00014 must go down cleanly: %v", err)
		}
		if count(tables) != 1 || count(columns) != 1 || count(fks) != 1 || count(policies) != 1 {
			t.Fatalf("down %d: table, column, foreign key and policy row come back", round)
		}
		var names string
		if err := pool.QueryRow(ctx, `SELECT string_agg(name, ',' ORDER BY sort_order) FROM yu_review_sponsor
			WHERE active_yn = 'Y' AND link_url IS NULL AND banner_object_key IS NULL AND sponsor_text IS NULL`).Scan(&names); err != nil ||
			names != "데일리뷰,강남맛집" {
			t.Fatalf("down %d: seeds = %q %v", round, names, err)
		}
		if n := count(`SELECT count(*) FROM yu_review WHERE sponsor_id IS NOT NULL`); n != 0 {
			t.Fatalf("down %d: no review points at a sponsor: %d", round, n)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review SET sponsor_id = 'nope' WHERE review_id = $1`, picked); err == nil {
			t.Fatalf("down %d: sponsor_id must point at a sponsor", round)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review_sponsor SET banner_object_key = 'sponsors/x/banner-made-up',
			banner_content_type = 'image/png' WHERE name = '데일리뷰'`); err == nil {
			t.Fatalf("down %d: 00011's banner check is back", round)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review SET sponsor_id = '01jyuunnmysponsor000000001' WHERE review_id = $1`, picked); err != nil {
			t.Fatal(err)
		}
	}
}

/*
TestIntegrationSponsorMigration migrates a fresh database to 00009 and checks that 00010 adds the
sponsor table with its two seeds, the review's sponsor column and the members' policy row, that
down takes all three away, and that up runs again. 00014 drops them all again (see
TestIntegrationDropSponsorMigration).
*/
func TestIntegrationSponsorMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_sponsor")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 9); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ('01JITSPONSOR00000000000001', 'u', '지어낸')`); err != nil {
		t.Fatal(err)
	}
	state := func() (tables, columns, policies int) {
		t.Helper()
		for q, n := range map[string]*int{
			`SELECT count(*) FROM information_schema.tables WHERE table_name = 'yu_review_sponsor'`:                                               &tables,
			`SELECT count(*) FROM information_schema.columns WHERE table_name = 'yu_review' AND column_name = 'sponsor_id'`:                       &columns,
			`SELECT count(*) FROM yu_access_policy WHERE path_pattern = '/api/v1/yuunnmy/review/sponsors/**' AND access_level = 'SERVICE_MEMBER'`: &policies,
		} {
			if err := pool.QueryRow(ctx, q).Scan(n); err != nil {
				t.Fatal(err)
			}
		}
		return tables, columns, policies
	}
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 10); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if tb, c, n := state(); tb != 1 || c != 1 || n != 1 {
			t.Fatalf("up %d: tables %d, columns %d, policy rows %d", round, tb, c, n)
		}
		var names string
		if err := pool.QueryRow(ctx, `SELECT string_agg(name, ',' ORDER BY sort_order) FROM yu_review_sponsor
			WHERE active_yn = 'Y' AND link_url IS NULL AND banner_object_key IS NULL`).Scan(&names); err != nil || names != "데일리뷰,강남맛집" {
			t.Fatalf("seeds = %q %v", names, err)
		}
		var sponsor *string
		if err := pool.QueryRow(ctx, `SELECT sponsor_id FROM yu_review WHERE review_id = '01JITSPONSOR00000000000001'`).Scan(&sponsor); err != nil || sponsor != nil {
			t.Fatalf("an old review has no sponsor: %v %v", sponsor, err)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review SET sponsor_id = 'nope' WHERE review_id = '01JITSPONSOR00000000000001'`); err == nil {
			t.Fatal("sponsor_id must point at a sponsor")
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review_sponsor SET link_url = 'javascript:x' WHERE name = '데일리뷰'`); err == nil {
			t.Fatal("link_url must be http or https")
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review SET sponsor_id = '01jyuunnmysponsor000000001' WHERE review_id = '01JITSPONSOR00000000000001'`); err != nil {
			t.Fatal(err)
		}
		if _, err := p.DownTo(ctx, 9); err != nil {
			t.Fatalf("00010 must go down cleanly: %v", err)
		}
		if tb, c, n := state(); tb != 0 || c != 0 || n != 0 {
			t.Fatalf("down %d: tables %d, columns %d, policy rows %d", round, tb, c, n)
		}
	}
}

/*
TestIntegrationSponsorBannerSize migrates to 00010, where a banner without a size slips through,
and checks that 00011 refuses to run while such a row exists, that after the row is fixed it
rejects a banner key without a size, keeps a whole banner and an empty one, and that down brings
00010's looser check back.
*/
func TestIntegrationSponsorBannerSize(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_sponsor_size")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 10); err != nil {
		t.Fatal(err)
	}
	const sizeless = `UPDATE yu_review_sponsor SET banner_object_key = 'sponsors/x/banner-made-up',
		banner_content_type = 'image/png', banner_size = NULL WHERE name = '데일리뷰'`
	if _, err := pool.Exec(ctx, sizeless); err != nil {
		t.Fatalf("00010 lets a banner without a size in: %v", err)
	}
	if _, err := p.UpTo(ctx, 11); err == nil || !strings.Contains(err.Error(), "without banner_size") {
		t.Fatalf("00011 must refuse while a banner has no size: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE yu_review_sponsor SET banner_size = 1234 WHERE name = '데일리뷰'`); err != nil {
		t.Fatal(err)
	}
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 11); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if _, err := pool.Exec(ctx, sizeless); err == nil {
			t.Fatalf("up %d: a banner key without a size must be rejected", round)
		}
		for _, bad := range []string{
			`UPDATE yu_review_sponsor SET banner_size = 0 WHERE name = '데일리뷰'`,
			`UPDATE yu_review_sponsor SET banner_content_type = NULL WHERE name = '데일리뷰'`,
			`UPDATE yu_review_sponsor SET banner_size = 10 WHERE name = '강남맛집'`,
		} {
			if _, err := pool.Exec(ctx, bad); err == nil {
				t.Fatalf("up %d: %s must be rejected", round, bad)
			}
		}
		var size int64
		if err := pool.QueryRow(ctx, `SELECT banner_size FROM yu_review_sponsor WHERE name = '데일리뷰'`).Scan(&size); err != nil || size != 1234 {
			t.Fatalf("up %d: the whole banner stays: %d %v", round, size, err)
		}
		if _, err := p.DownTo(ctx, 10); err != nil {
			t.Fatalf("00011 must go down cleanly: %v", err)
		}
		if _, err := pool.Exec(ctx, sizeless); err != nil {
			t.Fatalf("down %d: 00010's check is back: %v", round, err)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review_sponsor SET banner_size = 1234 WHERE name = '데일리뷰'`); err != nil {
			t.Fatal(err)
		}
	}
}
