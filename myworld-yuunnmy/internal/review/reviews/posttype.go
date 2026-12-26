package reviews

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* vlog reports whether the review is a vlog. */
func (r *Review) vlog() bool { return r.PostType == blocks.PostVlog }

/*
applyPostType writes the post type sent over r and reports whether it changed. No type keeps the
review's own, a store review for a new one. A review with a draft, or one being made, keeps its type
(REVIEW046; the repository checks again under the lock). The place goes along: a store review's
becomes the vlog's first, and a vlog's only one the store review's. Two or more are the owner's to
cut first (REVIEW047), never dropped here.
*/
func (in Input) applyPostType(r *Review, create bool, fields map[string]string) (changed bool, err error) {
	if in.PostType == nil || *in.PostType == r.PostType {
		return false, nil
	}
	if !blocks.ValidPostType(*in.PostType) {
		fields["postType"] = blocks.PostReview + "나 " + blocks.PostVlog + "를 넣어 주세요."
		return false, nil
	}
	switch {
	case create:
	case r.DraftingYn == "Y":
		return false, ErrPostTypeDrafting
	case r.LatestDraft != nil:
		return false, ErrPostTypeDrafted
	case len(r.Places) > 1:
		return false, ErrTooManyPlaces
	}
	r.PostType = *in.PostType
	place := r.Place
	if len(r.Places) == 1 {
		place = &r.Places[0]
	}
	r.Place, r.Places = place, []blocks.Place{}
	if r.vlog() && place != nil {
		r.Place, r.Places = nil, []blocks.Place{*place}
	}
	return true, nil
}

/*
applyPlaces writes the place or the places sent over r. Each post type has its own key; the other
one is refused unless it says none (null, or [] for places).
*/
func (in Input) applyPlaces(r *Review, fields map[string]string) {
	if len(in.Place) > 0 {
		p, msg := placeOf(in.Place)
		if r.vlog() && (p != nil || msg != "") {
			msg = "vlog에는 place 대신 places를 보내 주세요."
		}
		if msg != "" {
			fields["place"] = msg
		}
		if !r.vlog() {
			r.Place = p
		}
	}
	if len(in.Places) > 0 {
		ps, msg := placesOf(in.Places)
		if !r.vlog() && (len(ps) > 0 || msg != "") {
			msg = "맛집 리뷰에는 places 대신 place를 보내 주세요."
		}
		if msg != "" {
			fields["places"] = msg
		}
		if r.vlog() {
			r.Places = ps
		}
	}
}

/*
placesOf reads the places sent, in the order visited: null is none, at most MaxPlaces, each checked
by blocks.Place.Clean. The same name at the same address twice is refused, since nothing could tell
their cards apart; two branches of one name are fine.
*/
func placesOf(raw json.RawMessage) ([]blocks.Place, string) {
	out := []blocks.Place{}
	var in []json.RawMessage
	if err := json.Unmarshal(raw, &in); err != nil {
		return out, "장소 목록은 장소 객체의 배열이어야 합니다."
	}
	if len(in) > MaxPlaces {
		return out, fmt.Sprintf("장소는 %d개까지 넣을 수 있습니다.", MaxPlaces)
	}
	seen := map[[2]string]bool{}
	for i, x := range in {
		p, msg := placeOf(x)
		if p == nil && msg == "" {
			msg = "장소가 비어 있습니다."
		}
		if msg != "" {
			return out, fmt.Sprintf("%d번째 장소: %s", i+1, msg)
		}
		key := [2]string{strings.Join(strings.Fields(p.Name), " "), p.Where()}
		if seen[key] {
			return out, fmt.Sprintf("%d번째 장소: 이름과 주소가 같은 장소가 이미 있습니다.", i+1)
		}
		seen[key] = true
		out = append(out, *p)
	}
	return out, ""
}
