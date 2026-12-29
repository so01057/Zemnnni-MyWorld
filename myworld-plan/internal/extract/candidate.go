package extract

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

// The fields of a candidate, by the names the API and unsureFields use.
const (
	FieldTitle    = "title"
	FieldStart    = "startDt"
	FieldEnd      = "endDt"
	FieldAllDay   = "allDayYn"
	FieldMemo     = "memo"
	FieldCalendar = "calendarId"
	FieldColor    = "color"
)

/* unsureOrder is every field that can be marked unsure, in the order they are stored. */
var unsureOrder = []string{FieldTitle, FieldStart, FieldEnd, FieldAllDay, FieldMemo, FieldCalendar}

// Limits of a candidate's text, the widths of the pl_events columns it is saved into.
const (
	MaxTitle  = 200
	MaxMemo   = 2000
	MaxColor  = 20
	maxSource = 500
)

/* A date this far from today is kept but marked unsure: a misread year is the usual cause. */
const (
	pastYears   = 1
	futureYears = 5
	/* Outside these years a date is not a plan at all, and the candidate is dropped. */
	minYear = 1900
	maxYear = 2200
)

// Candidate is one event read from the material, before a person saves it. Start and End are
// wall-clock times of Korea, the way pl_events holds them; an all-day candidate runs from 00:00 of
// its first day to 23:59 of its last, as the screen writes all-day events.
type Candidate struct {
	Title      string
	Memo       *string
	Start      time.Time
	End        time.Time
	AllDay     bool
	CalendarID *string
	Color      *string
	Unsure     []string
	Source     *string
}

/* rawEvent is one event of the model's answer. Every field is a pointer so a missing one shows. */
type rawEvent struct {
	Title    *string  `json:"title"`
	Start    *string  `json:"start"`
	End      *string  `json:"end"`
	AllDay   *bool    `json:"allDay"`
	Memo     *string  `json:"memo"`
	Calendar *float64 `json:"calendar"`
	Unsure   []string `json:"unsure"`
	Source   *string  `json:"source"`
}

/*
check turns the model's answer into candidates. An answer that is not the JSON object with an
events list is FailAnswer. Each event is then held to the rules a person's input meets: one that
breaks them (no title or start, text too long, control characters, a date that cannot be read) is
dropped and the rest are kept, at most MaxItems. now gives today in Korea, for the range rule.
dropped counts the events left out.
*/
func check(text string, now time.Time, calendars []named) (items []Candidate, dropped int, err error) {
	var a struct {
		Events *[]json.RawMessage `json:"events"`
	}
	if json.Unmarshal([]byte(text), &a) != nil || a.Events == nil {
		return nil, 0, failure(FailAnswer)
	}
	today := jtime.DateOf(wallClock(now))
	for _, raw := range *a.Events {
		var e rawEvent
		if json.Unmarshal(raw, &e) != nil {
			dropped++
			continue
		}
		c, ok := candidate(e, today, calendars)
		if !ok || len(items) == MaxItems {
			dropped++
			continue
		}
		items = append(items, c)
	}
	return items, dropped, nil
}

/* wallClock is t as the clock in Korea shows it, held the zoneless way the tables hold times. */
func wallClock(t time.Time) time.Time {
	k := t.In(seoul)
	return time.Date(k.Year(), k.Month(), k.Day(), k.Hour(), k.Minute(), k.Second(), 0, time.UTC)
}

