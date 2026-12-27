package app

import (
	"context"
	"encoding/binary"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/* itTakenJPEG is a made-up JPEG header with an Exif segment that says only when it was taken. */
func itTakenJPEG(taken string) []byte {
	be := binary.BigEndian
	b := append([]byte("Exif\x00\x00MM"), 0, 42, 0, 0, 0, 8, 0, 1, 0x87, 0x69, 0, 4, 0, 0, 0, 1, 0, 0, 0, 26, 0, 0, 0, 0)
	b = append(b, 0, 1, 0x90, 0x03, 0, 2, 0, 0, 0, 20, 0, 0, 0, 44, 0, 0, 0, 0)
	b = append(append(b, taken...), 0)
	out := be.AppendUint16([]byte{0xFF, 0xD8, 0xFF, 0xE1}, uint16(len(b)+2))
	return append(append(out, b...), itJPEG[2:]...)
}

/*
vlogFlow is a vlog against Postgres (T-128): a review with no postType is a store review; a vlog
needs no dish and keeps its places in order; the time a photo was taken is kept and one without it
is null; the type changes with the place going along and the analyses forgotten, and is refused
while a draft is made and once one is there. All places are made up and no model is called.
*/
func vlogFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, call userCall, owner string) {
	t.Helper()
	type place struct {
		Name string `json:"name"`
	}
	var got struct {
		Data struct {
			ReviewID string           `json:"reviewId"`
			PostType string           `json:"postType"`
			Menus    []map[string]any `json:"menus"`
			Place    *place           `json:"place"`
			Places   []place          `json:"places"`
		} `json:"data"`
	}
	old := call(owner, "USER", http.MethodPost, "/review/reviews", map[string]any{"storeName": "지어낸 식당", "points": []string{"가상 국수"},
		"menus": itMenus, "conceptId": itSeedConcept}, http.StatusCreated)
	if !strings.Contains(old, `"postType":"REVIEW"`) || !strings.Contains(old, `"places":[]`) {
		t.Fatalf("a request without postType = %s", old)
	}
	harbor := map[string]string{"name": "지어낸 항구", "roadAddress": "지어낸시 가상구 지어낸로 12"}
	cafe := map[string]string{"name": "가상 카페", "address": "지어낸시 허구구 가상동 7-1"}
	body := map[string]any{"postType": "VLOG", "storeName": "가상 항구에서 보낸 하루", "points": []string{"바람이 셌다"}, "conceptId": itSeedConcept,
		"places": []any{harbor, cafe}}
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", body, http.StatusCreated), &got)
	if d := got.Data; d.PostType != "VLOG" || len(d.Menus) != 0 || d.Place != nil || len(d.Places) != 2 || d.Places[1].Name != "가상 카페" {
		t.Fatalf("created = %+v", d)
	}
	id := got.Data.ReviewID
	r := "/review/reviews/" + id
	if list := call(owner, "USER", http.MethodGet, "/review/reviews", nil, http.StatusOK); !strings.Contains(list, `"postType":"VLOG"`) {
		t.Fatalf("the list has no postType: %s", list)
	}
	call(owner, "USER", http.MethodPost, r+"/photos", []itFile{{"a.jpg", itTakenJPEG("2026:05:17 23:50:00")}, {"b.jpg", itTakenJPEG("0000:00:00 00:00:00")}, {"c.png", itPNG}},
		http.StatusCreated)
	var taken string
	if err := pool.QueryRow(ctx, `SELECT string_agg(coalesce(to_char(taken_at, 'YYYY-MM-DD HH24:MI:SS'), '-'), ' ' ORDER BY sort_order)
		FROM yu_review_photo WHERE review_id = $1`, id).Scan(&taken); err != nil || taken != "2026-05-17 23:50:00 - -" {
		t.Fatalf("taken_at = %q, %v", taken, err)
	}
	detail := call(owner, "USER", http.MethodGet, r, nil, http.StatusOK)
	if strings.Count(detail, `"takenAt":"2026-05-17T23:50:00"`) != 1 || strings.Count(detail, `"takenAt":null`) != 2 {
		t.Fatalf("the photos of a review say when they were taken, or null: %s", detail)
	}

	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, id); err != nil {
			t.Fatal(err)
		}
	}
	patch := func(body map[string]any, want int) string {
		t.Helper()
		return call(owner, "USER", http.MethodPatch, r, body, want)
	}
	toReview := map[string]any{"postType": "REVIEW", "menus": itMenus}
	if !strings.Contains(patch(toReview, http.StatusConflict), "REVIEW047") {
		t.Fatal("two places must answer REVIEW047")
	}
	patch(map[string]any{"places": []any{cafe}}, http.StatusOK)
	exec(`UPDATE yu_review_photo SET analysis = '{"kind":"other","postType":"VLOG"}', analysis_at = now() WHERE review_id = $1`)
	exec(`UPDATE yu_review SET drafting_yn = 'Y' WHERE review_id = $1`)
	if !strings.Contains(patch(toReview, http.StatusConflict), "REVIEW046") {
		t.Fatal("while a draft is made the type stays")
	}
	exec(`UPDATE yu_review SET drafting_yn = 'N' WHERE review_id = $1`)
	exec(`INSERT INTO yu_review_draft (draft_id, review_id, version, title, blocks, editor_report, style_guide_version)
		VALUES ('01JITVLOGDRAFT000000000001', $1, 1, '지어낸 초안', '[]', '{}', 1)`)
	if !strings.Contains(patch(toReview, http.StatusConflict), "REVIEW046") {
		t.Fatal("with a draft the type stays")
	}
	exec(`UPDATE yu_review_draft SET deleted_yn = 'Y' WHERE review_id = $1`)
	decode(t, patch(toReview, http.StatusOK), &got)
	if d := got.Data; d.PostType != "REVIEW" || d.Place == nil || d.Place.Name != "가상 카페" || len(d.Places) != 0 {
		t.Fatalf("back to a store review = %+v", d)
	}
	var analysed int
	if err := pool.QueryRow(ctx, `SELECT count(analysis) + count(analysis_at) FROM yu_review_photo WHERE review_id = $1`, id).Scan(&analysed); err != nil || analysed != 0 {
		t.Fatalf("analyses left after the change = %d, %v", analysed, err)
	}
}

