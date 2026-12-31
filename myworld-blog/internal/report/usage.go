package report

import (
	"net/http"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// How often one user may save. A day is a day in Korea.
const (
	maxMinuteSaves = 30
	maxDayCreates  = 200
	maxDayNotifies = 50

	saveWindow = time.Minute
)

var (
	errTooOften = &response.Error{Status: http.StatusTooManyRequests, Code: "COMMON429",
		Detail: "보고를 너무 자주 저장하고 있습니다. 잠시 뒤에 다시 보내 주세요."}
	errTooManyToday = &response.Error{Status: http.StatusTooManyRequests, Code: "BLOG008",
		Detail: "오늘 새로 만들 수 있는 보고 수를 넘었습니다. 내일 다시 보내 주세요."}
	errTooManyNotifiesToday = &response.Error{Status: http.StatusTooManyRequests, Code: "BLOG009",
		Detail: "오늘 알림과 함께 새로 만들 수 있는 보고 수를 넘었습니다. 내일 다시 보내 주세요."}
)

// overLimit refuses a save for now: the answer to give, and how long until it can work.
type overLimit struct {
	answer *response.Error
	wait   time.Duration
}

func (e *overLimit) Error() string { return e.answer.Error() }

// usage is what one user saved lately: one row of bl_report_usage. It is counted apart from the
// reports, so deleting a report gives nothing back.
type usage struct {
	/* The Korean day Creates and Notifies are of. */
	Date     time.Time
	Creates  int
	Notifies int
	/* When the current minute opened: with its first save. */
	WindowStart time.Time
	Saves       int
}

// addSave counts one save of any sort at now.
func (u *usage) addSave(now time.Time) error {
	passed := now.Sub(u.WindowStart)
	if passed < 0 || passed >= saveWindow {
		u.WindowStart, u.Saves, passed = now, 0, 0
	}
	if u.Saves >= maxMinuteSaves {
		return &overLimit{answer: errTooOften, wait: saveWindow - passed}
	}
	u.Saves++
	return nil
}

// addCreate counts one new report at now, and its notification when notify is set.
func (u *usage) addCreate(now time.Time, notify bool) error {
	if today := koreanDay(now); !u.Date.Equal(today) {
		u.Date, u.Creates, u.Notifies = today, 0, 0
	}
	switch {
	case u.Creates >= maxDayCreates:
		return &overLimit{answer: errTooManyToday, wait: untilKoreanMidnight(now)}
	case notify && u.Notifies >= maxDayNotifies:
		return &overLimit{answer: errTooManyNotifiesToday, wait: untilKoreanMidnight(now)}
	}
	u.Creates++
	if notify {
		u.Notifies++
	}
	return nil
}

// koreanDay is the date in Korea at now, as the UTC midnight a DATE column reads back as.
func koreanDay(now time.Time) time.Time {
	y, m, d := now.In(kst).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func untilKoreanMidnight(now time.Time) time.Duration {
	y, m, d := now.In(kst).Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, kst).Sub(now)
}
