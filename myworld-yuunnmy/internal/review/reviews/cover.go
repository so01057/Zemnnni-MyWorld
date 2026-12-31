package reviews

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/vision"
)

// Who decided a draft's cover (coverPick.by).
const (
	CoverAuto  = "AUTO"
	CoverOwner = "OWNER"
)

/*
coverPick is a draft's cover photo and the one kept beside it, Auto: the photo the server picked, or
the one the owner took off. Who decided the cover is read by comparing the two (by), never stored,
so a cover changed by a server that knows only PhotoID still reads as the owner's.
*/
type coverPick struct {
	PhotoID *string
	Auto    *string
}

/*
by is who decided the cover: CoverAuto when it is the photo in Auto, CoverOwner when it is any other
or was taken off (no cover, but Auto is there), and nil when nobody did.
*/
func (c coverPick) by() *string {
	switch {
	case c.PhotoID == nil && c.Auto == nil:
		return nil
	case c.PhotoID != nil && c.Auto != nil && *c.PhotoID == *c.Auto:
		return new(CoverAuto)
	}
	return new(CoverOwner)
}

/* auto reports whether the cover is the server's pick. */
func (c coverPick) auto() bool {
	by := c.by()
	return by != nil && *by == CoverAuto
}

/* cover is the draft's cover as it is stored. */
func (d Draft) cover() coverPick { return coverPick{PhotoID: d.CoverPhotoID, Auto: d.AutoCoverPhotoID} }

/* MarshalJSON adds coverBy, who decided the cover (coverPick.by), to the draft's own fields. */
func (d Draft) MarshalJSON() ([]byte, error) {
	type fields Draft
	return json.Marshal(struct {
		fields
		CoverBy *string `json:"coverBy"`
	}{fields(d), d.cover().by()})
}

/*
ownerTags reads the tags of a PUT (T-40da): no key keeps the draft's (nil, false), so an older
screen that does not send them never clears them; null or [] clears them. Each tag is cleaned like
a suggested one (blocks.CleanTag) and must then be blocks.TagMinChars to blocks.TagMaxChars long,
repeats count once, and at most blocks.MaxTags are taken; anything else is 400 errors.tags. The
owner's own list is not filled up and may be empty.
*/
func ownerTags(raw json.RawMessage) ([]string, bool, error) {
	if len(raw) == 0 {
		return nil, false, nil
	}
	bad := badRequest(map[string]string{"tags": fmt.Sprintf("태그는 한글·영문·숫자 %d~%d자로 %d개까지 넣어 주세요.",
		blocks.TagMinChars, blocks.TagMaxChars, blocks.MaxTags)})
	var in []string
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, false, bad
	}
	out := []string{}
	seen := map[string]bool{}
	for _, s := range in {
		t := blocks.CleanTag(s)
		if !blocks.ValidTag(t) {
			return nil, false, bad
		}
		if k := strings.ToLower(t); !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	if len(out) > blocks.MaxTags {
		return nil, false, bad
	}
	return out, true, nil
}

/*
ownerCover reads the cover of a PUT: no key keeps the draft's (nil, false), null clears it, and a
photo id sets it, which coverIn then checks. Anything but a string or null is 400 errors.coverPhotoId.
*/
func ownerCover(raw json.RawMessage) (*string, bool, error) {
	if len(raw) == 0 {
		return nil, false, nil
	}
	if string(raw) == "null" {
		return nil, true, nil
	}
	var id string
	if err := json.Unmarshal(raw, &id); err != nil {
		return nil, false, errCover
	}
	return &id, true, nil
}

var errCover = badRequest(map[string]string{"coverPhotoId": "대표사진은 이 초안에 넣은 이 리뷰의 사진에서 골라 주세요."})

/*
coverIn is cover when it is one of the review's photos that doc's photo blocks use, and false
otherwise. A nil cover is always fine.
*/
func coverIn(cover *string, photos []Photo, doc []blocks.Block) bool {
	if cover == nil {
		return true
	}
	used := map[string]bool{}
	for _, b := range doc {
		for _, f := range blocks.PhotoFiles(b) {
			used[f] = true
		}
	}
	for _, p := range photos {
		if p.PhotoID == *cover {
			return used[p.FileName]
		}
	}
	return false
}

/*
editedCover is the cover after an owner's edit whose blocks are doc. picked is what the edit sent
(set is false when it sent none), already checked by coverIn. A photo other than the kept one is the
owner's, also when it is one the server picked before. Taking the cover off keeps Auto, or puts the
photo taken off there when it is empty. A cover the edit took out of the blocks, with no other photo
picked, is nobody's: a screen sends null then too, and that is not the owner taking the cover off.
Nothing is picked here.
*/
func editedCover(was coverPick, picked *string, set bool, photos []Photo, doc []blocks.Block) coverPick {
	switch {
	case set && picked != nil && (was.PhotoID == nil || *was.PhotoID != *picked):
		return coverPick{PhotoID: picked}
	case !coverIn(was.PhotoID, photos, doc):
		return coverPick{}
	case set && picked == nil && was.PhotoID != nil:
		return coverPick{Auto: cmp.Or(was.Auto, was.PhotoID)}
	}
	return was
}

