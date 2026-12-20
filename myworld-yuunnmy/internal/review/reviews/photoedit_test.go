package reviews

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* tagged is a review with two made-up dishes and two photos, the first captioned. */
func tagged(t *testing.T, e env) (Review, []Photo) {
	t.Helper()
	ctx := context.Background()
	r := create(t, e, "N")
	menus := []blocks.Menu{{Name: "지어낸 짬뽕"}, {Name: "지어낸 짬뽕탕"}}
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{Menus: &menus}); err != nil {
		t.Fatal(err)
	}
	ps, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes), part("bowl.jpg", jpegBytes)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, ps[0].PhotoID, PhotoInput{Caption: json.RawMessage(`"국물"`)}); err != nil {
		t.Fatal(err)
	}
	return r, ps
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestPhotoPatchRules(t *testing.T) {
	e := newEnv(t)
	r, ps := tagged(t, e)
	ctx := context.Background()
	id := ps[0].PhotoID
	cases := []struct {
		name    string
		body    string
		code    string
		menu    string
		caption string
	}{
		{"a dish of the review", `{"menu":"지어낸 짬뽕탕"}`, "", "지어낸 짬뽕탕", "국물"},
		{"no key keeps both", `{}`, "", "지어낸 짬뽕탕", "국물"},
		{"a caption alone keeps the menu", `{"caption":"붉은 국물"}`, "", "지어낸 짬뽕탕", "붉은 국물"},
		{"no menu", `{"menu":"__none__"}`, "", blocks.NoMenu, "붉은 국물"},
		{"null clears", `{"menu":null}`, "", "<nil>", "붉은 국물"},
		{"spaces around a dish", `{"menu":" 지어낸 짬뽕 "}`, "", "지어낸 짬뽕", "붉은 국물"},
		{"empty clears", `{"menu":""}`, "", "<nil>", "붉은 국물"},
		{"a dish the review did not order", `{"menu":"지어낸 볶음밥"}`, "COMMON400", "<nil>", "붉은 국물"},
		{"a part of a dish's name", `{"menu":"짬뽕"}`, "COMMON400", "<nil>", "붉은 국물"},
		{"not a string", `{"menu":3}`, "COMMON400", "<nil>", "붉은 국물"},
		{"a caption too long", `{"caption":"` + strings.Repeat("가", MaxCaption+1) + `","menu":"지어낸 짬뽕"}`, "COMMON400", "<nil>", "붉은 국물"},
		{"null caption clears it only", `{"caption":null,"menu":"지어낸 짬뽕"}`, "", "지어낸 짬뽕", "<nil>"},
	}
	for _, c := range cases {
		var in PhotoInput
		if err := json.Unmarshal([]byte(c.body), &in); err != nil {
			t.Fatal(err)
		}
		p, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, id, in)
		if c.code != "" {
			if code(t, err) != c.code {
				t.Fatalf("%s: err = %v", c.name, err)
			}
		} else if err != nil || deref(p.Menu) != c.menu || deref(p.Caption) != c.caption {
			t.Fatalf("%s: photo = %+v, %v", c.name, p, err)
		}
		got := e.store.photos[r.ReviewID][0]
		if deref(got.Menu) != c.menu || deref(got.Caption) != c.caption {
			t.Fatalf("%s: stored menu %s caption %s", c.name, deref(got.Menu), deref(got.Caption))
		}
	}
	tag := func(a Actor) error {
		_, err := e.svc.UpdatePhoto(ctx, a, r.ReviewID, id, PhotoInput{Menu: json.RawMessage(`"지어낸 짬뽕"`)})
		return err
	}
	if code(t, tag(stranger)) != "REVIEW009" {
		t.Fatal("a stranger's PATCH is not found")
	}
	e.store.reviews[r.ReviewID].Status = StatusConfirmed
	if code(t, tag(owner)) != "REVIEW012" {
		t.Fatal("a confirmed review's photo must answer REVIEW012 (409)")
	}
}

func TestChangingMenusClearsTheTagsOfDishesGone(t *testing.T) {
	e := newEnv(t)
	r, ps := tagged(t, e)
	ctx := context.Background()
	for i, m := range []string{`"지어낸 짬뽕탕"`, `"__none__"`} {
		if _, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, ps[i].PhotoID, PhotoInput{Menu: json.RawMessage(m)}); err != nil {
			t.Fatal(err)
		}
	}
	keep := []blocks.Menu{{Name: "지어낸 짬뽕탕"}, {Name: "가상 탕수육"}}
	got, err := e.svc.Update(ctx, owner, r.ReviewID, Input{Menus: &keep})
	if err != nil || deref(got.Photos[0].Menu) != "지어낸 짬뽕탕" || deref(got.Photos[1].Menu) != blocks.NoMenu {
		t.Fatalf("a dish still ordered keeps its tag: %+v, %v", got.Photos, err)
	}
	gone := []blocks.Menu{{Name: "지어낸 짬뽕"}, {Name: "가상 탕수육"}}
	got, err = e.svc.Update(ctx, owner, r.ReviewID, Input{Menus: &gone})
	if err != nil || got.Photos[0].Menu != nil || deref(got.Photos[1].Menu) != blocks.NoMenu {
		t.Fatalf("a dish gone clears its tag, no menu stays: %+v, %v", got.Photos, err)
	}
}

func TestDraftPromptCarriesTheTagsAndExportToo(t *testing.T) {
	e := newEnv(t)
	r, ps := tagged(t, e)
	ctx := context.Background()
	if _, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, ps[1].PhotoID, PhotoInput{Menu: json.RawMessage(`"지어낸 짬뽕탕"`)}); err != nil {
		t.Fatal(err)
	}
	e.gen.draft = `{"title":"지어낸 후기","blocks":[{"type":"image","file":"01_front.jpg"},{"type":"text","html":"<p>지어낸 짬뽕 국물이 붉고 건더기가 많아 보였어요</p>"},` +
		`{"type":"image","file":"02_bowl.jpg"},{"type":"text","html":"<p>지어낸 짬뽕탕은 냄비째 나와 김이 오르는 모습이었어요</p>"}]}`
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	w := e.gen.reqs[0]
	if w.Feature != writer.FeatureWrite || !strings.Contains(w.Prompt, "1 (파일 이름 01_front.jpg) 설명: 국물") ||
		!strings.Contains(w.Prompt, "2 (파일 이름 02_bowl.jpg) 메뉴: 지어낸 짬뽕탕(사람이 지정)") {
		t.Fatalf("writer prompt:\n%s", w.Prompt)
	}
	d, err := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range d.Report.Checks {
		if f.Code == blocks.CheckPhotoMenuTag && !f.Pass {
			t.Fatalf("the tagged photo was introduced as its dish: %+v", f)
		}
	}
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); err != nil {
		t.Fatal(err)
	}
	x, err := e.svc.Export(ctx, owner, r.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Photos) != 2 || x.Photos[0].Menu != nil || deref(x.Photos[1].Menu) != "지어낸 짬뽕탕" || x.Photos[1].FileName != "02_bowl.jpg" {
		t.Fatalf("export photos = %+v", x.Photos)
	}
	raw, _ := json.Marshal(x.Photos)
	if !strings.Contains(string(raw), `"menu":null`) || !strings.Contains(string(raw), `"menu":"지어낸 짬뽕탕"`) {
		t.Fatalf("export JSON = %s", raw)
	}
}
