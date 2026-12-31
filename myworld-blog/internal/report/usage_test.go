package report

import (
	"errors"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

func wantOver(t *testing.T, err error, answer *response.Error, wait time.Duration) {
	t.Helper()
	var over *overLimit
	if !errors.As(err, &over) || over.answer != answer || over.wait != wait {
		t.Fatalf("err = %+v, want %s after %s", err, answer.Code, wait)
	}
}

/* The minute opens with its first save and a refused save does not move it. */
func TestUsageMinute(t *testing.T) {
	var u usage
	for i := range maxMinuteSaves {
		if err := u.addSave(testNow.Add(time.Duration(i) * time.Second)); err != nil {
			t.Fatalf("save %d: %v", i+1, err)
		}
	}
	wantOver(t, u.addSave(testNow.Add(45*time.Second)), errTooOften, 15*time.Second)
	if err := u.addSave(testNow.Add(time.Minute)); err != nil || u.Saves != 1 {
		t.Fatalf("next minute: %v, %+v", err, u)
	}
	/* A clock set back does not lock the user out. */
	if err := u.addSave(testNow.Add(-time.Hour)); err != nil || u.Saves != 1 {
		t.Fatalf("clock set back: %v, %+v", err, u)
	}
}

/* testNow is 00:30 in Korea: 23 and a half hours are left of the day. */
func TestUsageDay(t *testing.T) {
	const left = 23*time.Hour + 30*time.Minute
	var u usage
	for i := range maxDayNotifies {
		if err := u.addCreate(testNow, true); err != nil {
			t.Fatalf("notified %d: %v", i+1, err)
		}
	}
	wantOver(t, u.addCreate(testNow, true), errTooManyNotifiesToday, left)
	for i := maxDayNotifies; i < maxDayCreates; i++ {
		if err := u.addCreate(testNow, false); err != nil {
			t.Fatalf("created %d: %v", i+1, err)
		}
	}
	wantOver(t, u.addCreate(testNow, false), errTooManyToday, left)
	wantOver(t, u.addCreate(testNow.Add(left-time.Second), true), errTooManyToday, time.Second)
	if err := u.addCreate(testNow.Add(left), true); err != nil || u.Creates != 1 || u.Notifies != 1 {
		t.Fatalf("next day: %v, %+v", err, u)
	}
}

func TestRetryAfterRoundsUp(t *testing.T) {
	for wait, want := range map[time.Duration]string{time.Millisecond: "1", time.Second: "1", 1001 * time.Millisecond: "2", time.Hour: "3600"} {
		if got := retryAfter(wait); got != want {
			t.Errorf("%s = %s, want %s", wait, got, want)
		}
	}
}
