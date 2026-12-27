package reviews

import (
	"context"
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
sponsorInput applies the review's sponsor code sent one of two ways: sponsorCode, the site's HTML
pasted whole, or sponsorTemplateId, a registered site template whose HTML Service.useTemplate puts
in. By rawText's rules no key keeps the review's code, and null or an empty string clears it (both
ways clear the same code). Setting both ways at once is 400. The old screens send the campaign's
sponsorCodeValue next to the template: it is ignored whatever it holds (T-139a), and without a
template it is 400. Setting one way empties the other's fields. A pasted code is kept after
blocks.CleanSponsorCode. A review with a code is sponsored and one without is not, so sponsoredYn
follows the code (T-40bg): no other input sets it.
*/
func sponsorInput(in Input, r *Review, fields map[string]string) {
	code, codeSent, codeOK := rawText(in.SponsorCode)
	tid, tidSent, tidOK := rawText(in.SponsorTemplateID)
	val, valSent, valOK := rawText(in.SponsorCodeValue)
	switch {
	case !codeOK:
		fields["sponsorCode"] = "협찬 코드는 HTML 글자나 null로 넣어 주세요."
	case !tidOK:
		fields["sponsorTemplateId"] = "협찬 템플릿은 글자나 null로 넣어 주세요."
	case code != nil && tid != nil:
		fields["sponsorCode"] = "협찬 코드는 직접 붙여 넣기(sponsorCode)와 템플릿(sponsorTemplateId) 가운데 하나로만 보내 주세요."
	case tid != nil:
		r.SponsorTemplateID, r.SponsorCodeValue, r.SponsorTemplateName = tid, nil, nil
	case !valOK || val != nil || valSent && !tidSent:
		fields["sponsorTemplateId"] = "코드 값(sponsorCodeValue)만 보낼 수 없습니다. 협찬 템플릿(sponsorTemplateId)을 골라 주세요."
	case code != nil:
		clean, _, msg := blocks.CleanSponsorCode(*code)
		if msg != "" {
			fields["sponsorCode"] = msg
			return
		}
		r.SponsorCode, r.SponsorTemplateID, r.SponsorCodeValue, r.SponsorTemplateName = &clean, nil, nil, nil
	case codeSent || tidSent:
		r.SponsorCode, r.SponsorTemplateID, r.SponsorCodeValue, r.SponsorTemplateName = nil, nil, nil, nil
	}
	r.SponsoredYn = sponsoredYn(r.SponsorCode)
}

/*
useTemplate makes the sponsor code of a review that was just given a template: the template must be
live, and its HTML filtered by blocks.CleanSponsorCode is what the review keeps. A live template can
still hold blocks.CodePlaceholder, when a server from before T-139a registered it after 00022 ran: its
links would be broken, so it is refused. Later edits to the template, or turning it off, never touch
the kept code. Nothing is fetched and nothing goes to the model.
*/
func (s *Service) useTemplate(ctx context.Context, in Input, r *Review) error {
	if tid, _, _ := rawText(in.SponsorTemplateID); tid == nil {
		return nil
	}
	tmpl, err := s.store.SponsorTemplateHTML(ctx, *r.SponsorTemplateID)
	if err != nil {
		return err
	}
	if tmpl == nil {
		return badRequest(map[string]string{"sponsorTemplateId": "쓸 수 있는 협찬 템플릿을 골라 주세요."})
	}
	clean, _, msg := blocks.CleanSponsorCode(*tmpl)
	if msg != "" {
		return badRequest(map[string]string{"sponsorTemplateId": msg})
	}
	if strings.Contains(clean, blocks.CodePlaceholder) {
		return badRequest(map[string]string{"sponsorTemplateId": "이 협찬 템플릿에는 " + blocks.CodePlaceholder +
			"가 남아 있어 쓸 수 없습니다. 다른 템플릿을 고르거나 협찬 코드를 직접 붙여 넣어 주세요."})
	}
	r.SponsorCode = &clean
	r.SponsoredYn = sponsoredYn(r.SponsorCode)
	return nil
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
