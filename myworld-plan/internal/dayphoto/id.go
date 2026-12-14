package dayphoto

import (
	"crypto/rand"
	"strings"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

/*
 * newID is a lowercase ULID that always sorts after the previous one from this process, even
 * within the same millisecond. Lists and history order by create_dt and then id, and deleting
 * a cover writes the DELETE and the COVER rows with the same create_dt: random ULIDs (what
 * platform.NewID gives) would put those two in either order.
 */
var (
	idMu      sync.Mutex
	idEntropy = ulid.Monotonic(rand.Reader, 0)
)

func newID() string {
	idMu.Lock()
	defer idMu.Unlock()
	return strings.ToLower(ulid.MustNew(ulid.Timestamp(time.Now()), idEntropy).String())
}
