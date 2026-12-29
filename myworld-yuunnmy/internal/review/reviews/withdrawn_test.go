package reviews

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
)

/* forget removes the review the way the withdrawal cleanup does: rows and folder, whatever the review is doing. */
func forget(t *testing.T, e env, id string) {
	t.Helper()
	e.store.mu.Lock()
	delete(e.store.reviews, id)
	delete(e.store.photos, id)
	delete(e.store.drafts, id)
	e.store.mu.Unlock()
	/* The running generation may be writing a preview into the folder right now; what this leaves, the generation's end clears. */
	_ = e.files.DeletePrefix(context.Background(), Prefix(id))
}

/* left reports what the review still has in the store and the bucket. */
func left(t *testing.T, e env, id, photoKey string) string {
	t.Helper()
	e.store.mu.Lock()
	rows := e.store.reviews[id] != nil || len(e.store.drafts[id]) > 0 || len(e.store.photos[id]) > 0
	e.store.mu.Unlock()
	var out []string
	if rows {
		out = append(out, "rows")
	}
	for _, key := range []string{photoKey, SizeKey(photoKey, "thumb"), FailedUsageKey(id)} {
		if _, err := e.files.Get(context.Background(), key); !errors.Is(err, objectstore.ErrNotFound) {
			out = append(out, key)
		}
	}
	return strings.Join(out, ", ")
}

/*
A review removed while its draft is being made (its owner left MyWorld): the generation that then
ends, saved or failed, brings back no row, leaves nothing in the bucket and does not panic.
*/
func TestGenerationOfARemovedReviewLeavesNothing(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail bool
	}{{"the writer answers", false}, {"the writer fails", true}} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			ctx := context.Background()
			r := create(t, e, "N")
			if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes))); err != nil {
				t.Fatal(err)
			}
			photoKey := e.store.photos[r.ReviewID][0].ObjectKey
			if tc.fail {
				e.gen.draft = "not a draft"
			}
			e.gen.gate = make(chan struct{})
			if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
				t.Fatal(err)
			}
			forget(t, e, r.ReviewID)
			close(e.gen.gate)
			e.svc.Wait()
			if got := left(t, e, r.ReviewID, photoKey); got != "" {
				t.Fatalf("left behind: %s", got)
			}
		})
	}
}

func TestStoreNameDropsDirectionMarks(t *testing.T) {
	for in, want := range map[string]string{
		" 지어낸 \u202e식당\u202c ":                                   "지어낸 식당",
		"\u2066가상\u2069 국수":                                      "가상 국수",
		"\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069": "",
		" \u202e \u2069 ":                                        "",
		"그대로 두는 이름":                                              "그대로 두는 이름",
	} {
		if got := StoreName(in); got != want {
			t.Errorf("StoreName(%q) = %q, want %q", in, got, want)
		}
	}
}

/* A store name is kept without direction marks, and one that is only marks is a missing name, on create and on PATCH. */
func TestReviewKeepsStoreNameWithoutDirectionMarks(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := create(t, e, "N")
	got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{StoreName: str("\u202e지어낸 \u2066국숫집\u2069")})
	if err != nil || got.StoreName != "지어낸 국숫집" {
		t.Fatalf("update = %q, %v", got.StoreName, err)
	}
	for name, call := range map[string]func() error{
		"update": func() error {
			_, err := e.svc.Update(ctx, owner, r.ReviewID, Input{StoreName: str(" \u202e\u2069 ")})
			return err
		},
		"create": func() error {
			_, _, err := e.svc.Create(ctx, owner, Input{StoreName: str("\u202a\u202c")})
			return err
		},
	} {
		var re *response.Error
		if err := call(); !errors.As(err, &re) || re.Code != "COMMON400" || re.Fields["storeName"] == "" {
			t.Fatalf("%s: only direction marks must be a missing name, got %v", name, err)
		}
	}
	if kept, _ := e.svc.Get(ctx, owner, r.ReviewID); kept.StoreName != "지어낸 국숫집" {
		t.Fatalf("a refused name must change nothing: %q", kept.StoreName)
	}
}
