package reviews

import (
	"context"
	"errors"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
)

func (m *memStore) ChainDraft(_ context.Context, id string, v int) (*Draft, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v < 1 || v > len(m.drafts[id]) {
		return nil, nil
	}
	d := m.drafts[id][v-1]
	return &d, nil
}

func (m *memStore) DeleteDraft(_ context.Context, id string, v int, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.reviews[id]; !ok {
		return ErrReviewNotFound
	}
	if err := m.lock(id, true); err != nil {
		return err
	}
	if v < 1 || v > len(m.drafts[id]) || m.deleted[deletedKey(id, v)] {
		return ErrDraftNotFound
	}
	d := m.drafts[id][v-1]
	if d.Status != DraftDraft {
		return ErrConfirmed
	}
	rep := &compose.Report{}
	if d.Report != nil {
		rep.OwnerFeedback = d.Report.OwnerFeedback
	}
	m.drafts[id][v-1] = Draft{ReviewID: id, Version: v, Status: DraftDraft, Report: rep}
	m.deleted[deletedKey(id, v)] = true
	if len(m.visible(id)) == 0 && m.reviews[id].Status == StatusDrafted {
		m.reviews[id].Status = StatusUploaded
	}
	return nil
}

func (m *memStore) DeleteReview(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.reviews[id]
	if !ok {
		return ErrReviewNotFound
	}
	if r.DraftingYn == "Y" {
		return ErrDrafting
	}
	delete(m.reviews, id)
	delete(m.photos, id)
	delete(m.drafts, id)
	return nil
}

/* failingPrefix is a bucket whose folder removal always fails. */
type failingPrefix struct {
	objectstore.Store
	calls int
}

func (f *failingPrefix) DeletePrefix(context.Context, string) error {
	f.calls++
	return errors.New("bucket down")
}

func TestDeleteReviewRemovesItsFolderOnly(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	ctx := context.Background()
	other := create(t, e, "N")
	/* A made-up neighbour whose id starts with this review's id: the slash in Prefix keeps it out. */
	near := "reviews/" + r.ReviewID + "X/keep.jpg"
	for _, key := range []string{near, Prefix(other.ReviewID) + "keep.jpg", FailedUsageKey(r.ReviewID)} {
		if err := e.files.Put(ctx, key, "image/jpeg", jpegBytes); err != nil {
			t.Fatal(err)
		}
	}
	photos, _ := e.store.Photos(ctx, r.ReviewID)

	if _, err := e.svc.DeleteReview(ctx, stranger, r.ReviewID); code(t, err) != "REVIEW009" {
		t.Fatalf("a stranger must get 404, got %v", err)
	}
	out, err := e.svc.DeleteReview(ctx, owner, r.ReviewID)
	if err != nil || out.ReviewID != r.ReviewID || out.FilesRemovedYn != "Y" || out.Warning != nil {
		t.Fatalf("delete = %+v, %v", out, err)
	}
	if _, err := e.svc.Get(ctx, owner, r.ReviewID); code(t, err) != "REVIEW009" {
		t.Fatalf("a deleted review must be 404, got %v", err)
	}
	for _, key := range []string{photos[0].ObjectKey, FailedUsageKey(r.ReviewID)} {
		if _, err := e.files.Get(ctx, key); !errors.Is(err, objectstore.ErrNotFound) {
			t.Fatalf("%s must be gone: %v", key, err)
		}
	}
	for _, key := range []string{near, Prefix(other.ReviewID) + "keep.jpg"} {
		if _, err := e.files.Get(ctx, key); err != nil {
			t.Fatalf("%s must stay: %v", key, err)
		}
	}
	if _, err := e.svc.DeleteReview(ctx, owner, r.ReviewID); code(t, err) != "REVIEW009" {
		t.Fatalf("deleting twice must be 404, got %v", err)
	}
}

func TestDeleteReviewAnyStatusAdminAndDrafting(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for _, status := range []string{StatusUploaded, StatusDrafted, StatusConfirmed, StatusSaved, StatusPublished} {
		r := create(t, e, "N")
		e.store.reviews[r.ReviewID].Status = status
		who := owner
		if status == StatusSaved {
			who = admin
		}
		if out, err := e.svc.DeleteReview(ctx, who, r.ReviewID); err != nil || out.FilesRemovedYn != "Y" {
			t.Fatalf("%s: delete = %+v, %v", status, out, err)
		}
	}
	r := create(t, e, "N")
	e.store.reviews[r.ReviewID].DraftingYn = "Y"
	if _, err := e.svc.DeleteReview(ctx, owner, r.ReviewID); code(t, err) != "REVIEW017" {
		t.Fatalf("a drafting review must be 409 REVIEW017, got %v", err)
	}
}

