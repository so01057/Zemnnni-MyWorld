// Package recurrence computes the dates of a recurring rule. Occurrences are never stored in
// advance: each query computes only the ones inside its range. The cost depends on the size
// of the range, never on how old the rule is, so nothing counts forward from the anchor date.
//
// Java counterpart: com.zemnnni.plan.domain.event.service.RecurrenceExpansionService.
package recurrence

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
)

// Recurrence types, monthly modes and adjust directions, the values stored in pl_recurrence_rules.
const (
	Weekly  = "WEEKLY"
	Monthly = "MONTHLY"
	Yearly  = "YEARLY"

	DayOfMonth = "DAY_OF_MONTH"
	NthWeekday = "NTH_WEEKDAY"

	Before = "BEFORE"
	After  = "AFTER"
)

const (
	/* Never reached in normal use; only stops a loop on broken rule data. */
	maxIterations = 400
	/* How far a weekend/holiday shift may go, for long runs of holidays. */
	MaxAdjustSteps = 14
)

// Rule is the part of a recurrence rule the date math needs.
type Rule struct {
	Type            string
	AnchorDate      time.Time
	UntilDate       *time.Time
	Weekdays        string
	MonthlyMode     string
	WeekOfMonth     *int
	DayOfWeek       *int
	AvoidWeekendYn  string
	AvoidHolidayYn  string
	AdjustDirection string
}

// Holidays answers whether a date is a public holiday (pl_holidays, is_holiday = 'Y').
type Holidays interface {
	IsHoliday(ctx context.Context, date time.Time) (bool, error)
}

// Dates returns the pattern dates (before any weekend/holiday shift) of the rule inside
// [from, to], both ends included, in order.
func Dates(rule Rule, from, to time.Time) []time.Time {
	from, to = jtime.DateOf(from), jtime.DateOf(to)
	effFrom := from
	if rule.AnchorDate.After(effFrom) {
		effFrom = rule.AnchorDate
	}
	effTo := to
	if rule.UntilDate != nil && rule.UntilDate.Before(effTo) {
		effTo = *rule.UntilDate
	}
	if effFrom.After(effTo) {
		return []time.Time{}
	}
	switch rule.Type {
	case Weekly:
		return weekly(rule, effFrom, effTo)
	case Monthly:
		if rule.MonthlyMode == NthWeekday {
			return monthlyNthWeekday(rule, effFrom, effTo)
		}
		return monthlyDayOfMonth(rule, effFrom, effTo)
	case Yearly:
		return yearly(rule, effFrom, effTo)
	}
	return []time.Time{}
}

