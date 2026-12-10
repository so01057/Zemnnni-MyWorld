package queryrange

import (
	"errors"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

/* Ported from QueryRangesTest. */

func code(err error) string {
	var e *response.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestCheck(t *testing.T) {
	from := jtime.Day(2026, 1, 1)
	at := func(days int) *time.Time { v := from.AddDate(0, 0, days); return &v }
	if err := Check(&from, at(MaxDays-1)); err != nil {
		t.Fatalf("400 days: %v", err)
	}
	if err := Check(&from, &from); err != nil {
		t.Fatalf("one day: %v", err)
	}
	err := Check(&from, at(MaxDays))
	if code(err) != "PLAN044" || err.(*response.Error).Detail != "조회 기간은 최대 400일입니다." {
		t.Fatalf("401 days: %v", err)
	}
	if code(Check(&from, at(-1))) != "PLAN043" || code(Check(nil, &from)) != "PLAN043" {
		t.Fatal("reversed or missing must be PLAN043")
	}
	/* The time of day does not count: the events query passes date-times. */
	end := from.AddDate(0, 0, MaxDays-1).Add(23 * time.Hour)
	if err := Check(&from, &end); err != nil {
		t.Fatalf("time of day counted: %v", err)
	}
}
