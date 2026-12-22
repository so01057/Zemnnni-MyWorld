package reviews

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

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

/* keptCover is cover while doc still uses it (coverIn), nil once it does not. */
func keptCover(cover *string, photos []Photo, doc []blocks.Block) *string {
	if coverIn(cover, photos, doc) {
		return cover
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