/* From the start of the range straight to the first matching weekday, then +7 days: O(range/7). */
func weekly(rule Rule, from, to time.Time) []time.Time {
	seen := map[time.Time]bool{}
	var out []time.Time
	for _, wd := range WeekdaysOrAnchor(rule.Weekdays, rule.AnchorDate) {
		c := NextOrSame(from, ToWeekday(wd))
		for i := 0; i <= maxIterations && !c.After(to); i++ {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
			c = c.AddDate(0, 0, 7)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return nonNil(out)
}

// The start index comes from the month count in one step, so the loop covers only the months
// the range spans. -1 leaves room for the month-end clamp (1/31 monthly gives 2/28).
func monthlyDayOfMonth(rule Rule, from, to time.Time) []time.Time {
	start := jtime.MonthsBetween(rule.AnchorDate, from) - 1
	if start < 0 {
		start = 0
	}
	var out []time.Time
	for i := start; i <= start+maxIterations; i++ {
		c := jtime.AddMonths(rule.AnchorDate, i)
		if c.After(to) {
			break
		}
		if !c.Before(from) {
			out = append(out, c)
		}
	}
	return nonNil(out)
}

/* Only the months the range spans, usually two to four. */
func monthlyNthWeekday(rule Rule, from, to time.Time) []time.Time {
	if rule.DayOfWeek == nil || rule.WeekOfMonth == nil {
		return []time.Time{}
	}
	dow := ToWeekday(*rule.DayOfWeek)
	var out []time.Time
	y, m := from.Year(), from.Month()
	for i := 0; i <= maxIterations; i++ {
		first := jtime.Day(y, m, 1)
		if first.After(to) {
			break
		}
		if c, ok := NthWeekdayOfMonth(y, m, dow, *rule.WeekOfMonth); ok && !c.Before(from) && !c.After(to) {
			out = append(out, c)
		}
		first = first.AddDate(0, 1, 0)
		y, m = first.Year(), first.Month()
	}
	return nonNil(out)
}

/* Only the years the range spans. A 2/29 anchor falls on 2/28 in common years. */
func yearly(rule Rule, from, to time.Time) []time.Time {
	a := rule.AnchorDate
	var out []time.Time
	for y := from.Year(); y <= to.Year(); y++ {
		if y < a.Year() {
			continue
		}
		day := a.Day()
		if last := jtime.MonthLength(y, a.Month()); day > last {
			day = last
		}
		c := jtime.Day(y, a.Month(), day)
		if c.Before(from) || c.After(to) {
			continue
		}
		out = append(out, c)
	}
	return nonNil(out)
}

// NthWeekdayOfMonth is the n-th dow of the month (n = 1..4), or the last one for n = -1.
// ok is false when the month has no n-th one.
func NthWeekdayOfMonth(y int, m time.Month, dow time.Weekday, n int) (time.Time, bool) {
	if n == -1 {
		d := jtime.Day(y, m, jtime.MonthLength(y, m))
		for d.Weekday() != dow {
			d = d.AddDate(0, 0, -1)
		}
		return d, true
	}
	d := NextOrSame(jtime.Day(y, m, 1), dow).AddDate(0, 0, 7*(n-1))
	return d, d.Month() == m
}

// NextOrSame is TemporalAdjusters.nextOrSame.
func NextOrSame(d time.Time, dow time.Weekday) time.Time {
	return d.AddDate(0, 0, (int(dow)-int(d.Weekday())+7)%7)
}

// Shift applies the weekend/holiday avoidance. Holidays are read at query time, so a changed
// holiday needs no batch job for rule-based occurrences.
func Shift(ctx context.Context, date time.Time, rule Rule, holidays Holidays) (time.Time, error) {
	weekend, holiday := rule.AvoidWeekendYn == "Y", rule.AvoidHolidayYn == "Y"
	if !weekend && !holiday {
		return date, nil
	}
	return ShiftDate(ctx, date, weekend, holiday, rule.AdjustDirection, holidays)
}

// ShiftDate moves date one day at a time in direction until it is neither a weekend (when
// weekend) nor a holiday (when holiday), at most MaxAdjustSteps days.
func ShiftDate(ctx context.Context, date time.Time, weekend, holiday bool, direction string, holidays Holidays) (time.Time, error) {
	step := 1
	if direction == Before {
		step = -1
	}
	adjusted := date
	for steps := 0; ; steps++ {
		need, err := needsShift(ctx, adjusted, weekend, holiday, holidays)
		if err != nil {
			return date, err
		}
		if !need || steps >= MaxAdjustSteps {
			return adjusted, nil
		}
		adjusted = adjusted.AddDate(0, 0, step)
	}
}

func needsShift(ctx context.Context, d time.Time, weekend, holiday bool, holidays Holidays) (bool, error) {
	if weekend && (d.Weekday() == time.Saturday || d.Weekday() == time.Sunday) {
		return true, nil
	}
	if !holiday {
		return false, nil
	}
	return holidays.IsHoliday(ctx, d)
}

// WeekdaysCSV writes weekdays as "0,2,4".
func WeekdaysCSV(weekdays []int) string {
	parts := make([]string, len(weekdays))
	for i, w := range weekdays {
		parts[i] = strconv.Itoa(w)
	}
	return strings.Join(parts, ",")
}

// WeekdaysOrAnchor reads the stored CSV, or the anchor's weekday when it is empty.
func WeekdaysOrAnchor(csv string, anchor time.Time) []int {
	if strings.TrimSpace(csv) == "" {
		return []int{WeekdayIndex(anchor.Weekday())}
	}
	var out []int
	for _, p := range strings.Split(csv, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if n, err := strconv.Atoi(p); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// ToWeekday turns the API index 0 (Sunday) .. 6 (Saturday) into a time.Weekday. Go numbers
// weekdays the same way, so this only guards the range.
func ToWeekday(i int) time.Weekday { return time.Weekday(((i % 7) + 7) % 7) }

// WeekdayIndex turns a weekday into the API index 0 (Sunday) .. 6 (Saturday).
func WeekdayIndex(d time.Weekday) int { return int(d) }

// ParseType checks a recurrence type (PLAN016).
func ParseType(v *string) (string, error) {
	if v != nil {
		switch *v {
		case Weekly, Monthly, Yearly:
			return *v, nil
		}
	}
	return "", planerr.New(planerr.RecurrenceTypeInvalid)
}

// ParseMonthlyMode reads the monthly mode; empty means DAY_OF_MONTH (PLAN017 otherwise).
func ParseMonthlyMode(v *string) (string, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return DayOfMonth, nil
	}
	switch *v {
	case DayOfMonth, NthWeekday:
		return *v, nil
	}
	return "", planerr.New(planerr.MonthlyModeInvalid)
}

// ParseAdjustDirection checks the shift direction (PLAN018).
func ParseAdjustDirection(v *string) (string, error) {
	if v != nil && (*v == Before || *v == After) {
		return *v, nil
	}
	return "", planerr.New(planerr.AdjustDirectionRequired)
}

// ValidateWeekdays allows only 0..6 (PLAN019).
func ValidateWeekdays(weekdays []*int) error {
	for _, w := range weekdays {
		if w == nil || *w < 0 || *w > 6 {
			return planerr.New(planerr.DayOfWeekInvalid)
		}
	}
	return nil
}

// ValidateNthWeekday allows week 1..4 or -1 (PLAN020) and a weekday 0..6 (PLAN021).
func ValidateNthWeekday(weekOfMonth, dayOfWeek *int) error {
	if weekOfMonth == nil || !(*weekOfMonth == -1 || (*weekOfMonth >= 1 && *weekOfMonth <= 4)) {
		return planerr.New(planerr.WeekOfMonthInvalid)
	}
	if dayOfWeek == nil || *dayOfWeek < 0 || *dayOfWeek > 6 {
		return planerr.New(planerr.DayOfWeekRequired)
	}
	return nil
}

func nonNil(s []time.Time) []time.Time {
	if s == nil {
		return []time.Time{}
	}
	return s
}
