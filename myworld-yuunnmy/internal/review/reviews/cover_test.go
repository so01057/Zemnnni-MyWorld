package reviews

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/vision"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

const (
	noodle = "지어낸 국수"
	dimsum = "지어낸 만두"
	tea    = "지어낸 차"
)

/* food is a made-up analysed photo named id whose file is id.jpg. */
func food(id, menu string, score int) Photo {
	return Photo{PhotoID: id, FileName: id + ".jpg", Analysis: &vision.Analysis{Kind: vision.KindFood, Menu: &menu, Confidence: 0.9, Score: score}}
}

func ofKind(id, k string) Photo {
	return Photo{PhotoID: id, FileName: id + ".jpg", Analysis: &vision.Analysis{Kind: k, Confidence: 0.9, Score: 5}}
}

/* placed is a draft of one photo block per argument; ids joined by a comma are a group. */
func placed(ids ...string) []blocks.Block {
	var out []blocks.Block
	for _, x := range ids {
		var names []string
		for _, id := range strings.Split(x, ",") {
			names = append(names, id+".jpg")
		}
		if len(names) == 1 {
			out = append(out, blocks.Block{Type: blocks.TypeImage, File: names[0]})
		} else {
			out = append(out, blocks.Block{Type: blocks.TypeImageGroup, Files: names})
		}
		out = append(out, blocks.Block{Type: blocks.TypeText, HTML: "<p>지어낸 글</p>"})
	}
	return out
}

func TestMainCover(t *testing.T) {
	priced := []blocks.Menu{{Name: tea, Price: str("4,000원")}, {Name: noodle, Price: str("9,000원")}, {Name: dimsum, Price: str("12000")}}
	same := []blocks.Menu{{Name: noodle, Price: str("9,000원")}, {Name: dimsum, Price: str("9000 원")}}
	bare := []blocks.Menu{{Name: noodle}, {Name: dimsum, Price: str("시가")}}
	one := []Photo{food("n1", noodle, 3), food("d1", dimsum, 3), food("t1", tea, 5)}
	owned := func(p Photo, menu, kind *string) Photo {
		p.Menu, p.Kind = menu, kind
		return p
	}
	unread := func(id string, menu *string) Photo { return Photo{PhotoID: id, FileName: id + ".jpg", Menu: menu} }
	unsure := food("n1", noodle, 5)
	unsure.Analysis.Confidence = vision.MenuConfidence - 0.1
	vlogs := food("n1", noodle, 5)
	vlogs.Analysis.PostType = blocks.PostVlog

	for _, c := range []struct {
		name   string
		main   string
		menus  []blocks.Menu
		photos []Photo
		doc    []blocks.Block
		want   string
	}{
		{"the writer's dish wins over the dearest", noodle, priced, one, placed("t1", "d1", "n1"), "n1"},
		{"its spaces do not matter", " 지어낸   국수 ", priced, one, placed("t1", "d1", "n1"), "n1"},
		{"none named: the dearest", "", priced, one, placed("t1", "n1", "d1"), "d1"},
		{"not an ordered dish: the dearest", "없는 메뉴", priced, one, placed("t1", "n1", "d1"), "d1"},
		{"same price: the one with more photos", "", same,
			[]Photo{food("n1", noodle, 5), food("d1", dimsum, 1), food("d2", dimsum, 2)}, placed("n1", "d1", "d2"), "d2"},
		{"more photos count only in the draft", "", same,
			[]Photo{food("n1", noodle, 1), food("d1", dimsum, 5), food("d2", dimsum, 5)}, placed("d1", "n1"), "n1"},
		{"same price, as many photos: the list's order", "", same, one, placed("d1", "n1"), "n1"},
		{"a price with a size behind it counts", "", []blocks.Menu{{Name: noodle, Price: str("9,000원")}, {Name: dimsum, Price: str("15,000 (소)")}},
			one, placed("n1", "d1"), "d1"},
		{"no prices: the one with more photos", "", bare,
			[]Photo{food("n1", noodle, 5), food("d1", dimsum, 1), food("d2", dimsum, 1)}, placed("n1", "d1", "d2"), "d1"},
		{"no prices, as many photos: the list's order", "", bare, one, placed("d1", "n1"), "n1"},
		{"the best score", noodle, priced,
			[]Photo{food("n1", noodle, 3), food("n2", noodle, 5), food("n3", noodle, 4)}, placed("n1", "n2,n3"), "n2"},
		{"same score: the photo standing alone", noodle, priced,
			[]Photo{food("n1", noodle, 4), food("n2", noodle, 4), food("n3", noodle, 4)}, placed("n1,n2", "n3"), "n3"},
		{"same score, all alone: the first in the text", noodle, priced,
			[]Photo{food("n1", noodle, 4), food("n2", noodle, 4)}, placed("n2", "n1"), "n2"},
		{"the main dish has no photo in the draft: the next", noodle, priced, one, placed("t1", "d1"), "d1"},
		{"the owner's dish wins over the analysis", noodle, priced,
			[]Photo{owned(food("n1", noodle, 5), str(dimsum), nil), owned(food("d1", dimsum, 2), str(noodle), nil)}, placed("n1", "d1"), "d1"},
		{"the owner's kind wins over the analysis", noodle, priced,
			[]Photo{owned(food("n1", noodle, 5), nil, str(vision.KindInterior)), food("n2", noodle, 1)}, placed("n1", "n2"), "n2"},
		{"the owner's kind is no food, the owner's dish stays", noodle, priced,
			[]Photo{owned(food("n1", noodle, 5), str(noodle), str(vision.KindInterior)), food("d1", dimsum, 1)}, placed("n1", "d1"), "d1"},
		{"the owner's kind is no food and it is the only photo", noodle, priced,
			[]Photo{owned(food("n1", noodle, 5), str(noodle), str(vision.KindOther))}, placed("n1"), ""},
		{"the owner said it is no dish", noodle, priced,
			[]Photo{owned(food("n1", noodle, 5), str(blocks.NoMenu), nil), food("d1", dimsum, 1)}, placed("n1", "d1"), "d1"},
		{"no analysis but the owner's dish", noodle, priced,
			[]Photo{unread("n1", str(noodle)), food("d1", dimsum, 5)}, placed("d1", "n1"), "n1"},
		{"no analysis goes after any score", noodle, priced,
			[]Photo{unread("n1", str(noodle)), food("n2", noodle, 1)}, placed("n1", "n2"), "n2"},
		{"no analysis and no dish", noodle, priced, []Photo{unread("n1", nil)}, placed("n1"), ""},
		{"a dish the analysis is not sure of", noodle, priced, []Photo{unsure}, placed("n1"), ""},
		{"an analysis made for a vlog says nothing", noodle, priced, []Photo{vlogs}, placed("n1"), ""},
		{"a dish that is not ordered", "", priced, []Photo{food("x1", "없는 메뉴", 5)}, placed("x1"), ""},
		{"no ordered dish: outside, board, side dishes, other, food nobody knows", noodle, priced,
			[]Photo{ofKind("a", vision.KindExterior), ofKind("b", vision.KindMenuboard), ofKind("c", vision.KindSide), ofKind("d", vision.KindOther), ofKind("e", vision.KindFood)},
			placed("a", "b", "c", "d", "e"), ""},
		{"a file the review does not have", noodle, priced, one, placed("zz"), ""},
		{"no photos", noodle, priced, nil, nil, ""},
	} {
		checkPick(t, c.name, coverPick{PhotoID: mainCover(c.main, c.menus, c.photos, c.doc)}, pick(c.want, ""))
	}
}

