// Package jtime reads and writes the java.time values the plan API carries, in the shapes
// Jackson used: LocalDateTime "2026-12-10T09:00:00", LocalDate "2026-12-10", LocalTime
// "09:00:00". Inside the service a date is a time.Time at UTC midnight and a date-time is its
// wall clock in UTC, which is how pgx reads DATE and TIMESTAMP columns.
package jtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	dateLayout     = "2006-01-02"
	dateTimeLayout = "2006-01-02T15:04:05.999999999"
)

var errFormat = errors.New("jtime: unsupported format")

// Day returns the date y-m-d.
func Day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// DateOf drops the time of day (LocalDateTime.toLocalDate).
func DateOf(t time.Time) time.Time { return Day(t.Year(), t.Month(), t.Day()) }

// AddDays moves a date by n days.
func AddDays(d time.Time, n int) time.Time { return d.AddDate(0, 0, n) }

// MonthLength is the number of days in the month (YearMonth.lengthOfMonth).
func MonthLength(y int, m time.Month) int { return Day(y, m+1, 0).Day() }

// AddMonths moves a date by n months and clamps the day to the month end, like
// LocalDate.plusMonths: 1/31 plus one month is 2/28, not 3/3.
func AddMonths(d time.Time, n int) time.Time {
	total := int(d.Month()) - 1 + n
	y := d.Year() + floorDiv(total, 12)
	m := time.Month(floorMod(total, 12) + 1)
	day := d.Day()
	if last := MonthLength(y, m); day > last {
		day = last
	}
	return time.Date(y, m, day, d.Hour(), d.Minute(), d.Second(), d.Nanosecond(), time.UTC)
}

// MonthsBetween counts whole calendar months from a's month to b's month
// (YearMonth.until(.., MONTHS)).
func MonthsBetween(a, b time.Time) int {
	return (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
}

// DaysBetween is ChronoUnit.DAYS.between for two dates.
func DaysBetween(a, b time.Time) int {
	return int(DateOf(b).Sub(DateOf(a)).Hours() / 24)
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func floorMod(a, b int) int { return a - floorDiv(a, b)*b }

// ParseDate reads "2026-12-10".
func ParseDate(s string) (time.Time, error) {
	return time.ParseInLocation(dateLayout, strings.TrimSpace(s), time.UTC)
}

// ParseDateTime reads an ISO local date-time. Seconds and the fraction are optional, and a
// zone suffix (Z, +09:00) is dropped the way Spring's ISO.DATE_TIME binding did for a
// LocalDateTime.
func ParseDateTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if len(s) < 16 || s[10] != 'T' {
		return time.Time{}, errFormat
	}
	s = stripZone(s)
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errFormat
}

func stripZone(s string) string {
	if strings.HasSuffix(s, "Z") || strings.HasSuffix(s, "z") {
		return s[:len(s)-1]
	}
	if i := strings.LastIndexAny(s, "+-"); i > 16 {
		return s[:i]
	}
	return s
}

// FormatDate writes a date as "2026-12-10".
func FormatDate(d time.Time) string { return d.Format(dateLayout) }

// DateTime is a LocalDateTime in JSON.
type DateTime time.Time

func (t DateTime) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Time(t).Format(dateTimeLayout))
}

func (t *DateTime) UnmarshalJSON(b []byte) error {
	s, empty, err := jsonString(b)
	if err != nil || empty {
		return err
	}
	v, err := ParseDateTime(s)
	if err != nil {
		return fmt.Errorf("date-time %q: %w", s, err)
	}
	*t = DateTime(v)
	return nil
}

// Time returns the wall clock as a time.Time in UTC.
func (t DateTime) Time() time.Time { return time.Time(t) }

// Value is the request value: nil when the field was missing, null or "".
func (t *DateTime) Value() *time.Time {
	if t == nil || time.Time(*t).IsZero() {
		return nil
	}
	v := time.Time(*t)
	return &v
}

// DateTimePtr wraps a nullable column for a response.
func DateTimePtr(t *time.Time) *DateTime {
	if t == nil {
		return nil
	}
	v := DateTime(*t)
	return &v
}

// Date is a LocalDate in JSON.
type Date time.Time

func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(FormatDate(time.Time(d))) }

func (d *Date) UnmarshalJSON(b []byte) error {
	s, empty, err := jsonString(b)
	if err != nil || empty {
		return err
	}
	v, err := ParseDate(s)
	if err != nil {
		return fmt.Errorf("date %q: %w", s, err)
	}
	*d = Date(v)
	return nil
}

// Time returns the date as UTC midnight.
func (d Date) Time() time.Time { return time.Time(d) }

// Value is the request value: nil when the field was missing, null or "".
func (d *Date) Value() *time.Time {
	if d == nil || time.Time(*d).IsZero() {
		return nil
	}
	v := time.Time(*d)
	return &v
}

// DatePtr wraps a nullable column for a response.
func DatePtr(t *time.Time) *Date {
	if t == nil {
		return nil
	}
	v := Date(*t)
	return &v
}

// Clock is a LocalTime: the time of day, kept as the offset from midnight.
type Clock time.Duration

// ClockOf builds a time of day.
func ClockOf(h, m int) Clock { return Clock(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute) }

// Minutes is the whole minutes since midnight.
func (c Clock) Minutes() int { return int(time.Duration(c) / time.Minute) }

// String writes "09:00:00", with a fraction only when there is one.
func (c Clock) String() string {
	d := time.Duration(c)
	return time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).Add(d).Format("15:04:05.999999999")
}

func (c Clock) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }

func (c *Clock) UnmarshalJSON(b []byte) error {
	s, empty, err := jsonString(b)
	if err != nil || empty {
		return err
	}
	v, err := ParseClock(s)
	if err != nil {
		return err
	}
	*c = v
	return nil
}

// ParseClock reads "09:00", "09:00:00" or "09:00:00.123".
func ParseClock(s string) (Clock, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"15:04:05.999999999", "15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return Clock(t.Sub(time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC))), nil
		}
	}
	return 0, fmt.Errorf("time %q: %w", s, errFormat)
}

// ClockOfTime is the time of day of t (LocalDateTime.toLocalTime).
func ClockOfTime(t time.Time) Clock { return Clock(t.Sub(DateOf(t))) }

// At puts a time of day on a date (LocalDate.atTime).
func At(d time.Time, c Clock) time.Time { return DateOf(d).Add(time.Duration(c)) }

/* An empty string reads as null, like Jackson's java.time deserializers. */
func jsonString(b []byte) (s string, empty bool, err error) {
	if string(b) == "null" {
		return "", true, nil
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return "", false, err
	}
	return s, strings.TrimSpace(s) == "", nil
}
