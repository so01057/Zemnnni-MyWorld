package reviews

import (
	"encoding/json"
	"regexp"
)

/* requestKeyShape is what a request key may be: 16 to 64 letters, digits, _ or -. */
var requestKeyShape = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

/*
requestKey reads the requestKey of a POST: no key or null is nil, a request that makes a review each
time it comes. Anything else must have requestKeyShape as it is, untrimmed; if not, 400 COMMON400
errors.requestKey.
*/
func requestKey(raw json.RawMessage) (*string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var key *string
	if err := json.Unmarshal(raw, &key); err != nil || (key != nil && !requestKeyShape.MatchString(*key)) {
		return nil, badRequest(map[string]string{"requestKey": "요청 키는 영문, 숫자, _, -로 16자부터 64자까지 넣어 주세요."})
	}
	return key, nil
}