/* pick is a coverPick, an empty id for null. */
func pick(id, auto string) coverPick {
	var c coverPick
	if id != "" {
		c.PhotoID = &id
	}
	if auto != "" {
		c.Auto = &auto
	}
	return c
}

func checkPick(t *testing.T, name string, got, want coverPick) {
	t.Helper()
	if deref(got.PhotoID) != deref(want.PhotoID) || deref(got.Auto) != deref(want.Auto) {
		t.Errorf("%s: cover = %q beside %q, want %q beside %q", name, deref(got.PhotoID), deref(got.Auto), deref(want.PhotoID), deref(want.Auto))
	}
}

func TestWhoDecidedTheCover(t *testing.T) {
	for _, c := range []struct {
		name string
		c    coverPick
		want string
	}{
		{"nobody", pick("", ""), ""},
		{"the server's photo", pick("n1", "n1"), CoverAuto},
		{"another than the server's", pick("d1", "n1"), CoverOwner},
		{"nothing beside it", pick("n1", ""), CoverOwner},
		{"taken off", pick("", "n1"), CoverOwner},
	} {
		if got := c.c.by(); deref(got) != deref(pick(c.want, "").PhotoID) || c.c.auto() != (c.want == CoverAuto) {
			t.Errorf("%s: by %q (auto %v), want %q", c.name, deref(got), c.c.auto(), c.want)
		}
	}
}

