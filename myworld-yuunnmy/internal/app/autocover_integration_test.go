package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/*
TestIntegrationDraftAutoCoverMigration migrates to 00025 with a made-up draft that has a cover and
one that has none, checks that 00026 fills in nothing and keeps the cover, that the column takes the
id of a photo that does not exist, that down drops the column and keeps the cover, and that up runs
again.
*/
func TestIntegrationDraftAutoCoverMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_auto_cover_migration")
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
		var filled, kept int
		if err := pool.QueryRow(ctx, `SELECT count(auto_cover_photo_id), count(cover_photo_id) FROM yu_review_draft`).Scan(&filled, &kept); err != nil {
			t.Fatal(err)
		}
		if filled != 0 || kept != 1 {
			t.Fatalf("up %d: %d filled in, %d covers; want 0 and 1", round, filled, kept)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review_draft SET auto_cover_photo_id = 'gone' WHERE draft_id = 'without'`); err != nil {
			t.Fatalf("up %d: a deleted photo's id stays: %v", round, err)
		}
		if _, err := p.DownTo(ctx, 25); err != nil {
			t.Fatalf("00026 must go down cleanly: %v", err)
		}
		var columns, covers int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM information_schema.columns
				WHERE table_name = 'yu_review_draft' AND column_name = 'auto_cover_photo_id'),
			(SELECT count(*) FROM yu_review_draft WHERE cover_photo_id = 'p')`).Scan(&columns, &covers); err != nil || columns != 0 || covers != 1 {
			t.Fatalf("down %d: columns %d, covers %d, %v", round, columns, covers, err)
		}
	}
}