/*
TestIntegrationVlogMigration migrates to 00020 with a made-up review and photo, checks that 00021
makes the review a store review with no places and the photo's time NULL, holds the types and at
most ten places, goes down with a vlog in it (its first place stays) and up again.
*/
func TestIntegrationVlogMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_vlog")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 20); err != nil {
		t.Fatal(err)
	}
	const id, photoID = "01JITVLOG00000000000000001", "01JITVLOGPHOTO000000000001"
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ($1, 'u', '지어낸')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review_photo (photo_id, review_id, sort_order, object_key, original_name, content_type, file_size)
		VALUES ($1, $2, 1, 'reviews/x/y', 'a.jpg', 'image/jpeg', 10)`, photoID, id); err != nil {
		t.Fatal(err)
	}
	set := func(column, v string) error {
		_, err := pool.Exec(ctx, `UPDATE yu_review SET `+column+` = $2 WHERE review_id = $1`, id, v)
		return err
	}
	ten := `[` + strings.TrimSuffix(strings.Repeat(`{"name":"지어낸 항구"},`, 10), ",") + `]`
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 21); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		var postType, places string
		var untimed bool
		if err := pool.QueryRow(ctx, `SELECT r.post_type, r.places::text, p.taken_at IS NULL FROM yu_review r JOIN yu_review_photo p USING (review_id)
			WHERE r.review_id = $1`, id).Scan(&postType, &places, &untimed); err != nil || postType != "REVIEW" || places != "[]" || !untimed {
			t.Fatalf("up %d: an old review = %s %s %v, %v", round, postType, places, untimed, err)
		}
		for _, bad := range [][2]string{{"post_type", "vlog"}, {"post_type", ""}, {"places", "{}"}, {"places", "null"},
			{"places", strings.Replace(ten, "[", `[{"name":"하나 더"},`, 1)}} {
			if err := set(bad[0], bad[1]); err == nil {
				t.Fatalf("up %d: %s = %s must be rejected", round, bad[0], bad[1])
			}
		}
		for _, ok := range [][2]string{{"post_type", "VLOG"}, {"places", ten}} {
			if err := set(ok[0], ok[1]); err != nil {
				t.Fatalf("up %d: %s: %v", round, ok[0], err)
			}
		}
		if _, err := p.DownTo(ctx, 20); err != nil {
			t.Fatalf("00021 must go down cleanly: %v", err)
		}
		var columns int
		var place *string
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_name IN ('yu_review', 'yu_review_photo')
			AND column_name IN ('post_type', 'places', 'taken_at')`).Scan(&columns); err != nil || columns != 0 {
			t.Fatalf("down %d: columns = %d, %v", round, columns, err)
		}
		if err := pool.QueryRow(ctx, `SELECT place->>'name' FROM yu_review WHERE review_id = $1`, id).Scan(&place); err != nil || place == nil || *place != "지어낸 항구" {
			t.Fatalf("down %d: the first place = %v, %v", round, place, err)
		}
	}
}