func TestNextCover(t *testing.T) {
	menus := []blocks.Menu{{Name: noodle, Price: str("9,000원")}, {Name: dimsum, Price: str("5,000원")}}
	photos := []Photo{food("n1", noodle, 5), food("d1", dimsum, 3), ofKind("out", vision.KindExterior), food("x1", "뺀 메뉴", 5)}
	for _, c := range []struct {
		name string
		was  coverPick
		vlog bool
		doc  []blocks.Block
		want coverPick
	}{
		{"a first draft", pick("", ""), false, placed("out", "d1", "n1"), pick("n1", "n1")},
		{"a first draft without a dish", pick("", ""), false, placed("out"), pick("", "")},
		{"the owner's photo stays", pick("out", ""), false, placed("out", "n1"), pick("out", "")},
		{"the owner's photo over the server's stays", pick("out", "n1"), false, placed("out", "n1"), pick("out", "n1")},
		{"the owner's photo left the text", pick("out", ""), false, placed("d1", "n1"), pick("n1", "n1")},
		{"the owner's photo left, no dish", pick("n1", ""), false, placed("out"), pick("", "")},
		{"the owner's over the server's left, no dish", pick("n1", "d1"), false, placed("out"), pick("", "")},
		{"the owner took it off", pick("", "n1"), false, placed("n1"), pick("", "n1")},
		{"taken off, and that photo is gone", pick("", "deleted"), false, placed("n1"), pick("", "deleted")},
		{"the server's photo stays", pick("d1", "d1"), false, placed("n1", "d1"), pick("d1", "d1")},
		{"the server's photo left the text", pick("n1", "n1"), false, placed("out", "d1"), pick("d1", "d1")},
		{"the server's photo is no dish now", pick("out", "out"), false, placed("out", "d1"), pick("d1", "d1")},
		{"the server's dish is not ordered now", pick("x1", "x1"), false, placed("x1", "d1"), pick("d1", "d1")},
		{"the server's photo left, no dish", pick("n1", "n1"), false, placed("out"), pick("", "")},
		{"a vlog", pick("", ""), true, placed("n1"), pick("", "")},
		{"a vlog keeps the owner's", pick("d1", ""), true, placed("n1", "d1"), pick("d1", "")},
		{"a vlog's owner photo left the text", pick("d1", ""), true, placed("n1"), pick("", "")},
		{"a vlog's owner took it off", pick("", "d1"), true, placed("n1"), pick("", "d1")},
	} {
		checkPick(t, c.name, nextCover(c.was, c.vlog, "", menus, photos, c.doc), c.want)
	}
}

func TestEditedCover(t *testing.T) {
	photos := []Photo{food("n1", noodle, 5), food("d1", dimsum, 3)}
	both, onlyD := placed("n1", "d1"), placed("d1")
	for _, c := range []struct {
		name string
		was  coverPick
		sent string
		set  bool
		doc  []blocks.Block
		want coverPick
	}{
		{"no key keeps the server's", pick("n1", "n1"), "", false, both, pick("n1", "n1")},
		{"no key keeps the owner's", pick("n1", ""), "", false, both, pick("n1", "")},
		{"no key keeps it taken off", pick("", "n1"), "", false, both, pick("", "n1")},
		{"no key keeps it taken off without that photo", pick("", "n1"), "", false, onlyD, pick("", "n1")},
		{"the same photo keeps the server's", pick("n1", "n1"), "n1", true, both, pick("n1", "n1")},
		{"the same photo keeps the owner's", pick("n1", ""), "n1", true, both, pick("n1", "")},
		{"null over none stays nobody's", pick("", ""), "", true, both, pick("", "")},
		{"null over taken off stays", pick("", "n1"), "", true, both, pick("", "n1")},
		{"another photo is the owner's", pick("n1", "n1"), "d1", true, both, pick("d1", "")},
		{"a photo over none is the owner's", pick("", ""), "d1", true, both, pick("d1", "")},
		{"the server's photo after taking it off is the owner's", pick("", "n1"), "n1", true, both, pick("n1", "")},
		{"the server's photo after another is the owner's", pick("d1", ""), "n1", true, both, pick("n1", "")},
		{"the server's photo after an older server's change is the owner's", pick("d1", "n1"), "n1", true, both, pick("n1", "")},
		{"null takes the server's off", pick("n1", "n1"), "", true, both, pick("", "n1")},
		{"null takes the owner's off", pick("d1", ""), "", true, both, pick("", "d1")},
		{"null takes the owner's off, the server's stays beside", pick("d1", "n1"), "", true, both, pick("", "n1")},
		{"the edit drops it, no key", pick("n1", ""), "", false, onlyD, pick("", "")},
		{"the edit drops it, null", pick("n1", "n1"), "", true, onlyD, pick("", "")},
		{"the edit drops the owner's, null", pick("n1", ""), "", true, onlyD, pick("", "")},
		{"the edit drops it and picks another", pick("n1", "n1"), "d1", true, onlyD, pick("d1", "")},
	} {
		checkPick(t, c.name, editedCover(c.was, pick(c.sent, "").PhotoID, c.set, photos, c.doc), c.want)
	}
}

