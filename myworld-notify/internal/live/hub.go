package live

import (
	"net/http"
	"sync"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

/* Why a connection was closed from the server side. They appear in logs only. */
const (
	reasonSlow     = "slow"
	reasonKicked   = "kicked"
	reasonShutdown = "shutdown"
)

var (
	errTooMany = &response.Error{Status: http.StatusTooManyRequests, Code: "COMMON429", Detail: "동시에 열 수 있는 실시간 연결 수를 넘었습니다."}
	errClosing = &response.Error{Status: http.StatusServiceUnavailable, Code: "COMMON503", Detail: "서버가 내려가는 중입니다. 잠시 후 다시 연결해 주세요."}
)

/* conn is one open stream. out holds frames waiting to be written; done is closed when the server ends it. */
type conn struct {
	user   string
	out    chan []byte
	done   chan struct{}
	reason string
}

/*
hub is this pod's open connections by user. Nothing in it blocks: a frame that does not fit a
connection's buffer ends that connection, so one stalled reader never holds back the others.
*/
type hub struct {
	mu         sync.Mutex
	byUser     map[string]map[*conn]struct{}
	closed     bool
	maxPerUser int
	buffer     int
}

func newHub(maxPerUser, buffer int) *hub {
	return &hub{byUser: map[string]map[*conn]struct{}{}, maxPerUser: maxPerUser, buffer: buffer}
}

func (h *hub) join(user string) (*conn, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, errClosing
	}
	if len(h.byUser[user]) >= h.maxPerUser {
		return nil, errTooMany
	}
	c := &conn{user: user, out: make(chan []byte, h.buffer), done: make(chan struct{})}
	if h.byUser[user] == nil {
		h.byUser[user] = map[*conn]struct{}{}
	}
	h.byUser[user][c] = struct{}{}
	return c, nil
}

/* leave forgets a connection whose handler is returning. */
func (h *hub) leave(c *conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.remove(c)
}

func (h *hub) has(user string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.byUser[user]) > 0
}

func (h *hub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, set := range h.byUser {
		n += len(set)
	}
	return n
}

/* send queues one frame for every connection of the user. */
func (h *hub) send(user string, frame []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.byUser[user] {
		h.offer(c, frame)
	}
}

/* broadcast queues one frame for every connection. */
func (h *hub) broadcast(frame []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, set := range h.byUser {
		for c := range set {
			h.offer(c, frame)
		}
	}
}

/* kick ends every connection of the user. */
func (h *hub) kick(user string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.byUser[user] {
		h.end(c, reasonKicked)
	}
}

/* close ends every connection and refuses new ones. */
func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, set := range h.byUser {
		for c := range set {
			h.end(c, reasonShutdown)
		}
	}
}

func (h *hub) offer(c *conn, frame []byte) {
	select {
	case c.out <- frame:
	default:
		h.end(c, reasonSlow)
	}
}

func (h *hub) end(c *conn, reason string) {
	if !h.remove(c) {
		return
	}
	c.reason = reason
	close(c.done)
}

func (h *hub) remove(c *conn) bool {
	set := h.byUser[c.user]
	if _, ok := set[c]; !ok {
		return false
	}
	delete(set, c)
	if len(set) == 0 {
		delete(h.byUser, c.user)
	}
	return true
}
