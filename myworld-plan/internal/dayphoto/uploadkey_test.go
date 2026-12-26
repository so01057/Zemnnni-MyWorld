package dayphoto

import (
	"errors"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

func TestUploadKey(t *testing.T) {
	if key, err := UploadKey(map[string]string{"title": "x"}); key != nil || err != nil {
		t.Errorf("no key: %v, %v", key, err)
	}
	for _, good := range []string{"a", "Try-1", strings.Repeat("k", 64)} {
		if key, err := UploadKey(map[string]string{UploadKeyField: good}); err != nil || key == nil || *key != good {
			t.Errorf("%q: %v, %v", good, key, err)
		}
	}
	for _, bad := range []string{"", " ", "a b", "a_b", "a\n", "키", "a/b", strings.Repeat("k", 65)} {
		if key, err := UploadKey(map[string]string{UploadKeyField: bad}); !errors.Is(err, response.ErrInvalidRequest) {
			t.Errorf("%q: %v, %v", bad, key, err)
		}
	}
}
