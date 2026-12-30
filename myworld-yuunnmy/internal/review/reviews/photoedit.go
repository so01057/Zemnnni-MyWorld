package reviews

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/vision"
)

// PhotoInput is the photo PATCH body. Every field is raw so no key (keep) differs from null or an
// empty string (clear). Menu is one of the review's menus names, or blocks.NoMenu ("__none__") for
// a photo that is no dish. Kind is one of the vision kinds (exterior, interior, menuboard, side,
// food, other) and wins over the analysis. Use is IN or OUT: whether the photo goes into the draft.
type PhotoInput struct {
	Caption json.RawMessage `json:"caption"`
	Menu    json.RawMessage `json:"menu"`
	Kind    json.RawMessage `json:"kind"`
	Use     json.RawMessage `json:"use"`
}

// PhotoEdit is what a photo PATCH changes: a field is written only when its Set flag is on.
type PhotoEdit struct {
	SetCaption bool
	Caption    *string
	SetMenu    bool
	Menu       *string
	SetKind    bool
	Kind       *string
	SetUse     bool
	Use        *string
}

// Photo use overrides.
const (
	UseIn  = "IN"
	UseOut = "OUT"
)

/* errMenuTag is the 400 of a menu that is not one of the review's menus names nor blocks.NoMenu. */
func errMenuTag() error {
	return badRequest(map[string]string{"menu": "이 리뷰의 시킨 메뉴 이름이나 \"" + blocks.NoMenu + "\"(메뉴 아님), null을 넣어 주세요."})
}

/* hasMenu reports whether name is one of menus, as the review stores them. */
func hasMenu(menus []blocks.Menu, name string) bool {
	for _, m := range menus {
		if m.Name == name {
			return true
		}
	}
	return false
}

/*
edit checks in against the review's menus: a caption of at most MaxCaption characters, a menu that
is one of menus or blocks.NoMenu. The repository checks the menu again under the review's lock.
*/
func (in PhotoInput) edit(menus []blocks.Menu) (PhotoEdit, error) {
	var e PhotoEdit
	fields := map[string]string{}
	c, sent, ok := rawText(in.Caption)
	switch {
	case !ok:
		fields["caption"] = "글자나 null을 넣어 주세요."
	case c != nil && utf8.RuneCountInString(*c) > MaxCaption:
		fields["caption"] = fmt.Sprintf("%d자까지 넣을 수 있습니다.", MaxCaption)
	}
	e.SetCaption, e.Caption = sent, c
	m, sent, ok := rawText(in.Menu)
	if !ok || (m != nil && *m != blocks.NoMenu && !hasMenu(menus, *m)) {
		return e, errMenuTag()
	}
	e.SetMenu, e.Menu = sent, m
	k, sent, ok := rawText(in.Kind)
	if !ok || (k != nil && !vision.ValidKind(*k)) {
		fields["kind"] = "exterior, interior, menuboard, side, food, other 중 하나나 null을 넣어 주세요."
	}
	e.SetKind, e.Kind = sent, k
	u, sent, ok := rawText(in.Use)
	if !ok || (u != nil && *u != UseIn && *u != UseOut) {
		fields["use"] = "IN, OUT, null 중 하나를 넣어 주세요."
	}
	e.SetUse, e.Use = sent, u
	if len(fields) > 0 {
		return e, badRequest(fields)
	}
	return e, nil
}

// UpdatePhoto sets or clears one photo's caption, menu tag, kind and use; a field left out stays.
func (s *Service) UpdatePhoto(ctx context.Context, a Actor, id, photoID string, in PhotoInput) (Photo, error) {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return Photo{}, err
	}
	e, err := in.edit(r.Menus)
	if err != nil {
		return Photo{}, err
	}
	if err := s.store.UpdatePhoto(ctx, id, photoID, e, a.ID); err != nil {
		return Photo{}, err
	}
	return s.photo(ctx, id, photoID)
}

/*
briefPhoto is a photo as the writer and the checks know it: export name, when it was taken, caption, tag, the owner's
IN or OUT, and what the analysis saw with the owner's word over it, its confidence and a menu
board's lines (nil Seen when the photo has no analysis).
*/
func briefPhoto(p Photo) blocks.Photo {
	ph := blocks.Photo{File: p.FileName, TakenAt: p.TakenAt}
	if p.Caption != nil {
		ph.Caption = *p.Caption
	}
	if p.Menu != nil {
		ph.Menu = *p.Menu
	}
	if p.Use != nil {
		ph.Use = *p.Use
	}
	if p.Analysis != nil {
		e := vision.Resolve(p.Analysis, p.Kind, p.Menu)
		seen := &blocks.PhotoInsight{KindByOwner: e.KindBy == vision.ByOwner, MenuByOwner: e.MenuBy == vision.ByOwner,
			Score: p.Analysis.Score, Note: p.Analysis.Note, Confidence: p.Analysis.Confidence, MenuRead: p.Analysis.MenuRead}
		for _, it := range p.Analysis.MenuItems {
			seen.MenuItems = append(seen.MenuItems, blocks.MenuLine{Name: it.Name, Price: it.Price})
		}
		if e.Kind != nil {
			seen.Kind = vision.Labels[*e.Kind]
		}
		if e.Menu != nil {
			seen.Menu = *e.Menu
		}
		ph.Seen = seen
	}
	return ph
}
