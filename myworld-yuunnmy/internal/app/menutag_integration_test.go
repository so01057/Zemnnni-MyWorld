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

/*
photoMenuFlow is the photo menu tag against Postgres: PATCH sets a dish of the review or "__none__",
refuses a dish the review did not order with 400 on menu, keeps both fields when their key is left
out and clears with null; the photo list and the review carry menu; changing the menus clears the
tags of dishes gone in the same request; a confirmed review answers 409. All dishes are made up.
*/
func photoMenuFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, call userCall, owner string) {
	t.Helper()
	type photo struct {
		PhotoID string  `json:"photoId"`
		Caption *string `json:"caption"`
		Menu    *string `json:"menu"`
	}
	var made struct {
		Data struct {
			ReviewID string  `json:"reviewId"`
			Photos   []photo `json:"photos"`
		} `json:"data"`
	}
	menus := []map[string]string{{"name": "지어낸 짬뽕"}, {"name": "지어낸 짬뽕탕"}}
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", map[string]any{"storeName": "지어낸 중식당", "points": []string{"가상 포인트"},
		"menus": menus, "conceptId": itSeedConcept}, http.StatusCreated), &made)
	r := "/review/reviews/" + made.Data.ReviewID
	var up struct {
		Data []photo `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodPost, r+"/photos", []itFile{{"a.jpg", itJPEG}, {"b.png", itPNG}}, http.StatusCreated), &up)
	if len(up.Data) != 2 || up.Data[0].Menu != nil || !strings.Contains(call(owner, "USER", http.MethodGet, r, nil, http.StatusOK), `"menu":null`) {
		t.Fatalf("a new photo has no tag: %+v", up.Data)
	}
	a, b := r+"/photos/"+up.Data[0].PhotoID, r+"/photos/"+up.Data[1].PhotoID
	var one struct {
		Data photo `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodPatch, a, map[string]any{"caption": "국물", "menu": "지어낸 짬뽕탕"}, http.StatusOK), &one)
	if one.Data.Menu == nil || *one.Data.Menu != "지어낸 짬뽕탕" || one.Data.Caption == nil || *one.Data.Caption != "국물" {
		t.Fatalf("set = %+v", one.Data)
	}
	decode(t, call(owner, "USER", http.MethodPatch, a, map[string]any{"caption": "붉은 국물"}, http.StatusOK), &one)
	if one.Data.Menu == nil || *one.Data.Menu != "지어낸 짬뽕탕" {
		t.Fatalf("no menu key keeps the tag: %+v", one.Data)
	}
	decode(t, call(owner, "USER", http.MethodPatch, b, map[string]any{"menu": "__none__"}, http.StatusOK), &one)
	if one.Data.Menu == nil || *one.Data.Menu != "__none__" {
		t.Fatalf("no menu = %+v", one.Data)
	}
	for _, bad := range []any{"지어낸 볶음밥", "짬뽕", 3} {
		if !strings.Contains(call(owner, "USER", http.MethodPatch, b, map[string]any{"menu": bad}, http.StatusBadRequest), `"menu"`) {
			t.Fatalf("menu %v must be 400 on menu", bad)
		}
	}
	decode(t, call(owner, "USER", http.MethodPatch, b, map[string]any{"menu": nil}, http.StatusOK), &one)
	if one.Data.Menu != nil {
		t.Fatalf("null clears: %+v", one.Data)
	}
	decode(t, call(owner, "USER", http.MethodPatch, b, map[string]any{"menu": "지어낸 짬뽕"}, http.StatusOK), &one)

	call(owner, "USER", http.MethodPatch, r, map[string]any{"menus": []map[string]string{{"name": "지어낸 짬뽕탕"}, {"name": "가상 탕수육"}}}, http.StatusOK)
	tags := func() map[string]*string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT photo_id, menu_tag FROM yu_review_photo WHERE review_id = $1`, made.Data.ReviewID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]*string{}
		for rows.Next() {
			var id string
			var tag *string
			if err := rows.Scan(&id, &tag); err != nil {
				t.Fatal(err)
			}
			out[id] = tag
		}
		return out
	}
	got := tags()
	if a := got[up.Data[0].PhotoID]; a == nil || *a != "지어낸 짬뽕탕" || got[up.Data[1].PhotoID] != nil {
		t.Fatalf("a dish gone clears its tag, a dish kept keeps it: %v", got)
	}
	decode(t, call(owner, "USER", http.MethodPatch, b, map[string]any{"menu": "__none__"}, http.StatusOK), &one)
	call(owner, "USER", http.MethodPatch, r, map[string]any{"menus": []map[string]string{{"name": "가상 탕수육"}}}, http.StatusOK)
	decode(t, call(owner, "USER", http.MethodGet, r, nil, http.StatusOK), &made)
	if len(made.Data.Photos) != 2 || made.Data.Photos[0].Menu != nil || made.Data.Photos[1].Menu == nil || *made.Data.Photos[1].Menu != "__none__" {
		t.Fatalf("the review answers the tags, no menu stays: %+v", made.Data.Photos)
	}
	photoAnalysisFlow(t, ctx, pool, call, owner, r, up.Data[0].PhotoID)

	if _, err := pool.Exec(ctx, `UPDATE yu_review SET status = 'CONFIRMED' WHERE review_id = $1`, made.Data.ReviewID); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(call(owner, "USER", http.MethodPatch, a, map[string]any{"menu": "가상 탕수육"}, http.StatusConflict), "REVIEW012") {
		t.Fatal("a confirmed review's photo tag must answer 409 REVIEW012")
	}
	if !strings.Contains(call(owner, "USER", http.MethodPost, r+"/photos/analyze", nil, http.StatusConflict), "REVIEW012") {
		t.Fatal("a confirmed review must refuse a new analysis with 409 REVIEW012")
	}
}

/*
photoAnalysisFlow is the photo analysis columns against Postgres (T-40bk): PATCH sets and clears the
owner's kind and use, refuses other values with 400, and answers the analysis and the effective kind
and dish; a dish the menus drop leaves the stored analysis in the same request. The analysis is
written straight to the table with made-up values: no model is called.
*/
func photoAnalysisFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, call userCall, owner, r, photoID string) {
	t.Helper()
	if _, err := pool.Exec(ctx, `UPDATE yu_review_photo SET menu_tag = NULL, analysis = $2, analysis_at = now() WHERE photo_id = $1`, photoID,
		[]byte(`{"kind":"food","menu":"가상 탕수육","confidence":0.9,"score":4,"note":"지어낸 한 줄"}`)); err != nil {
		t.Fatal(err)
	}
	type photo struct {
		Kind     *string `json:"kind"`
		Use      *string `json:"use"`
		Analysis *struct {
			Kind  string  `json:"kind"`
			Menu  *string `json:"menu"`
			Score int     `json:"score"`
		} `json:"analysis"`
		AnalysisAt *string `json:"analysisAt"`
		Effective  struct {
			Kind   *string `json:"kind"`
			KindBy string  `json:"kindBy"`
			Menu   *string `json:"menu"`
			MenuBy string  `json:"menuBy"`
		} `json:"effective"`
	}
	var one struct {
		Data photo `json:"data"`
	}
	p := r + "/photos/" + photoID
	decode(t, call(owner, "USER", http.MethodPatch, p, map[string]any{"kind": "interior", "use": "OUT"}, http.StatusOK), &one)
	if one.Data.Kind == nil || *one.Data.Kind != "interior" || one.Data.Use == nil || *one.Data.Use != "OUT" || one.Data.Analysis == nil ||
		one.Data.AnalysisAt == nil || *one.Data.Effective.Kind != "interior" || one.Data.Effective.KindBy != "owner" || one.Data.Effective.Menu != nil {
		t.Fatalf("set kind and use = %+v", one.Data)
	}
	decode(t, call(owner, "USER", http.MethodPatch, p, map[string]any{"kind": nil, "use": "IN"}, http.StatusOK), &one)
	if one.Data.Kind != nil || *one.Data.Use != "IN" || *one.Data.Effective.Kind != "food" || *one.Data.Effective.Menu != "가상 탕수육" ||
		one.Data.Effective.MenuBy != "analysis" {
		t.Fatalf("null frees the kind = %+v", one.Data)
	}
	for _, bad := range []map[string]any{{"kind": "dessert"}, {"use": "MAYBE"}} {
		if !strings.Contains(call(owner, "USER", http.MethodPatch, p, bad, http.StatusBadRequest), "COMMON400") {
			t.Fatalf("%v must be 400", bad)
		}
	}
	call(owner, "USER", http.MethodPatch, r, map[string]any{"menus": []map[string]string{{"name": "가상 짜장"}}}, http.StatusOK)
	var menu *string
	if err := pool.QueryRow(ctx, `SELECT analysis->>'menu' FROM yu_review_photo WHERE photo_id = $1`, photoID).Scan(&menu); err != nil || menu != nil {
		t.Fatalf("a dish gone from the menus must leave the analysis: %v %v", menu, err)
	}
}

/*
TestIntegrationPhotoMenuTagMigration migrates to 00012 with a made-up review and photo, checks that
00013 adds menu_tag as NULL with its length CHECK (1 to 100 characters), that down drops it, and
that up runs again.
*/
func TestIntegrationPhotoMenuTagMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_menu_tag")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 12); err != nil {
		t.Fatal(err)
	}
	const id, photoID = "01JITMENUTAG00000000000001", "01JITMENUTAGPHOTO000000001"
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
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'yu_review_photo' AND column_name = 'menu_tag'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	set := func(v any) error {
		_, err := pool.Exec(ctx, `UPDATE yu_review_photo SET menu_tag = $2 WHERE photo_id = $1`, photoID, v)
		return err
	}
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 13); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if columns() != 1 {
			t.Fatalf("up %d: no menu_tag", round)
		}
		var tag *string
		if err := pool.QueryRow(ctx, `SELECT menu_tag FROM yu_review_photo WHERE photo_id = $1`, photoID).Scan(&tag); err != nil || tag != nil {
			t.Fatalf("up %d: an old photo has no tag: %v %v", round, tag, err)
		}
		for _, good := range []any{"__none__", "지어낸 짬뽕탕", strings.Repeat("가", 100), nil} {
			if err := set(good); err != nil {
				t.Fatalf("up %d: %v must fit: %v", round, good, err)
			}
		}
		for _, bad := range []string{"", strings.Repeat("가", 101)} {
			if err := set(bad); err == nil {
				t.Fatalf("up %d: a tag of %d characters must be rejected", round, len([]rune(bad)))
			}
		}
		if err := set("지어낸 짬뽕탕"); err != nil {
			t.Fatal(err)
		}
		if _, err := p.DownTo(ctx, 12); err != nil {
			t.Fatalf("00013 must go down cleanly: %v", err)
		}
		if columns() != 0 {
			t.Fatalf("down %d: menu_tag is still there", round)
		}
	}
}
