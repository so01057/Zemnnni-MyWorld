package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/* itBanner is a made-up single-colour PNG: no real sponsor's banner. */
func itBanner(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 10))
	for x := 0; x < 40; x++ {
		for y := 0; y < 10; y++ {
			img.Set(x, y, color.RGBA{R: 0x33, G: 0x99, B: 0xcc, A: 0xff})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type itSponsor struct {
	SponsorID         string  `json:"sponsorId"`
	Name              string  `json:"name"`
	LinkURL           *string `json:"linkUrl"`
	SponsorText       *string `json:"sponsorText"`
	ActiveYn          string  `json:"activeYn"`
	BannerURL         *string `json:"bannerUrl"`
	BannerContentType *string `json:"bannerContentType"`
}

type itSponsorBlock struct {
	Type       string `json:"type"`
	HTML       string `json:"html"`
	File       string `json:"file"`
	SponsorID  string `json:"sponsorId"`
	Name       string `json:"name"`
	LinkURL    string `json:"linkUrl"`
	BannerFile string `json:"bannerFile"`
}

/*
sponsorFlow is the sponsor banner against Postgres and the local bucket folder: the two seeds, only
an admin registers and uploads (format and size checked), members list the active ones and read the
banner, a review picks one only when sponsored and only an active one, the fake writer's draft opens
with the banner and the linked notice, and the zip and the export put the banner first. The link is
example.test and the banner a made-up single-colour PNG.
*/
func sponsorFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, svc Service, call userCall, owner, adminID string) {
	t.Helper()
	const outsider = "01JITSPONSOROUT00000000000"
	var choices struct {
		Data []itSponsor `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodGet, "/review/sponsors", nil, http.StatusOK), &choices)
	if len(choices.Data) != 2 || choices.Data[0].Name != "데일리뷰" || choices.Data[1].Name != "강남맛집" || choices.Data[0].BannerURL != nil ||
		choices.Data[0].LinkURL != nil {
		t.Fatalf("seed sponsors = %+v", choices.Data)
	}
	gangnam := choices.Data[1].SponsorID
	call(outsider, "USER", http.MethodGet, "/review/sponsors", nil, http.StatusForbidden)
	call("", "", http.MethodGet, "/review/admin/sponsors", nil, http.StatusUnauthorized)
	for _, x := range []struct{ method, path string }{{http.MethodGet, "/review/admin/sponsors"}, {http.MethodPost, "/review/admin/sponsors"},
		{http.MethodPatch, "/review/admin/sponsors/" + gangnam}, {http.MethodDelete, "/review/admin/sponsors/" + gangnam + "/banner"}} {
		call(owner, "USER", x.method, x.path, map[string]string{"name": "x"}, http.StatusForbidden)
	}
	call(owner, "USER", http.MethodPut, "/review/admin/sponsors/"+gangnam+"/banner", []itFile{{"b.png", itBanner(t)}}, http.StatusForbidden)

	var one struct {
		Data itSponsor `json:"data"`
	}
	if !strings.Contains(call(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsors", map[string]string{"name": "데일리뷰"}, http.StatusConflict),
		"REVIEW039") {
		t.Fatal("a taken name must answer REVIEW039")
	}
	call(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsors", map[string]string{"name": "x", "linkUrl": "javascript:alert(1)"}, http.StatusBadRequest)
	decode(t, call(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsors", map[string]string{"name": "지어낸협찬",
		"linkUrl": "https://example.test/sponsor", "sponsorText": "지어낸 협찬처 문구"}, http.StatusCreated), &one)
	sp := one.Data
	b := "/review/admin/sponsors/" + sp.SponsorID + "/banner"
	if !strings.Contains(call(adminID, "ADMIN", http.MethodPut, b, []itFile{{"b.heic", []byte("\x00\x00\x00\x18ftypheic0000")}}, http.StatusBadRequest),
		"REVIEW037") {
		t.Fatal("a banner that is not JPEG, PNG, GIF or WebP must answer REVIEW037")
	}
	big := append(itBanner(t), bytes.Repeat([]byte{0}, 2<<20)...)
	if !strings.Contains(call(adminID, "ADMIN", http.MethodPut, b, []itFile{{"big.png", big}}, http.StatusRequestEntityTooLarge), "REVIEW038") {
		t.Fatal("a banner over 2MB must answer REVIEW038")
	}
	banner := itBanner(t)
	decode(t, call(adminID, "ADMIN", http.MethodPut, b, []itFile{{"banner.png", banner}}, http.StatusOK), &one)
	if one.Data.BannerURL == nil || *one.Data.BannerURL != BasePath+"/review/sponsors/"+sp.SponsorID+"/banner" ||
		*one.Data.BannerContentType != "image/png" {
		t.Fatalf("banner upload = %+v", one.Data)
	}
	if got := call(owner, "USER", http.MethodGet, "/review/sponsors/"+sp.SponsorID+"/banner", nil, http.StatusOK); got != string(banner) {
		t.Fatal("members read the banner's bytes")
	}
	call(outsider, "USER", http.MethodGet, "/review/sponsors/"+sp.SponsorID+"/banner", nil, http.StatusForbidden)
	decode(t, call(adminID, "ADMIN", http.MethodPatch, "/review/admin/sponsors/"+gangnam, map[string]string{"activeYn": "N"}, http.StatusOK), &one)
	if one.Data.ActiveYn != "N" || one.Data.Name != "강남맛집" {
		t.Fatalf("deactivate = %+v", one.Data)
	}
	decode(t, call(owner, "USER", http.MethodGet, "/review/sponsors", nil, http.StatusOK), &choices)
	if len(choices.Data) != 2 || choices.Data[1].SponsorID != sp.SponsorID {
		t.Fatalf("members list the active ones: %+v", choices.Data)
	}

	review := func(yn, sponsor string) map[string]any {
		return map[string]any{"storeName": "지어낸 식당", "points": []string{"가상 국수"}, "menus": itMenus, "conceptId": itSeedConcept,
			"sponsoredYn": yn, "sponsorId": sponsor}
	}
	call(owner, "USER", http.MethodPost, "/review/reviews", review("N", sp.SponsorID), http.StatusBadRequest)
	call(owner, "USER", http.MethodPost, "/review/reviews", review("Y", gangnam), http.StatusBadRequest)
	var made struct {
		Data struct {
			ReviewID  string  `json:"reviewId"`
			SponsorID *string `json:"sponsorId"`
		} `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", review("Y", sp.SponsorID), http.StatusCreated), &made)
	if made.Data.SponsorID == nil || *made.Data.SponsorID != sp.SponsorID {
		t.Fatalf("review sponsor = %+v", made.Data)
	}
	r := "/review/reviews/" + made.Data.ReviewID
	call(owner, "USER", http.MethodPost, r+"/photos", []itFile{{"c.webp", itWEBP}, {"a.jpg", itJPEG}, {"b.png", itPNG}}, http.StatusCreated)
	if _, err := pool.Exec(ctx, `DELETE FROM yu_llm_call`); err != nil {
		t.Fatal(err)
	}
	call(owner, "USER", http.MethodPost, r+"/drafts", nil, http.StatusCreated)
	svc.Wait()
	var d struct {
		Data struct {
			Blocks []itSponsorBlock `json:"blocks"`
		} `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodGet, r+"/drafts/1", nil, http.StatusOK), &d)
	top := d.Data.Blocks
	if len(top) < 3 || top[0].Type != "sponsorBanner" || top[0].SponsorID != sp.SponsorID || top[0].Name != "지어낸협찬" ||
		top[0].LinkURL != "https://example.test/sponsor" || top[0].BannerFile != "00_협찬배너.png" ||
		top[1].HTML != `<p style="text-align:center"><a href="https://example.test/sponsor"><b>지어낸 협찬처 문구</b></a></p>` {
		t.Fatalf("draft top = %+v", top)
	}
	call(owner, "USER", http.MethodPost, r+"/drafts/1/confirm", nil, http.StatusOK)

	zipBody := call(owner, "USER", http.MethodGet, r+"/photos.zip", nil, http.StatusOK)
	zr, err := zip.NewReader(strings.NewReader(zipBody), int64(len(zipBody)))
	if err != nil || len(zr.File) != 4 || zr.File[0].Name != "00_협찬배너.png" || zr.File[1].Name != "01_c.webp" {
		t.Fatalf("photos.zip = %v %+v", err, zr)
	}
	rc, _ := zr.File[0].Open()
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(got, banner) {
		t.Fatal("the zip's first entry must be the banner")
	}

	var x struct {
		Data struct {
			SponsorText    *string `json:"sponsorText"`
			SponsorInDraft bool    `json:"sponsorInDraft"`
			Sponsor        *struct {
				Name    string  `json:"name"`
				LinkURL *string `json:"linkUrl"`
			} `json:"sponsor"`
			Photos []struct {
				FileName string `json:"fileName"`
				SHA256   string `json:"sha256"`
				URL      string `json:"url"`
			} `json:"photos"`
		} `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodGet, r+"/export", nil, http.StatusOK), &x)
	sum := sha256.Sum256(banner)
	if !x.Data.SponsorInDraft || *x.Data.SponsorText != "지어낸 협찬처 문구" || x.Data.Sponsor == nil || x.Data.Sponsor.Name != "지어낸협찬" ||
		*x.Data.Sponsor.LinkURL != "https://example.test/sponsor" || len(x.Data.Photos) != 4 || x.Data.Photos[0].FileName != "00_협찬배너.png" ||
		x.Data.Photos[0].SHA256 != hex.EncodeToString(sum[:]) || x.Data.Photos[0].URL != BasePath+"/review/sponsors/"+sp.SponsorID+"/banner" {
		t.Fatalf("export = %+v", x.Data)
	}

	call(adminID, "ADMIN", http.MethodDelete, b, nil, http.StatusOK)
	call(owner, "USER", http.MethodGet, "/review/sponsors/"+sp.SponsorID+"/banner", nil, http.StatusNotFound)
	sponsorCodeFlow(t, ctx, pool, call, owner)
}

/*
TestIntegrationSponsorMigration migrates a fresh database to 00009 and checks that 00010 adds the
sponsor table with its two seeds, the review's sponsor column and the members' policy row, that
down takes all three away, and that up runs again.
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
		if err := Prepare(ctx, pool); err != nil {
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