func TestDeleteReviewBucketFailureStillDeletes(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	bucket := &failingPrefix{Store: e.files}
	e.svc.files, e.svc.retryWait = bucket, 0
	out, err := e.svc.DeleteReview(context.Background(), owner, r.ReviewID)
	if err != nil || out.FilesRemovedYn != "N" || out.Warning == nil || bucket.calls != removeTries {
		t.Fatalf("delete = %+v, %v, tries %d", out, err, bucket.calls)
	}
	if _, err := e.svc.Get(context.Background(), owner, r.ReviewID); code(t, err) != "REVIEW009" {
		t.Fatalf("the review must be gone even when the bucket fails, got %v", err)
	}
}

func TestDeleteDraftKeepsChainAndNumbers(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	ctx := context.Background()
	e.gen.draft = rewrittenDraft
	for _, step := range []struct {
		from     int
		feedback string
	}{{1, "지어낸 첫 의견"}, {2, "지어낸 둘째 의견"}} {
		if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, step.from, FeedbackInput{Feedback: step.feedback}); err != nil {
			t.Fatal(err)
		}
		e.svc.Wait()
	}
	got, err := e.svc.DeleteDraft(ctx, owner, r.ReviewID, 2)
	if err != nil || got.Status != StatusDrafted || got.LatestDraft == nil || *got.LatestDraft != 3 {
		t.Fatalf("delete v2 = %+v, %v", got, err)
	}
	if _, err := e.svc.Draft(ctx, owner, r.ReviewID, 2); code(t, err) != "REVIEW011" {
		t.Fatalf("a deleted version must be 404, got %v", err)
	}
	if _, err := e.svc.DeleteDraft(ctx, owner, r.ReviewID, 2); code(t, err) != "REVIEW011" {
		t.Fatalf("deleting twice must be 404, got %v", err)
	}
	for _, try := range []func() error{
		func() error {
			_, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 2, DraftInput{Title: "지어낸 제목"})
			return err
		},
		func() error {
			_, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 2, FeedbackInput{Feedback: "지어낸 의견"})
			return err
		},
		func() error { _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 2); return err },
	} {
		if err := try(); code(t, err) != "REVIEW011" {
			t.Fatalf("a deleted version must be 404, got %v", err)
		}
	}
	list, _ := e.svc.Drafts(ctx, owner, r.ReviewID)
	if len(list) != 2 {
		t.Fatalf("drafts = %+v", list)
	}
	if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, 3, FeedbackInput{Feedback: "지어낸 셋째 의견"}); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	v4, err := e.svc.Draft(ctx, owner, r.ReviewID, 4)
	if err != nil {
		t.Fatalf("the next version must be 4: %v", err)
	}
	ch := v4.Report.OwnerFeedback.Chain
	if len(ch) != 2 || ch[0].Version != 2 || ch[0].Feedback != "지어낸 첫 의견" || ch[1].Version != 3 || ch[1].Feedback != "지어낸 둘째 의견" {
		t.Fatalf("the chain must read through the deleted v2: %+v", ch)
	}
	if _, err := e.svc.DeleteDraft(ctx, stranger, r.ReviewID, 4); code(t, err) != "REVIEW009" {
		t.Fatalf("a stranger must get 404, got %v", err)
	}
}

func TestDeleteLastDraftGoesBackToUploaded(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	ctx := context.Background()
	got, err := e.svc.DeleteDraft(ctx, owner, r.ReviewID, 1)
	if err != nil || got.Status != StatusUploaded || got.LatestDraft != nil || got.LatestDraftAt != nil {
		t.Fatalf("delete the only version = %+v, %v", got, err)
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	again, _ := e.svc.Get(ctx, owner, r.ReviewID)
	if again.Status != StatusDrafted || again.LatestDraft == nil || *again.LatestDraft != 2 {
		t.Fatalf("a new draft after the last was deleted = %+v", again)
	}
}

func TestDeleteDraftRefusesConfirmedAndDrafting(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	ctx := context.Background()
	e.store.reviews[r.ReviewID].DraftingYn = "Y"
	if _, err := e.svc.DeleteDraft(ctx, owner, r.ReviewID, 1); code(t, err) != "REVIEW017" {
		t.Fatalf("drafting must be 409 REVIEW017, got %v", err)
	}
	e.store.reviews[r.ReviewID].DraftingYn = "N"
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.DeleteDraft(ctx, owner, r.ReviewID, 1); code(t, err) != "REVIEW012" {
		t.Fatalf("a confirmed version must be 409 REVIEW012, got %v", err)
	}
}

func TestAnalyzeStopsOnADeletedReview(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	ctx := context.Background()
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes))); err != nil {
		t.Fatal(err)
	}
	/* The review row goes as the run starts; its photos are still listed, as a run that read them first sees. */
	delete(e.store.reviews, r.ReviewID)
	e.gen.reqs = nil
	rep := e.svc.analyze(ctx, r.ReviewID, r.PostType, nil, 0)
	if rep.Calls != 0 || len(e.gen.reqs) != 0 {
		t.Fatalf("a deleted review must not be analysed: %+v, %d calls", rep, len(e.gen.reqs))
	}
}
