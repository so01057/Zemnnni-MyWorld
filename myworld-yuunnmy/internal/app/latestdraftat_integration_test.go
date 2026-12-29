package app

import (
	"context"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

/*
TestIntegrationLatestDraftAt reads latestDraftAt from a real Postgres, one list query and one single
read: no draft is null, a saved version sets it, an owner edit and the confirm leave it, and a newer
version moves it forward. Made-up review, no Claude call. The name starts with TestIntegration so
verify:e2e's -run filter picks it up.
*/
func TestIntegrationLatestDraftAt(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_latestdraft_it")
	if _, err := Prepare(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := reviews.NewRepository(pool)
	const id, owner = "01JTESTREVIEWLATEST0000001", "user-test"
	if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: id, OwnerUserID: owner, Status: reviews.StatusUploaded,
		StoreName: "지어낸 가게", SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	latest := func(step string) *time.Time {
		t.Helper()
		list, err := repo.Reviews(ctx, owner, nil)
		if err != nil || len(list) != 1 {
			t.Fatalf("%s: list = %+v, %v", step, list, err)
		}
		one, err := repo.Review(ctx, id)
		if err != nil || one == nil {
			t.Fatalf("%s: review = %v, %v", step, one, err)
		}
		if (list[0].LatestDraftAt == nil) != (one.LatestDraftAt == nil) ||
			(one.LatestDraftAt != nil && !list[0].LatestDraftAt.Equal(*one.LatestDraftAt)) {
			t.Fatalf("%s: list %v != single %v", step, list[0].LatestDraftAt, one.LatestDraftAt)
		}
		return one.LatestDraftAt
	}

	if got := latest("no draft"); got != nil {
		t.Fatalf("no draft must be null: %v", got)
	}

	doc := []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 본문</p>"}}
	if _, err := repo.SaveDraft(ctx, reviews.Draft{ReviewID: id, Title: "첫 초안", Blocks: doc, Report: &compose.Report{}}, "it"); err != nil {
		t.Fatal(err)
	}
	first := latest("generated")
	if first == nil {
		t.Fatal("a saved version must set latestDraftAt")
	}
	time.Sleep(20 * time.Millisecond)

	if err := repo.UpdateDraft(ctx, reviews.Draft{ReviewID: id, Version: 1, Title: "고친 제목", Blocks: doc, Report: &compose.Report{}}, "it"); err != nil {
		t.Fatal(err)
	}
	if got := latest("patched"); got == nil || !got.Equal(*first) {
		t.Fatalf("an owner edit moved latestDraftAt: %v -> %v", first, got)
	}

	if _, err := repo.SaveDraft(ctx, reviews.Draft{ReviewID: id, Title: "다시 쓴 초안", Blocks: doc, Report: &compose.Report{}}, "it"); err != nil {
		t.Fatal(err)
	}
	second := latest("rewritten")
	if second == nil || !second.After(*first) {
		t.Fatalf("a rewrite must set a newer latestDraftAt: %v -> %v", first, second)
	}
	time.Sleep(20 * time.Millisecond)

	if err := repo.ConfirmDraft(ctx, id, 2, "it"); err != nil {
		t.Fatal(err)
	}
	if got := latest("confirmed"); got == nil || !got.Equal(*second) {
		t.Fatalf("the confirm moved latestDraftAt: %v -> %v", second, got)
	}
}