/*
TestIntegrationDraftAutoCover keeps who decided the cover through a real Postgres and a whole server
with a fake Claude: the server's pick, the owner's edits and deleted photos, and drafts written the
way a server without auto_cover_photo_id writes them (plain SQL here), each followed into the next
version made from feedback. A cover the owner picked never changes by itself.
*/
func TestIntegrationDraftAutoCover(t *testing.T) {
	ctx := context.Background()
	pool := stopDatabase(t, ctx, "myworld_yuunnmy_it_auto_cover")
	s := startServer(t, pool, t.TempDir())
	s.claude.open()
	svc := s.svc.Reviews

	/* world is a review with a first draft: dish and other show the ordered dish, plain shows none. */
	type world struct{ id, dish, other, plain string }
	begin := func() world {
		t.Helper()
		w := world{id: readyReview(t, ctx, s)}
		ps, err := svc.Photos(ctx, itStopOwner, w.id)
		if err != nil || len(ps) != 3 {
			t.Fatalf("photos = %v, %v", ps, err)
		}
		w.dish, w.other, w.plain = ps[0].PhotoID, ps[1].PhotoID, ps[2].PhotoID
		for id, body := range map[string]reviews.PhotoInput{
			w.dish:  {Kind: json.RawMessage(`"food"`), Menu: json.RawMessage(`"가상 국수"`)},
			w.other: {Kind: json.RawMessage(`"food"`), Menu: json.RawMessage(`"가상 국수"`)},
			w.plain: {Kind: json.RawMessage(`"exterior"`)},
		} {
			if _, err := svc.UpdatePhoto(ctx, itStopOwner, w.id, id, body); err != nil {
				t.Fatal(err)
			}
		}
		startDraft(t, ctx, s, w.id)
		svc.Wait()
		return w
	}
	want := func(step string, w world, version int, cover, by string) {
		t.Helper()
		one, err := svc.Draft(ctx, itStopOwner, w.id, version)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		list, err := svc.Drafts(ctx, itStopOwner, w.id)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		seen := 0
		for _, d := range append(list, one) {
			if d.Version != version {
				continue
			}
			seen++
			var view struct{ CoverPhotoID, CoverBy string }
			raw, err := json.Marshal(d)
			if err == nil {
				err = json.Unmarshal(raw, &view)
			}
			if err != nil || view.CoverPhotoID != cover || view.CoverBy != by {
				t.Fatalf("%s: cover %q by %q, %v; want %q by %q", step, view.CoverPhotoID, view.CoverBy, err, cover, by)
			}
		}
		if seen != 2 {
			t.Fatalf("%s: version %d is in the list and alone, seen %d", step, version, seen)
		}
	}
	put := func(w world, version int, cover string) {
		t.Helper()
		d, err := svc.Draft(ctx, itStopOwner, w.id, version)
		if err != nil {
			t.Fatal(err)
		}
		in := reviews.DraftInput{Title: d.Title, Blocks: d.Blocks}
		switch cover {
		case "":
		case "null":
			in.CoverPhotoID = json.RawMessage(cover)
		default:
			in.CoverPhotoID = json.RawMessage(`"` + cover + `"`)
		}
		if _, err := svc.UpdateDraft(ctx, itStopOwner, w.id, version, in); err != nil {
			t.Fatal(err)
		}
	}
	revise := func(w world, from int) {
		t.Helper()
		if _, err := svc.ReviseDraft(ctx, itStopOwner, w.id, from, reviews.FeedbackInput{Feedback: "조금 짧게 써 주세요"}); err != nil {
			t.Fatal(err)
		}
		svc.Wait()
	}
	/* oldPut is an older server's edit of the cover: it does not know auto_cover_photo_id. */
	oldPut := func(w world, version int, cover *string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE yu_review_draft SET cover_photo_id = $3 WHERE review_id = $1 AND version = $2`, w.id, version, cover); err != nil {
			t.Fatal(err)
		}
	}
	/* oldVersion makes the version look written by an older server: the cover is kept, auto_cover_photo_id is not. */
	oldVersion := func(w world, version int) {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE yu_review_draft SET auto_cover_photo_id = NULL WHERE review_id = $1 AND version = $2`, w.id, version); err != nil {
			t.Fatal(err)
		}
	}
	const auto, byOwner = reviews.CoverAuto, reviews.CoverOwner

	w := begin()
	want("the first draft", w, 1, w.dish, auto)
	revise(w, 1)
	want("the next version keeps the server's", w, 2, w.dish, auto)
	put(w, 2, w.plain)
	want("the owner's photo", w, 2, w.plain, byOwner)
	revise(w, 2)
	want("the next version keeps the owner's", w, 3, w.plain, byOwner)
	put(w, 3, w.dish)
	want("the server's photo picked by hand", w, 3, w.dish, byOwner)
	put(w, 3, "null")
	want("taken off", w, 3, "", byOwner)
	if err := svc.DeletePhoto(ctx, itStopOwner, w.id, w.dish); err != nil {
		t.Fatal(err)
	}
	want("the photo taken off was deleted", w, 3, "", byOwner)
	want("the deleted photo was the cover", w, 1, "", "")
	if _, err := svc.DeleteDraft(ctx, itStopOwner, w.id, 2); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_review_draft WHERE review_id = $1 AND version = 2
		AND (cover_photo_id IS NOT NULL OR auto_cover_photo_id IS NOT NULL)`, w.id).Scan(&left); err != nil || left != 0 {
		t.Fatalf("a deleted version keeps no cover: %d, %v", left, err)
	}

	w = begin()
	put(w, 1, w.plain)
	oldVersion(w, 1)
	want("an older server's version with the owner's photo", w, 1, w.plain, byOwner)
	put(w, 1, "")
	want("only the text saved after it", w, 1, w.plain, byOwner)
	revise(w, 1)
	want("the owner's photo after an older server's version", w, 2, w.plain, byOwner)

	w = begin()
	oldPut(w, 1, &w.other)
	want("another photo picked on an older server", w, 1, w.other, byOwner)
	revise(w, 1)
	want("the next version keeps it", w, 2, w.other, byOwner)
	oldPut(w, 1, &w.plain)
	revise(w, 1)
	want("a photo of no dish picked on an older server", w, 3, w.plain, byOwner)
	oldPut(w, 1, nil)
	want("taken off on an older server", w, 1, "", byOwner)
	revise(w, 1)
	want("the next version leaves it off", w, 4, "", byOwner)

	w = begin()
	if _, err := pool.Exec(ctx, `UPDATE yu_review_draft SET cover_photo_id = NULL, auto_cover_photo_id = NULL WHERE review_id = $1`, w.id); err != nil {
		t.Fatal(err)
	}
	want("a draft the server never picked for", w, 1, "", "")
	put(w, 1, w.plain)
	put(w, 1, "null")
	want("picked and taken off", w, 1, "", byOwner)
	revise(w, 1)
	want("the next version leaves it off too", w, 2, "", byOwner)
}
