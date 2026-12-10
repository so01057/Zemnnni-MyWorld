package recurrence

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
)

/* Ported from RecurrenceExpansionServiceTest and RecurrenceExpansionCalendarTest. */

func d(s string) time.Time {
	t, err := jtime.ParseDate(s)
	if err != nil {
		panic(err)
	}
	return t
}

func ds(s ...string) []time.Time {
	out := []time.Time{}
	for _, x := range s {
		out = append(out, d(x))
	}
	return out
}

func ip(i int) *int { return &i }

func eq(t *testing.T, got, want []time.Time) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

type fakeHolidays struct {
	dates map[time.Time]bool
	calls int
}

func (f *fakeHolidays) IsHoliday(_ context.Context, date time.Time) (bool, error) {
	f.calls++
	return f.dates[date], nil
}

func TestWeekly(t *testing.T) {
	t.Run("지정한 요일(월·수)만 구간 안에서 날짜순으로 나온다", func(t *testing.T) {
		r := Rule{Type: Weekly, AnchorDate: d("2026-10-01"), Weekdays: "1,3"}
		eq(t, Dates(r, d("2026-10-05"), d("2026-10-18")), ds("2026-10-05", "2026-10-07", "2026-10-12", "2026-10-14"))
		r = Rule{Type: Weekly, AnchorDate: d("2026-12-01"), Weekdays: "1,3"}
		eq(t, Dates(r, d("2026-12-01"), d("2026-12-14")), ds("2026-12-02", "2026-12-07", "2026-12-09", "2026-12-14"))
	})
	t.Run("요일을 지정하지 않으면 기준일의 요일, 기준일 이전 구간은 제외", func(t *testing.T) {
		eq(t, Dates(Rule{Type: Weekly, AnchorDate: d("2026-10-08")}, d("2026-10-01"), d("2026-10-22")),
			ds("2026-10-08", "2026-10-15", "2026-10-22"))
		eq(t, Dates(Rule{Type: Weekly, AnchorDate: d("2026-12-01"), Weekdays: " "}, d("2026-11-01"), d("2026-12-20")),
			ds("2026-12-01", "2026-12-08", "2026-12-15"))
	})
	t.Run("요일 0은 일요일, 6은 토요일", func(t *testing.T) {
		eq(t, Dates(Rule{Type: Weekly, AnchorDate: d("2026-12-01"), Weekdays: "0,6"}, d("2026-12-01"), d("2026-12-13")),
			ds("2026-12-05", "2026-12-06", "2026-12-12", "2026-12-13"))
		first := Rule{Type: Monthly, AnchorDate: d("2027-01-03"), MonthlyMode: NthWeekday, WeekOfMonth: ip(1), DayOfWeek: ip(0)}
		eq(t, Dates(first, d("2027-01-01"), d("2027-02-28")), ds("2027-01-03", "2027-02-07"))
	})
	t.Run("종료일(포함)까지만, 구간이 기준일보다 앞서면 빈 목록", func(t *testing.T) {
		r := Rule{Type: Weekly, AnchorDate: d("2026-10-08"), UntilDate: ptr(d("2026-10-15"))}
		eq(t, Dates(r, d("2026-10-01"), d("2026-10-31")), ds("2026-10-08", "2026-10-15"))
		eq(t, Dates(Rule{Type: Weekly, AnchorDate: d("2026-10-08")}, d("2026-09-01"), d("2026-09-30")), ds())
		r = Rule{Type: Weekly, AnchorDate: d("2026-12-08"), UntilDate: ptr(d("2026-12-22"))}
		eq(t, Dates(r, d("2026-11-01"), d("2027-01-31")), ds("2026-12-08", "2026-12-15", "2026-12-22"))
		eq(t, Dates(r, d("2027-01-01"), d("2027-01-31")), ds())
	})
	t.Run("26년 전에 시작한 규칙도 조회 구간만 계산한다", func(t *testing.T) {
		eq(t, Dates(Rule{Type: Weekly, AnchorDate: d("2000-01-04")}, d("2026-12-01"), d("2026-12-14")), ds("2026-12-01", "2026-12-08"))
	})
}

func TestMonthly(t *testing.T) {
	t.Run("31일 기준은 짧은 달에 말일, 다음 달에 다시 31일", func(t *testing.T) {
		eq(t, Dates(Rule{Type: Monthly, AnchorDate: d("2026-01-31")}, d("2026-02-01"), d("2026-04-30")),
			ds("2026-02-28", "2026-03-31", "2026-04-30"))
	})
	t.Run("기준일이 오래돼도 구간 안의 회차만 정확히", func(t *testing.T) {
		eq(t, Dates(Rule{Type: Monthly, AnchorDate: d("2000-01-15")}, d("2026-10-01"), d("2026-12-31")),
			ds("2026-10-15", "2026-11-15", "2026-12-15"))
	})
	t.Run("둘째 주 화요일", func(t *testing.T) {
		r := Rule{Type: Monthly, AnchorDate: d("2026-10-13"), MonthlyMode: NthWeekday, WeekOfMonth: ip(2), DayOfWeek: ip(2)}
		eq(t, Dates(r, d("2026-10-01"), d("2026-12-31")), ds("2026-10-13", "2026-11-10", "2026-12-08"))
		r = Rule{Type: Monthly, AnchorDate: d("2027-01-12"), MonthlyMode: NthWeekday, WeekOfMonth: ip(2), DayOfWeek: ip(2)}
		eq(t, Dates(r, d("2027-01-01"), d("2027-03-31")), ds("2027-01-12", "2027-02-09", "2027-03-09"))
	})
	t.Run("마지막 주 금요일(weekOfMonth = -1)", func(t *testing.T) {
		r := Rule{Type: Monthly, AnchorDate: d("2026-10-30"), MonthlyMode: NthWeekday, WeekOfMonth: ip(-1), DayOfWeek: ip(5)}
		eq(t, Dates(r, d("2026-10-01"), d("2026-12-31")), ds("2026-10-30", "2026-11-27", "2026-12-25"))
		r = Rule{Type: Monthly, AnchorDate: d("2027-01-29"), MonthlyMode: NthWeekday, WeekOfMonth: ip(-1), DayOfWeek: ip(5)}
		eq(t, Dates(r, d("2027-01-01"), d("2027-03-31")), ds("2027-01-29", "2027-02-26", "2027-03-26"))
	})
}

