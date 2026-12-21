package reviews

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLatestDraftAtFollowsOnlyFinishedGenerations(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := create(t, e, "N")
	if got, _ := e.svc.Get(ctx, owner, r.ReviewID); got.LatestDraftAt != nil {
		t.Fatalf("no draft yet: %v", got.LatestDraftAt)
	}
	raw, _ := json.Marshal(r)
	if !strings.Contains(string(raw), `"latestDraftAt":null`) {
		t.Fatalf("latestDraftAt must be a null key: %s", raw)
	}

	r = drafted(t, e)
	first, _ := e.svc.Get(ctx, owner, r.ReviewID)
	if first.LatestDraftAt == nil {
		t.Fatal("a finished generation sets latestDraftAt")
	}
	time.Sleep(5 * time.Millisecond)

	v1, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if _, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: "고친 제목", Blocks: v1.Blocks}); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.svc.Get(ctx, owner, r.ReviewID); !got.LatestDraftAt.Equal(*first.LatestDraftAt) {
		t.Fatalf("an owner edit moved latestDraftAt: %v -> %v", first.LatestDraftAt, got.LatestDraftAt)
	}

	e.gen.draft = "JSON이 아닌 답"
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	if got, _ := e.svc.Get(ctx, owner, r.ReviewID); got.DraftError == nil || !got.LatestDraftAt.Equal(*first.LatestDraftAt) {
		t.Fatalf("a failed rewrite moved latestDraftAt: %+v", got)
	}

	e.gen.draft = rewrittenDraft
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 1, FeedbackInput{Feedback: feedback}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	second, _ := e.svc.Get(ctx, owner, r.ReviewID)
	if !second.LatestDraftAt.After(*first.LatestDraftAt) {
		t.Fatalf("a finished rewrite sets a newer latestDraftAt: %v -> %v", first.LatestDraftAt, second.LatestDraftAt)
	}

	time.Sleep(5 * time.Millisecond)
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 2); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.svc.Get(ctx, owner, r.ReviewID); !got.LatestDraftAt.Equal(*second.LatestDraftAt) {
		t.Fatalf("the confirm moved latestDraftAt: %v -> %v", second.LatestDraftAt, got.LatestDraftAt)
	}
}