/*
nextCover is the cover of a new version whose blocks are doc, from its base version's (the zero
coverPick on a first draft). The owner's word stays: their photo while doc uses it, and no cover when
they took it off. The server's own pick stays while doc uses it and it still shows an ordered dish.
Anything else is picked again (mainCover), except in a vlog, which gets none by itself.
*/
func nextCover(was coverPick, vlog bool, mainMenu string, menus []blocks.Menu, photos []Photo, doc []blocks.Block) coverPick {
	if was.PhotoID == nil && was.Auto != nil {
		return was
	}
	if was.PhotoID != nil && coverIn(was.PhotoID, photos, doc) &&
		(!was.auto() || showsDish(*was.PhotoID, menus, photos)) {
		return was
	}
	if vlog {
		return coverPick{}
	}
	id := mainCover(mainMenu, menus, photos, doc)
	if id == nil {
		return coverPick{}
	}
	return coverPick{PhotoID: id, Auto: id}
}

/* showsDish reports whether the photo is a food photo of one of menus. */
func showsDish(photoID string, menus []blocks.Menu, photos []Photo) bool {
	return slices.ContainsFunc(photos, func(p Photo) bool {
		dish, _ := dishOf(p)
		return p.PhotoID == photoID && hasMenu(menus, dish)
	})
}

/*
dishOf is the dish a food photo of a store review shows, the owner's word before the analysis
(vision.Resolve), and its score, 0 when it was not analysed. The dish is empty for any other photo
and for food nobody knows.
*/
func dishOf(p Photo) (string, int) {
	a := p.Analysis
	if a != nil && !a.For(blocks.PostReview) {
		a = nil
	}
	e := vision.Resolve(a, p.Kind, p.Menu)
	if e.Kind == nil || *e.Kind != vision.KindFood || e.Menu == nil {
		return "", 0
	}
	if e.Score == nil {
		return *e.Menu, 0
	}
	return *e.Menu, *e.Score
}

/*
mainCover is the photo of doc that shows the meal's main dish best (T-40dw), nil when doc has no
photo of an ordered dish. The dishes are tried in order until one has a photo: mainMenu, the
writer's choice, when it is one of menus; then the dearest, the one with more photos in doc when
prices are the same or missing, and the one listed first. Of a dish's photos the highest score wins,
then one standing alone (an image block) over one in a group, then the one that comes first in doc.
*/
func mainCover(mainMenu string, menus []blocks.Menu, photos []Photo, doc []blocks.Block) *string {
	type shot struct {
		id           string
		score, alone int
	}
	byFile := map[string]Photo{}
	for _, p := range photos {
		byFile[p.FileName] = p
	}
	shots := map[string][]shot{}
	for _, b := range doc {
		alone := 0
		if b.Type == blocks.TypeImage {
			alone = 1
		}
		for _, f := range blocks.PhotoFiles(b) {
			p, ok := byFile[f]
			if !ok {
				continue
			}
			if dish, score := dishOf(p); dish != "" {
				shots[dish] = append(shots[dish], shot{id: p.PhotoID, score: score, alone: alone})
			}
		}
	}
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	isMain := func(m blocks.Menu) int {
		if mainMenu != "" && oneLine(m.Name) == oneLine(mainMenu) {
			return 1
		}
		return 0
	}
	order := slices.Clone(menus)
	slices.SortStableFunc(order, func(a, b blocks.Menu) int {
		return cmp.Or(cmp.Compare(isMain(b), isMain(a)), cmp.Compare(b.Won(), a.Won()), cmp.Compare(len(shots[b.Name]), len(shots[a.Name])))
	})
	for _, m := range order {
		of := shots[m.Name]
		if len(of) == 0 {
			continue
		}
		slices.SortStableFunc(of, func(a, b shot) int {
			return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(b.alone, a.alone))
		})
		return &of[0].id
	}
	return nil
}

/* coverFile is the file name of the cover photo, nil when there is none or it is gone. */
func coverFile(cover *string, photos []Photo) *string {
	if cover == nil {
		return nil
	}
	for _, p := range photos {
		if p.PhotoID == *cover {
			return &p.FileName
		}
	}
	return nil
}

/* coverZipFile is the cover photo's name inside photos.zip of draft d, nil when there is none or it is gone. */
func coverZipFile(d *Draft, photos []Photo) *string {
	if d.CoverPhotoID == nil {
		return nil
	}
	for _, z := range zipOrder(d, photos) {
		if z.PhotoID == *d.CoverPhotoID {
			return &z.Name
		}
	}
	return nil
}
