// Package ids holds the data identity rules shared by every myworld service:
// ULID keys and 'Y'/'N' flags (zstack principle-data-identity).
package ids

import (
	"crypto/rand"
	"time"

	"github.com/oklog/ulid/v2"
)

// Yes and No are the only values a *_yn column holds.
const (
	Yes = "Y"
	No  = "N"
)

// YN turns a bool into 'Y' or 'N'.
func YN(b bool) string {
	if b {
		return Yes
	}
	return No
}

// NewULID returns a new 26-character ULID, sortable by creation time.
func NewULID() string {
	return ulid.MustNew(ulid.Timestamp(time.Now()), rand.Reader).String()
}
