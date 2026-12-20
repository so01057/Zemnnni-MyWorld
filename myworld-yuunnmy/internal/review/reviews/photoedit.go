package reviews

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

// PhotoInput is the photo PATCH body. Both fields are raw so no key (keep) differs from null or an
// empty string (clear). Menu is one of the review's menus names, or blocks.NoMenu ("__none__") for
// a photo that is no dish.
type PhotoInput struct {
	Caption json.RawMessage `json:"caption"`
	Menu    json.RawMessage `json:"menu"`
}

// PhotoEdit is what a photo PATCH changes: a field is written only when its Set flag is on.
type PhotoEdit struct {
	SetCaption bool
	Caption    *string
	SetMenu    bool
	Menu       *string
}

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
	if len(fields) > 0 {
		return e, badRequest(fields)
	}
	return e, nil
}

// UpdatePhoto sets or clears one photo's caption and menu tag; a field left out stays.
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

/* briefPhoto is a photo as the writer and the checks know it: export name, caption and tag. */
func briefPhoto(p Photo) blocks.Photo {
	ph := blocks.Photo{File: p.FileName}
	if p.Caption != nil {
		ph.Caption = *p.Caption
	}
	if p.Menu != nil {
		ph.Menu = *p.Menu
	}
	return ph
}