func candidate(e rawEvent, today time.Time, calendars []named) (Candidate, bool) {
	if e.Title == nil || e.Start == nil {
		return Candidate{}, false
	}
	title, ok := cleanTitle(*e.Title)
	if !ok {
		return Candidate{}, false
	}
	memo, ok := cleanMemo(e.Memo)
	if !ok {
		return Candidate{}, false
	}
	start, dateOnly, ok := parseWhen(*e.Start)
	if !ok || start.Year() < minYear || start.Year() > maxYear {
		return Candidate{}, false
	}
	unsure := map[string]bool{}
	for _, f := range e.Unsure {
		unsure[f] = true
	}
	c := Candidate{Title: title, Memo: memo, AllDay: dateOnly || (e.AllDay != nil && *e.AllDay), Source: cleanSource(e.Source)}
	if c.AllDay {
		c.Start = jtime.DateOf(start)
		last := c.Start
		if e.End != nil {
			end, _, ok := parseWhen(*e.End)
			if ok && !jtime.DateOf(end).Before(c.Start) && end.Year() <= maxYear {
				last = jtime.DateOf(end)
			} else {
				unsure[FieldEnd] = true
			}
		}
		c.End = jtime.At(last, jtime.ClockOf(23, 59))
	} else {
		c.Start = start
		c.End = start.Add(time.Hour)
		if e.End != nil {
			end, endDateOnly, ok := parseWhen(*e.End)
			if ok && !endDateOnly && !end.Before(start) && end.Year() <= maxYear {
				c.End = end
			} else {
				unsure[FieldEnd] = true
			}
		}
	}
	if c.Start.Before(today.AddDate(-pastYears, 0, 0)) || c.Start.After(today.AddDate(futureYears, 0, 0)) {
		unsure[FieldStart], unsure[FieldEnd] = true, true
	}
	if e.Calendar != nil {
		if n := *e.Calendar; n == math.Trunc(n) && n >= 1 && n <= float64(len(calendars)) {
			c.CalendarID = &calendars[int(n)-1].ID
		}
	}
	if c.CalendarID == nil {
		delete(unsure, FieldCalendar)
	}
	for _, f := range unsureOrder {
		if unsure[f] {
			c.Unsure = append(c.Unsure, f)
		}
	}
	return c, true
}

/* parseWhen reads a date and time, or a date alone (dateOnly), written without a zone. */
func parseWhen(s string) (t time.Time, dateOnly, ok bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, false, true
		}
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t, true, true
	}
	return time.Time{}, false, false
}

/* cleanTitle trims a title; it must be 1 to MaxTitle characters on one line, with no control characters. */
func cleanTitle(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxTitle || strings.ContainsFunc(s, unicode.IsControl) {
		return "", false
	}
	return s, true
}

/* cleanMemo: blank is no memo; otherwise at most MaxMemo characters, and of the control characters only line breaks and tabs. */
func cleanMemo(s *string) (*string, bool) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, true
	}
	m := strings.TrimSpace(*s)
	bad := func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }
	if !utf8.ValidString(m) || utf8.RuneCountInString(m) > MaxMemo || strings.ContainsFunc(m, bad) {
		return nil, false
	}
	return &m, true
}

/* cleanColor: blank is no color; otherwise at most MaxColor characters with no control characters or spaces. */
func cleanColor(s *string) (*string, bool) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, true
	}
	c := strings.TrimSpace(*s)
	bad := func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }
	if !utf8.ValidString(c) || utf8.RuneCountInString(c) > MaxColor || strings.ContainsFunc(c, bad) {
		return nil, false
	}
	return &c, true
}

/* cleanSource makes the quoted line one line of at most maxSource characters; it is shown, never saved into an event. */
func cleanSource(s *string) *string {
	if s == nil {
		return nil
	}
	line := strings.Join(strings.Fields(strings.ToValidUTF8(*s, "")), " ")
	line = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, line)
	if line == "" {
		return nil
	}
	if r := []rune(line); len(r) > maxSource {
		line = string(r[:maxSource])
	}
	return &line
}

/* joinUnsure and splitUnsure move the unsure list in and out of its column. */
func joinUnsure(fields []string) string { return strings.Join(fields, ",") }

func splitUnsure(s string) []string {
	out := []string{}
	for _, f := range strings.Split(s, ",") {
		if slices.Contains(unsureOrder, f) {
			out = append(out, f)
		}
	}
	return out
}
