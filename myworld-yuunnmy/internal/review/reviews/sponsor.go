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
sponsorInput applies the review's sponsor code sent one of two ways (T-40dd): sponsorCode, the
site's HTML pasted whole, or sponsorTemplateId with sponsorCodeValue, a registered site template and
the campaign's code value, which Service.mergeTemplate merges. By rawText's rules no key keeps the
review's code, and null or an empty string clears it (both ways clear the same code). Setting both
ways at once is 400, and so is one of the template pair without the other. Setting one way empties
the other's fields. A pasted code is kept after blocks.CleanSponsorCode. A review with a code is
sponsored and one without is not, so sponsoredYn follows the code (T-40bg): no other input sets it.
*/
func sponsorInput(in Input, r *Review, fields map[string]string) {
	code, codeSent, codeOK := rawText(in.SponsorCode)
	tid, tidSent, tidOK := rawText(in.SponsorTemplateID)
	val, valSent, valOK := rawText(in.SponsorCodeValue)
	switch {
	case !codeOK:
		fields["sponsorCode"] = "협찬 코드는 HTML 글자나 null로 넣어 주세요."
	case !tidOK || !valOK:
		fields["sponsorTemplateId"] = "협찬 템플릿과 코드 값은 글자나 null로 넣어 주세요."
	case code != nil && (tid != nil || val != nil):
		fields["sponsorCode"] = "협찬 코드는 직접 붙여 넣기(sponsorCode)와 템플릿(sponsorTemplateId, sponsorCodeValue) 가운데 하나로만 보내 주세요."
	case tidSent != valSent || (tid == nil) != (val == nil):
		fields["sponsorTemplateId"] = "협찬 템플릿(sponsorTemplateId)과 코드 값(sponsorCodeValue)은 함께 보내 주세요."
	case tid != nil:
		if msg := blocks.CheckCodeValue(*val); msg != "" {
			fields["sponsorCodeValue"] = msg
			return
		}
		r.SponsorTemplateID, r.SponsorCodeValue, r.SponsorTemplateName = tid, val, nil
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
mergeTemplate makes the sponsor code of a review that was just given a template and a code value
(sponsorInput checked the pair): the template must be live, and blocks.MergeSponsorTemplate puts
the value in and filters the result, which is what the review keeps. Later edits to the template, or
turning it off, never touch that kept code. Nothing is fetched and nothing goes to the model.
*/
func (s *Service) mergeTemplate(ctx context.Context, in Input, r *Review) error {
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
	clean, msg := blocks.MergeSponsorTemplate(*tmpl, *r.SponsorCodeValue)
	if msg != "" {
		return badRequest(map[string]string{"sponsorCodeValue": msg})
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
