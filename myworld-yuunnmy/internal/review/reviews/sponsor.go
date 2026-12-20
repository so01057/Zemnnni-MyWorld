package reviews

import (
	"encoding/json"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/*
rawText reads a field where no key keeps the review's value, null or an empty string clears it and
a string sets it (sponsorCode). sent is true when the key was there; ok is false when its value is
neither a string nor null.
*/
func rawText(raw json.RawMessage) (v *string, sent bool, ok bool) {
	if len(raw) == 0 {
		return nil, false, true
	}
	if strings.TrimSpace(string(raw)) == "null" {
		return nil, true, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, true, false
	}
	return optional(s), true, true
}

/*
sponsorCode applies the sponsorCode sent, by rawText's rules: no key keeps the review's code, null
or an empty string clears it, a string sets it after blocks.CleanSponsorCode (the cleaned HTML is
what is kept). A review with a code is sponsored and one without is not, so sponsoredYn follows
the code here (T-40bg): no other input sets it.
*/
func sponsorCode(raw json.RawMessage, r *Review, fields map[string]string) {
	code, sent, ok := rawText(raw)
	switch {
	case !ok:
		fields["sponsorCode"] = "협찬 코드는 HTML 글자나 null로 넣어 주세요."
	case !sent:
	case code == nil:
		r.SponsorCode = nil
	default:
		clean, _, msg := blocks.CleanSponsorCode(*code)
		if msg != "" {
			fields["sponsorCode"] = msg
			return
		}
		r.SponsorCode = &clean
	}
	r.SponsoredYn = sponsoredYn(r.SponsorCode)
}

/* sponsoredYn is Y for a review with a sponsor code, else N. */
func sponsoredYn(code *string) string {
	if code != nil && *code != "" {
		return "Y"
	}
	return "N"
}

/* reviewCode is the review's sponsor code, empty when it has none. */
func reviewCode(r *Review) string {
	if r.SponsorCode == nil {
		return ""
	}
	return *r.SponsorCode
}
