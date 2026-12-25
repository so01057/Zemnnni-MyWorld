package stock

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

// failKind names why a market data call failed, without anything the other server sent: the
// HTTP status of a refusal ("http-503"), "timeout", "canceled", "connect" for a call that got no
// answer, and "response" for an answer that could not be read. status is 0 unless it is a refusal.
func failKind(err error) (kind string, status int) {
	var st *httpx.StatusError
	var netErr net.Error
	switch {
	case errors.As(err, &st):
		return "http-" + strconv.Itoa(st.Status), st.Status
	case errors.Is(err, context.Canceled):
		return "canceled", 0
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "timeout", 0
	case errors.As(err, &netErr):
		return "connect", 0
	}
	return "response", 0
}

// failLogEvery is how often the same kind of failure is logged. The dashboard asks a quote for
// every hand-written stock every few seconds, so a server that is down would write a line each.
const failLogEvery = time.Minute

// failLog lets one line per kind of failure through in failLogEvery and counts the ones it held
// back, the rule the dashboard uses for a failing account. The zero value is ready to use.
type failLog struct {
	mu   sync.Mutex
	now  func() time.Time
	seen map[string]*heldLines
}

type heldLines struct {
	at   time.Time
	held int
}

// pass reports whether a failure of this kind is to be logged now, and how many of its kind
// were held back since the last logged one.
func (l *failLog) pass(kind string) (log bool, repeated int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.now != nil {
		now = l.now()
	}
	e := l.seen[kind]
	if e != nil && now.Sub(e.at) < failLogEvery {
		e.held++
		return false, 0
	}
	if e != nil {
		repeated = e.held
	}
	if l.seen == nil {
		l.seen = map[string]*heldLines{}
	}
	l.seen[kind] = &heldLines{at: now}
	return true, repeated
}
