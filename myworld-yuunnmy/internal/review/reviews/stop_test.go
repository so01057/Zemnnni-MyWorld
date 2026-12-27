package reviews

import (
	"context"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

/* heldLLM answers like fakeLLM once hold is closed, or fails when its call is cancelled first. */
type heldLLM struct {
	*fakeLLM
	hold chan struct{}
}

func (h *heldLLM) Generate(ctx context.Context, r llm.Request) (llm.Result, error) {
	select {
	case <-h.hold:
		return h.fakeLLM.Generate(ctx, r)
	case <-ctx.Done():
		return llm.Result{}, ctx.Err()
	}
}

/*
TestDraftOutlivesTheStopSignal: when the server's ctx ends, a draft being written goes on and is saved;
only CancelDrafts stops it, and then it fails with a reason (T-131).
*/
func TestDraftOutlivesTheStopSignal(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		e := newEnv(t)
		gen := &heldLLM{fakeLLM: e.gen, hold: make(chan struct{})}
		base, signal := context.WithCancel(context.Background())
		defer signal()
		e.svc = NewService(base, e.store, e.files, e.thumbs, gen, "/api/v1/yuunnmy/review", DraftSettings{}, func(int, post.Post) string { return "" })
		ctx := context.Background()
		r := create(t, e, "N")
		if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes))); err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
			t.Fatal(err)
		}
		signal()
		if n := e.svc.Drafting(); n != 1 {
			t.Fatalf("drafting after the signal = %d", n)
		}
		if cancelled {
			e.svc.CancelDrafts()
		} else {
			close(gen.hold)
		}
		e.svc.Wait()
		got, err := e.svc.Get(ctx, owner, r.ReviewID)
		if err != nil {
			t.Fatal(err)
		}
		if got.DraftingYn != "N" || (got.DraftError != nil) != cancelled || (got.Status == StatusDrafted) == cancelled || e.svc.Drafting() != 0 {
			t.Fatalf("cancelled %v: review = %+v, drafting %d", cancelled, got, e.svc.Drafting())
		}
	}
}
