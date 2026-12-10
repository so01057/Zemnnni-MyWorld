// Package cycle is the period-prediction math, kept free of storage so it can be tested on
// its own. Start and end markers are separate one-day records; the days between them, the
// predicted periods, the ovulation day and the fertile window are all computed at query time.
//
// The average is a moving average of recent cycles (up to six by default, like Clue): the next
// cycle starts that many days after the last start, and ovulation is 14 days (the luteal phase)
// before the next start.
//
// Java counterpart: the computation half of com.zemnnni.plan.domain.period.service.PeriodService.
package cycle

import (
	"math"
	"sort"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

// Marker types and day types.
const (
	Start = "START"
	End   = "END"

	Period    = "PERIOD"
	Ovulation = "OVULATION"
	Fertile   = "FERTILE"
)

const (
	DefaultCycleLength   = 28
	DefaultPeriodLength  = 5
	LutealPhaseLength    = 14
	MinCycleLength       = 21
	MaxCycleLength       = 45
	DefaultHistoryCycles = 6
	maxFutureCycles      = 24
	fertileBefore        = 5
	fertileAfter         = 1
)

// Marker is one stored record. Markers come ordered by date, then creation time.
type Marker struct {
	ID   string
	Date time.Time
	Type string
}

// Span is a start marker and the end marker after it. Either side may be missing: a start
// with no end yet, or an end with no start before it.
type Span struct {
	Start, End             *time.Time
	StartMarker, EndMarker string
}

// Day is one day of the prediction response.
type Day struct {
	Date       time.Time
	Type       string
	Predicted  bool
	MarkerID   *string
	MarkerType *string
}

// Settings are the user's overrides: a fixed cycle length and how many recent cycles to
// average (nil means the defaults).
type Settings struct {
	CycleLength  *int
	HistoryCount *int
}

func (s Settings) history() int {
	if s.HistoryCount != nil {
		return *s.HistoryCount
	}
	return DefaultHistoryCycles
}

// Spans pairs START with the next END in time order. A START followed by another START is
// left open; an END with nothing open stands alone.
func Spans(markers []Marker) []Span {
	var spans []Span
	var open *Marker
	for i := range markers {
		m := markers[i]
		if m.Type == Start {
			if open != nil {
				spans = append(spans, Span{Start: ptr(open.Date), StartMarker: open.ID})
			}
			open = &m
			continue
		}
		if open != nil {
			spans = append(spans, Span{Start: ptr(open.Date), End: ptr(m.Date), StartMarker: open.ID, EndMarker: m.ID})
			open = nil
		} else {
			spans = append(spans, Span{End: ptr(m.Date), EndMarker: m.ID})
		}
	}
	if open != nil {
		spans = append(spans, Span{Start: ptr(open.Date), StartMarker: open.ID})
	}
	return spans
}

func startDates(markers []Marker) []time.Time {
	var out []time.Time
	for _, m := range markers {
		if m.Type == Start {
			out = append(out, m.Date)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// Predict lists the period, ovulation and fertile days inside [from, to].
func Predict(markers []Marker, s Settings, from, to time.Time) []Day {
	starts := startDates(markers)
	if len(starts) == 0 {
		return []Day{}
	}
	spans := Spans(markers)
	history := s.history()
	cycleLen := AverageCycleLength(starts, history)
	if s.CycleLength != nil {
		cycleLen = *s.CycleLength
	}
	periodLen := AveragePeriodLength(spans, history)

	var projected []time.Time
	cursor := starts[len(starts)-1]
	for guard := 0; cursor.Before(to) && guard < maxFutureCycles; guard++ {
		cursor = jtime.AddDays(cursor, cycleLen)
		projected = append(projected, cursor)
	}

	out := []Day{}
	add := func(date time.Time, typ string, predicted bool, markerID, markerType string) {
		if date.Before(from) || date.After(to) {
			return
		}
		d := Day{Date: date, Type: typ, Predicted: predicted}
		if markerID != "" {
			d.MarkerID, d.MarkerType = ptr(markerID), ptr(markerType)
		}
		out = append(out, d)
	}

	for _, sp := range spans {
		if sp.Start == nil {
			add(*sp.End, Period, false, sp.EndMarker, End)
			continue
		}
		length := periodLen
		if sp.End != nil {
			length = jtime.DaysBetween(*sp.Start, *sp.End) + 1
		}
		for i := 0; i < length; i++ {
			day := jtime.AddDays(*sp.Start, i)
			switch {
			case i == 0:
				add(day, Period, false, sp.StartMarker, Start)
			case sp.End != nil && day.Equal(*sp.End):
				add(day, Period, false, sp.EndMarker, End)
			default:
				add(day, Period, false, "", "")
			}
		}
	}
	for _, p := range projected {
		for i := 0; i < periodLen; i++ {
			add(jtime.AddDays(p, i), Period, true, "", "")
		}
	}
	all := append(append([]time.Time{}, starts...), projected...)
	for i := 0; i+1 < len(all); i++ {
		predicted := i+1 >= len(starts)
		ovulation := jtime.AddDays(all[i+1], -LutealPhaseLength)
		add(ovulation, Ovulation, predicted, "", "")
		for k := -fertileBefore; k <= fertileAfter; k++ {
			add(jtime.AddDays(ovulation, k), Fertile, predicted, "", "")
		}
	}
	return out
}

// Shared is one period shown to a linked viewer.
type Shared struct {
	Start, End time.Time
	Predicted  bool
}

// SharedSpans lists the owner's confirmed periods (both ends recorded) that touch [from, to],
// then the single next predicted period when it touches the range too.
func SharedSpans(markers []Marker, s Settings, from, to time.Time) []Shared {
	out := []Shared{}
	spans := Spans(markers)
	for _, sp := range spans {
		if sp.Start == nil || sp.End == nil || sp.End.Before(from) || sp.Start.After(to) {
			continue
		}
		out = append(out, Shared{Start: *sp.Start, End: *sp.End})
	}
	starts := startDates(markers)
	if len(starts) == 0 {
		return out
	}
	history := s.history()
	cycleLen := AverageCycleLength(starts, history)
	if s.CycleLength != nil {
		cycleLen = *s.CycleLength
	}
	periodLen := AveragePeriodLength(spans, history)
	next := jtime.AddDays(starts[len(starts)-1], cycleLen)
	nextEnd := jtime.AddDays(next, periodLen-1)
	if !(nextEnd.Before(from) || next.After(to)) {
		out = append(out, Shared{Start: next, End: nextEnd, Predicted: true})
	}
	return out
}

// AverageCycleLength averages the last history gaps between starts, rounded, clamped to
// 21..45 days. With fewer than two starts it is 28.
func AverageCycleLength(starts []time.Time, history int) int {
	if len(starts) < 2 {
		return DefaultCycleLength
	}
	var gaps []int
	for i := 1; i < len(starts); i++ {
		gaps = append(gaps, jtime.DaysBetween(starts[i-1], starts[i]))
	}
	avg := round(average(recent(gaps, history), DefaultCycleLength))
	return max(MinCycleLength, min(MaxCycleLength, avg))
}

// AveragePeriodLength averages the last history confirmed spans, at least one day. With none
// it is 5.
func AveragePeriodLength(spans []Span, history int) int {
	var lengths []int
	for _, sp := range spans {
		if sp.Start != nil && sp.End != nil {
			lengths = append(lengths, jtime.DaysBetween(*sp.Start, *sp.End)+1)
		}
	}
	if len(lengths) == 0 {
		return DefaultPeriodLength
	}
	return max(1, round(average(recent(lengths, history), DefaultPeriodLength)))
}

func recent(xs []int, n int) []int {
	if n < 0 {
		n = 0
	}
	if len(xs) > n {
		return xs[len(xs)-n:]
	}
	return xs
}

func average(xs []int, fallback int) float64 {
	if len(xs) == 0 {
		return float64(fallback)
	}
	sum := 0
	for _, x := range xs {
		sum += x
	}
	return float64(sum) / float64(len(xs))
}

/* Math.round: halves go up. */
func round(f float64) int { return int(math.Floor(f + 0.5)) }

func ptr[T any](v T) *T { return &v }