/* bothPhotos is a writer answer that uses two photos, front.jpg and noodle.png, with extra keys before its end. */
func bothPhotos(extra string) string {
	return `{"title":"지어낸 후기","blocks":[{"type":"image","file":"01_front.jpg"},{"type":"text","html":"<p>가상 국수가 담백했어요</p>"},` +
		`{"type":"image","file":"02_noodle.png"},{"type":"text","html":"<p>지어낸 만두도 나왔어요</p>"}]` + extra + `}`
}

/*
From the writer's answer to the stored draft and back: the first draft's cover is the photo of the
dish the answer names, the view says AUTO, the owner's edits say OWNER, the next versions follow
them, deleting the photo leaves nobody's cover, and the log never has a dish's name.
*/
func TestTheMainDishBecomesTheCover(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(old)

	e := newEnv(t)
	ctx := context.Background()
	r := create(t, e, "N")
	menus := []blocks.Menu{{Name: "가상 국수", Price: str("9,000원")}, {Name: dimsum, Price: str("5,000원")}}
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{Menus: &menus}); err != nil {
		t.Fatal(err)
	}
	ps, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes), part("noodle.png", pngBytes)))
	if err != nil {
		t.Fatal(err)
	}
	first, second := ps[0].PhotoID, ps[1].PhotoID
	for id, menu := range map[string]string{first: "가상 국수", second: dimsum} {
		if _, err := e.svc.UpdatePhoto(ctx, owner, r.ReviewID, id, PhotoInput{Menu: json.RawMessage(`"` + menu + `"`)}); err != nil {
			t.Fatal(err)
		}
	}
	want := func(step string, d Draft, id, by string) {
		t.Helper()
		var view struct {
			CoverPhotoID, CoverBy *string
		}
		wanted := pick(id, by)
		raw, err := json.Marshal(d)
		if err == nil {
			err = json.Unmarshal(raw, &view)
		}
		if err != nil || deref(view.CoverPhotoID) != deref(wanted.PhotoID) || deref(view.CoverBy) != deref(wanted.Auto) || !strings.Contains(string(raw), `"coverBy":`) {
			t.Errorf("%s: cover = %q by %q, %v; want %q by %q", step, deref(view.CoverPhotoID), deref(view.CoverBy), err, id, by)
		}
	}
	last := 1
	revise := func(from int, draft string) Draft {
		t.Helper()
		e.gen.draft = draft
		if _, err := e.svc.ReviseDraft(ctx, owner, r.ReviewID, from, FeedbackInput{Feedback: feedback}); err != nil {
			t.Fatal(err)
		}
		e.svc.Wait()
		last++
		d, err := e.svc.Draft(ctx, owner, r.ReviewID, last)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}

	e.gen.draft = bothPhotos(`,"mainMenu":"` + dimsum + `"`)
	v1 := draftOnce(t, e, r.ReviewID)
	want("the named dish", v1, second, CoverAuto)
	if !strings.Contains(e.gen.first(writer.FeatureWrite).System, writer.MainMenuRule) {
		t.Fatal("the writer is asked for the main dish")
	}
	want("a version keeps the server's photo", revise(1, bothPhotos(`,"mainMenu":"가상 국수"`)), second, CoverAuto)

	put := func(cover string) Draft {
		t.Helper()
		d, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 2, DraftInput{Title: v1.Title, Blocks: v1.Blocks, CoverPhotoID: json.RawMessage(cover)})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	want("the same photo sent", put(`"`+second+`"`), second, CoverAuto)
	want("taken off", put(`null`), "", CoverOwner)
	want("a version leaves it off", revise(2, bothPhotos("")), "", CoverOwner)
	want("the server's photo picked by hand", put(`"`+second+`"`), second, CoverOwner)
	want("another photo", put(`"`+first+`"`), first, CoverOwner)
	want("a version keeps the owner's", revise(2, bothPhotos(`,"mainMenu":"`+dimsum+`"`)), first, CoverOwner)

	if err := e.svc.DeletePhoto(ctx, owner, r.ReviewID, first); err != nil {
		t.Fatal(err)
	}
	gone, err := e.svc.Draft(ctx, owner, r.ReviewID, 2)
	if err != nil {
		t.Fatal(err)
	}
	want("the photo was deleted", gone, "", "")
	want("nobody's cover is picked again", revise(2, `{"title":"지어낸 후기","blocks":[{"type":"image","file":"01_noodle.png"},`+
		`{"type":"text","html":"<p>지어낸 만두가 나왔어요</p>"}]}`), second, CoverAuto)

	covers := 0
	for _, line := range strings.Split(logs.String(), "\n") {
		if !strings.Contains(line, "대표사진") {
			continue
		}
		covers++
		if strings.Contains(line, dimsum) || strings.Contains(line, "가상 국수") || !strings.Contains(line, "auto=") {
			t.Fatalf("the log says only whether the server picked: %s", line)
		}
	}
	if covers != last {
		t.Fatalf("cover log lines = %d, want one per version (%d)", covers, last)
	}
}
