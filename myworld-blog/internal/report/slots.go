package report

import (
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Limits on saves handled at the same time.
const (
	MaxSaves     = 16
	MaxUserSaves = 3

	// saveReadLimit is how long a client may take to send one report.
	saveReadLimit = 10 * time.Second
	busyRetry     = 3 * time.Second
)

var (
	errBusy = &response.Error{Status: http.StatusTooManyRequests, Code: "COMMON429",
		Detail: "지금 저장 중인 보고가 많습니다. 잠시 뒤에 다시 보내 주세요."}
	errReadTimeout = &response.Error{Status: http.StatusRequestTimeout, Code: "COMMON408",
		Detail: "보고를 받는 시간이 너무 오래 걸려 멈췄습니다. 다시 보내 주세요."}
)

// slots bounds how many saves run at once, in all and for one user.
type slots struct {
	readLimit time.Duration
	mu        sync.Mutex
	all       int
	byUser    map[string]int
}

func newSlots() *slots { return &slots{readLimit: saveReadLimit, byUser: map[string]int{}} }

func (s *slots) enter(userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.all >= MaxSaves || s.byUser[userID] >= MaxUserSaves {
		return false
	}
	s.all++
	s.byUser[userID]++
	return true
}

func (s *slots) leave(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.all--
	if s.byUser[userID]--; s.byUser[userID] == 0 {
		delete(s.byUser, userID)
	}
}

func setReadDeadline(w http.ResponseWriter, r *http.Request, t time.Time) {
	if err := http.NewResponseController(w).SetReadDeadline(t); err != nil {
		slog.WarnContext(r.Context(), "[report] 본문 읽기 제한 시간을 바꾸지 못함", "error", err.Error())
	}
}
