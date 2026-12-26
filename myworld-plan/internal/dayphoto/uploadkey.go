package dayphoto

import (
	"errors"
	"regexp"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// UploadKeyField is the optional text part of an upload that names it: the same upload sent again
// carries the same value and is stored once. It stays out of responses and logs.
const UploadKeyField = "uploadKey"

// ErrAlreadyStored ends the transaction of an upload that turned out to be stored already, so that
// StoreNew removes the files it brought.
var ErrAlreadyStored = errors.New("upload already stored")

var uploadKeyPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// UploadKey reads the upload key of a form, nil when the form has none. One that is not 1 to 64
// letters, digits or hyphens is COMMON400.
func UploadKey(form map[string]string) (*string, error) {
	key, sent := form[UploadKeyField]
	if !sent {
		return nil, nil
	}
	if !uploadKeyPattern.MatchString(key) {
		return nil, response.ErrInvalidRequest
	}
	return &key, nil
}
