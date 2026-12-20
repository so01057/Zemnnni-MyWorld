package reviews

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxExtraRequest is the most characters of a review's extra request to the writer.
const MaxExtraRequest = 1000

/*
extraRequest applies the extraRequest sent, by rawText's rules: no key keeps the review's request,
null or an empty string (after trimming) clears it, and a string of at most MaxExtraRequest
characters sets it, trimmed, its line breaks kept as \n.
*/
func extraRequest(raw json.RawMessage, r *Review, fields map[string]string) {
	v, sent, ok := rawText(raw)
	switch {
	case !ok:
		fields["extraRequest"] = "추가 요청은 글자나 null로 넣어 주세요."
	case !sent:
	case v == nil:
		r.ExtraRequest = nil
	default:
		s := strings.ReplaceAll(strings.ReplaceAll(*v, "\r\n", "\n"), "\r", "\n")
		if utf8.RuneCountInString(s) > MaxExtraRequest {
			fields["extraRequest"] = fmt.Sprintf("추가 요청은 %d자까지 넣을 수 있습니다.", MaxExtraRequest)
			return
		}
		r.ExtraRequest = &s
	}
}

/* reviewRequest is the review's extra request, empty when it has none. */
func reviewRequest(r *Review) string {
	if r.ExtraRequest == nil {
		return ""
	}
	return *r.ExtraRequest
}
