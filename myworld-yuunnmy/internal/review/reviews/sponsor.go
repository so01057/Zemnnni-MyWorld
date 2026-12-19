package reviews

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/*
SponsorInfo is the sponsor a review picked, as the draft, the export and the zip need it. The
admin side of sponsors is the sponsors package; this is the review's read of the same row.
*/
type SponsorInfo struct {
	SponsorID         string
	Name              string
	LinkURL           *string
	SponsorText       *string
	ActiveYn          string
	BannerObjectKey   *string
	BannerContentType *string
	BannerSize        *int64
}

/* hasBanner reports whether the sponsor has a banner in the bucket. */
func (x *SponsorInfo) hasBanner() bool {
	return x != nil && x.BannerObjectKey != nil && x.BannerContentType != nil
}

/* bannerFile is the banner's export name, 00_협찬배너.<ext>. */
func (x *SponsorInfo) bannerFile() string { return blocks.BannerFile(*x.BannerContentType) }

/* bannerURL is where members read the banner, the sponsors package's view endpoint. */
func (s *Service) bannerURL(sponsorID string) string {
	return s.basePath + "/sponsors/" + sponsorID + "/banner"
}

/*
sponsorID reads the sponsorId sent: no key keeps the review's, null or an empty string clears it,
a string picks that sponsor. sent is true when a sponsor was picked.
*/
func sponsorID(raw json.RawMessage) (id *string, sent bool, ok bool) {
	if len(raw) == 0 {
		return nil, false, true
	}
	if strings.TrimSpace(string(raw)) == "null" {
		return nil, true, true
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, true, false
	}
	return optional(v), true, true
}

/*
checkSponsor refuses a picked sponsor that is not active, so a review never points at a typo or a
sponsor taken off the list. A request that picks none leaves the review's sponsor unchecked: one
picked before stays even after an admin turns it off.
*/
func (s *Service) checkSponsor(ctx context.Context, in Input, r *Review) error {
	id, sent, _ := sponsorID(in.SponsorID)
	if !sent || id == nil {
		return nil
	}
	x, err := s.store.Sponsor(ctx, *r.SponsorID)
	if err != nil {
		return err
	}
	if x == nil || x.ActiveYn != "Y" {
		return badRequest(map[string]string{"sponsorId": "쓸 수 있는 협찬처를 골라 주세요."})
	}
	return nil
}

/* sponsor is the review's sponsor when the review is sponsored and picked one, else nil. */
func (s *Service) sponsor(ctx context.Context, r *Review) (*SponsorInfo, error) {
	if r.SponsoredYn != "Y" || r.SponsorID == nil {
		return nil, nil
	}
	return s.store.Sponsor(ctx, *r.SponsorID)
}

/*
notice is the sponsor notice a sponsored review opens with: the review's own text first, then the
sponsor's, then blocks.DefaultSponsorText.
*/
func notice(r *Review, x *SponsorInfo) string {
	if r.SponsorText != nil && strings.TrimSpace(*r.SponsorText) != "" {
		return strings.TrimSpace(*r.SponsorText)
	}
	if x != nil && x.SponsorText != nil && strings.TrimSpace(*x.SponsorText) != "" {
		return strings.TrimSpace(*x.SponsorText)
	}
	return blocks.DefaultSponsorText
}

/* draftSponsor is the sponsor as the draft's top shows it, nil when there is none. */
func draftSponsor(x *SponsorInfo) *blocks.Sponsor {
	if x == nil {
		return nil
	}
	out := &blocks.Sponsor{ID: x.SponsorID, Name: x.Name}
	if x.LinkURL != nil {
		out.LinkURL = *x.LinkURL
	}
	if x.hasBanner() {
		out.BannerFile = x.bannerFile()
	}
	return out
}