func TestYearlyLeapDay(t *testing.T) {
	r := Rule{Type: Yearly, AnchorDate: d("2024-02-29")}
	eq(t, Dates(r, d("2025-01-01"), d("2028-12-31")), ds("2025-02-28", "2026-02-28", "2027-02-28", "2028-02-29"))
	eq(t, Dates(r, d("2023-01-01"), d("2028-12-31")), ds("2024-02-29", "2025-02-28", "2026-02-28", "2027-02-28", "2028-02-29"))
}

func TestShift(t *testing.T) {
	ctx := context.Background()
	shift := func(date string, r Rule, h *fakeHolidays) time.Time {
		t.Helper()
		got, err := Shift(ctx, d(date), r, h)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	t.Run("회피 설정이 없으면 날짜 그대로, 공휴일도 조회하지 않는다", func(t *testing.T) {
		h := &fakeHolidays{}
		if got := shift("2026-12-05", Rule{AvoidWeekendYn: "N", AvoidHolidayYn: "N"}, h); !got.Equal(d("2026-12-05")) || h.calls != 0 {
			t.Fatalf("got %v calls %d", got, h.calls)
		}
	})
	t.Run("토요일은 AFTER면 월요일, BEFORE면 금요일, 공휴일 조회 없음", func(t *testing.T) {
		h := &fakeHolidays{}
		if got := shift("2026-12-05", Rule{AvoidWeekendYn: "Y", AvoidHolidayYn: "N", AdjustDirection: After}, h); !got.Equal(d("2026-12-07")) {
			t.Fatalf("after %v", got)
		}
		if got := shift("2026-10-10", Rule{AvoidWeekendYn: "Y", AdjustDirection: Before}, h); !got.Equal(d("2026-10-09")) {
			t.Fatalf("before %v", got)
		}
		if h.calls != 0 {
			t.Fatalf("holiday lookups %d", h.calls)
		}
	})
	t.Run("주말을 건너뛴 월요일이 공휴일이면 화요일", func(t *testing.T) {
		h := &fakeHolidays{dates: map[time.Time]bool{d("2026-12-07"): true}}
		if got := shift("2026-12-05", Rule{AvoidWeekendYn: "Y", AvoidHolidayYn: "Y", AdjustDirection: After}, h); !got.Equal(d("2026-12-08")) {
			t.Fatalf("got %v", got)
		}
		h = &fakeHolidays{dates: map[time.Time]bool{d("2026-10-05"): true}}
		if got := shift("2026-10-05", Rule{AvoidHolidayYn: "Y", AdjustDirection: After}, h); !got.Equal(d("2026-10-06")) {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("연속 휴일이 길어도 14일에서 멈춘다", func(t *testing.T) {
		all := map[time.Time]bool{}
		for i := 0; i < 30; i++ {
			all[d("2026-12-01").AddDate(0, 0, i)] = true
		}
		if got := shift("2026-12-01", Rule{AvoidHolidayYn: "Y", AdjustDirection: After}, &fakeHolidays{dates: all}); !got.Equal(d("2026-12-15")) {
			t.Fatalf("got %v", got)
		}
	})
}

func TestValidation(t *testing.T) {
	code := func(err error) string {
		var e *response.Error
		if !errors.As(err, &e) {
			return ""
		}
		return e.Code
	}
	if _, err := ParseType(ptr("DAILY")); code(err) != string(planerr.RecurrenceTypeInvalid) {
		t.Fatalf("DAILY: %v", err)
	}
	if err := ValidateWeekdays([]*int{ip(1), ip(7)}); code(err) != string(planerr.DayOfWeekInvalid) {
		t.Fatalf("7: %v", err)
	}
	if err := ValidateWeekdays([]*int{ip(0), nil}); code(err) != string(planerr.DayOfWeekInvalid) {
		t.Fatalf("null: %v", err)
	}
	if err := ValidateNthWeekday(ip(5), ip(1)); code(err) != string(planerr.WeekOfMonthInvalid) {
		t.Fatalf("week 5: %v", err)
	}
	if err := ValidateNthWeekday(ip(-1), nil); code(err) != string(planerr.DayOfWeekRequired) {
		t.Fatalf("no weekday: %v", err)
	}
	if err := ValidateNthWeekday(ip(-1), ip(6)); err != nil {
		t.Fatal(err)
	}
	if m, err := ParseMonthlyMode(ptr(" ")); err != nil || m != DayOfMonth {
		t.Fatalf("blank mode: %v %v", m, err)
	}
	if _, err := ParseMonthlyMode(ptr("WEEKLY")); code(err) != string(planerr.MonthlyModeInvalid) {
		t.Fatalf("bad mode: %v", err)
	}
	if _, err := ParseAdjustDirection(nil); code(err) != string(planerr.AdjustDirectionRequired) {
		t.Fatalf("no direction: %v", err)
	}
	if got := WeekdaysCSV([]int{0, 2, 4}); got != "0,2,4" {
		t.Fatalf("csv %q", got)
	}
}

func ptr[T any](v T) *T { return &v }
