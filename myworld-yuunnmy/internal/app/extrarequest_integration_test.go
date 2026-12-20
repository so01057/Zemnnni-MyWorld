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

/* itExtraRequest is a made-up extra request: no real shop or fact. */
const itExtraRequest = "주차 되는지 찾아서 한 줄 넣어줘\n웨이팅 팁 강조"

/*
extraRequestFlow is the review's extra request against Postgres: POST keeps it, a request over
1000 characters answers 400, no key keeps it, null clears it and a confirmed review answers 409.
*/
func extraRequestFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, call userCall, owner string) {
	t.Helper()
	review := func(x any) map[string]any {
		return map[string]any{"storeName": "지어낸 식당", "points": []string{"가상 국수"}, "menus": itMenus, "conceptId": itSeedConcept, "extraRequest": x}
	}
	call(owner, "USER", http.MethodPost, "/review/reviews", review(strings.Repeat("가", 1001)), http.StatusBadRequest)
	var made struct {
		Data struct {
			ReviewID     string  `json:"reviewId"`
			ExtraRequest *string `json:"extraRequest"`
		} `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", review(" "+itExtraRequest+" "), http.StatusCreated), &made)
	if made.Data.ExtraRequest == nil || *made.Data.ExtraRequest != itExtraRequest {
		t.Fatalf("created request = %v", made.Data.ExtraRequest)
	}
	stored := func() *string {
		t.Helper()
		var v *string
		if err := pool.QueryRow(ctx, `SELECT extra_request FROM yu_review WHERE review_id = $1`, made.Data.ReviewID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	r := "/review/reviews/" + made.Data.ReviewID
	decode(t, call(owner, "USER", http.MethodPatch, r, map[string]any{"storeName": "새 이름"}, http.StatusOK), &made)
	if v := stored(); v == nil || *v != itExtraRequest || made.Data.ExtraRequest == nil {
		t.Fatalf("no key keeps the request: %v", v)
	}
	decode(t, call(owner, "USER", http.MethodPatch, r, map[string]any{"extraRequest": nil}, http.StatusOK), &made)
	if v := stored(); v != nil || made.Data.ExtraRequest != nil {
		t.Fatalf("null clears the request: %v", v)
	}
	if _, err := pool.Exec(ctx, `UPDATE yu_review SET status = 'CONFIRMED' WHERE review_id = $1`, made.Data.ReviewID); err != nil {
		t.Fatal(err)
	}
	call(owner, "USER", http.MethodPatch, r, map[string]any{"extraRequest": "확정 뒤 요청"}, http.StatusConflict)
}

/*
TestIntegrationExtraRequestMigration migrates to 00015 (or the last one before 00016) with a review
in it, checks that 00016 adds extra_request as NULL with its length CHECK (1 to 1000 characters),
that down drops it, and that up runs again.
*/
func TestIntegrationExtraRequestMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_extra_request")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 15); err != nil {
		t.Fatal(err)
	}
	const id = "01JITEXTRAREQUEST000000001"
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ($1, 'u', '지어낸')`, id); err != nil {
		t.Fatal(err)
	}
	columns := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'yu_review' AND column_name = 'extra_request'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	set := func(v any) error {
		_, err := pool.Exec(ctx, `UPDATE yu_review SET extra_request = $2 WHERE review_id = $1`, id, v)
		return err
	}
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 16); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if columns() != 1 {
			t.Fatalf("up %d: no extra_request", round)
		}
		var x *string
		if err := pool.QueryRow(ctx, `SELECT extra_request FROM yu_review WHERE review_id = $1`, id).Scan(&x); err != nil || x != nil {
			t.Fatalf("up %d: an old review has no request: %v %v", round, x, err)
		}
		for _, ok := range []string{itExtraRequest, strings.Repeat("가", 1000)} {
			if err := set(ok); err != nil {
				t.Fatalf("up %d: %d characters fit: %v", round, len([]rune(ok)), err)
			}
		}
		for _, bad := range []string{"", strings.Repeat("가", 1001)} {
			if err := set(bad); err == nil {
				t.Fatalf("up %d: a request of %d characters must be rejected", round, len([]rune(bad)))
			}
		}
		if err := set(nil); err != nil {
			t.Fatal(err)
		}
		if err := set(itExtraRequest); err != nil {
			t.Fatal(err)
		}
		if _, err := p.DownTo(ctx, 15); err != nil {
			t.Fatalf("00016 must go down cleanly: %v", err)
		}
		if columns() != 0 {
			t.Fatalf("down %d: extra_request is still there", round)
		}
	}
}
