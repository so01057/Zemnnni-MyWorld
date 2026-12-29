package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

type everyoneIsMember struct{}

func (everyoneIsMember) IsMember(context.Context, string) (bool, error) { return true, nil }

/*
TestIntegrationRequestKey makes reviews with request keys against a real Postgres: no key makes one
each time, the same key makes one (201, then 200 with the same id), many at the same time make one,
an insert that waits on an uncommitted one takes that one, another owner's same key is their own,
and a deleted review frees its key. Made-up values, no Claude call.
*/
func TestIntegrationRequestKey(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_request_key")
	if _, err := Prepare(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := reviews.NewRepository(pool)
	svc := reviews.NewService(ctx, repo, objectstore.NewLocal(t.TempDir()), nil, nil, BasePath+"/review", reviews.DraftSettings{},
		func(int, post.Post) string { return "" })
	mux := chi.NewRouter()
	mux.Route(BasePath+"/review", reviews.NewHandler(svc, everyoneIsMember{}).Routes)
	srv := httptest.NewServer(authheader.Optional(mux))
	defer srv.Close()
	call := userCaller(t, srv.URL)

	const owner, stranger = "user-key-owner", "user-key-stranger"
	create := func(user string, key any, want int) string {
		t.Helper()
		body := map[string]any{"storeName": "지어낸 식당", "points": []string{"가상 국수"}, "menus": itMenus, "conceptId": itSeedConcept}
		if key != nil {
			body["requestKey"] = key
		}
		var made struct {
			Data itReview `json:"data"`
		}
		out := call(user, "USER", http.MethodPost, "/review/reviews", body, want)
		if want < 300 && strings.Contains(out, "requestKey") {
			t.Fatalf("the answer must not carry the key: %s", out)
		}
		decode(t, out, &made)
		return made.Data.ReviewID
	}
	rows := func(user string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_review WHERE owner_user_id = $1`, user).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if a, b := create(owner, nil, http.StatusCreated), create(owner, nil, http.StatusCreated); a == b || rows(owner) != 2 {
		t.Fatalf("no key makes one each time: %s %s, %d rows", a, b, rows(owner))
	}

	key := strings.Repeat("k", 20)
	first := create(owner, key, http.StatusCreated)
	if again := create(owner, key, http.StatusOK); again != first || rows(owner) != 3 {
		t.Fatalf("the same key = %s, want %s; %d rows", again, first, rows(owner))
	}
	if other := create(stranger, key, http.StatusCreated); other == first || rows(stranger) != 1 {
		t.Fatalf("another owner's same key = %s, %d rows", other, rows(stranger))
	}
	create(owner, key[:15], http.StatusBadRequest)

	call(owner, "USER", http.MethodDelete, "/review/reviews/"+first, nil, http.StatusOK)
	if anew := create(owner, key, http.StatusCreated); anew == first {
		t.Fatal("a deleted review must free its key")
	}

	input := func(key string) reviews.Input {
		name, concept := "지어낸 식당", itSeedConcept
		return reviews.Input{StoreName: &name, Points: &[]string{"가상 국수"}, Menus: &[]blocks.Menu{{Name: "가상 국수"}}, ConceptID: &concept,
			RequestKey: []byte(`"` + key + `"`)}
	}
	type result struct {
		id   string
		made bool
		err  error
	}

	const racer, n = "user-key-racer", 16
	for round := range 5 {
		k := strings.Repeat("r", 16+round)
		got := make([]result, n)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range got {
			wg.Go(func() {
				<-start
				r, made, err := svc.Create(ctx, reviews.Actor{ID: racer}, input(k))
				got[i] = result{r.ReviewID, made, err}
			})
		}
		close(start)
		wg.Wait()
		made := 0
		for _, g := range got {
			if g.err != nil || g.id != got[0].id {
				t.Fatalf("round %d: %+v, want no error and one id", round, got)
			}
			if g.made {
				made++
			}
		}
		if made != 1 || rows(racer) != round+1 {
			t.Fatalf("round %d: made %d, %d rows, want one more", round, made, rows(racer))
		}
	}

	/* The first request is saved but not committed: the second waits on the index, then takes the first one's review. */
	const waiter, held = "user-key-waiter", "01JITREQUESTKEYHELD0000001"
	k := strings.Repeat("w", 16)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name, create_dt, modify_dt, request_key)
		VALUES ($1, $2, '먼저', now(), now(), $3)`, held, waiter, k); err != nil {
		t.Fatal(err)
	}
	done := make(chan result, 1)
	go func() {
		r, made, err := svc.Create(ctx, reviews.Actor{ID: waiter}, input(k))
		done <- result{r.ReviewID, made, err}
	}()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var waiting bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted AND transactionid = pg_current_xact_id()::xid)`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the second insert never waited on the first")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if g := <-done; g.err != nil || g.made || g.id != held || rows(waiter) != 1 {
		t.Fatalf("the waiting request = %+v, %d rows, want %s", g, rows(waiter), held)
	}
}

/*
TestIntegrationRequestKeyMigration migrates to 00022 with made-up reviews in it, checks that 00023
adds request_key as NULL and lets one owner hold a key once, that down takes the index and the
column and leaves the reviews, and that up runs again.
*/
func TestIntegrationRequestKeyMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_request_key_mig")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 22); err != nil {
		t.Fatal(err)
	}
	const one, two, theirs = "01JITREQUESTKEY00000000001", "01JITREQUESTKEY00000000002", "01JITREQUESTKEY00000000003"
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name)
		VALUES ($1, 'u', '지어낸'), ($2, 'u', '지어낸'), ($3, 'v', '지어낸')`, one, two, theirs); err != nil {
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
		columns = `SELECT count(*) FROM information_schema.columns WHERE table_name = 'yu_review' AND column_name = 'request_key'`
		indexes = `SELECT count(*) FROM pg_indexes WHERE indexname = 'uq_yu_review_owner_user_id_request_key'`
	)
	key := strings.Repeat("m", 64)
	set := func(id string) error {
		_, err := pool.Exec(ctx, `UPDATE yu_review SET request_key = $2 WHERE review_id = $1`, id, key)
		return err
	}
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 23); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if count(columns) != 1 || count(indexes) != 1 || count(`SELECT count(*) FROM yu_review WHERE request_key IS NULL`) != 3 {
			t.Fatalf("up %d: the old reviews must stay with no key", round)
		}
		for _, id := range []string{one, theirs} {
			if err := set(id); err != nil {
				t.Fatalf("up %d: each owner may hold the key: %v", round, err)
			}
		}
		if err := set(two); err == nil {
			t.Fatalf("up %d: one owner must not hold a key twice", round)
		}
		if _, err := p.DownTo(ctx, 22); err != nil {
			t.Fatalf("00023 must go down cleanly: %v", err)
		}
		if count(columns) != 0 || count(indexes) != 0 || count(`SELECT count(*) FROM yu_review`) != 3 {
			t.Fatalf("down %d: the column and the index go, the reviews stay", round)
		}
	}
}
