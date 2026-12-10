package cycle

import (
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

/* Ported from PeriodServiceTest. */

func d(s string) time.Time {
	t, err := jtime.ParseDate(s)
	if err != nil {
		panic(err)
	}
	return t
}

func dayRange(from, to string) []time.Time {
	var out []time.Time
	for x := d(from); !x.After(d(to)); x = x.AddDate(0, 0, 1) {
		out = append(out, x)
	}
	return out
}

/* Three 28-day cycles of five days: 8/1~8/5, 8/29~9/2, 9/26~9/30. */
func regular() []Marker {
	return []Marker{
		{"s1", d("2026-08-01"), Start}, {"e1", d("2026-08-05"), End},
		{"s2", d("2026-08-29"), Start}, {"e2", d("2026-09-02"), End},
		{"s3", d("2026-09-26"), Start}, {"e3", d("2026-09-30"), End},
	}
}

func datesOf(days []Day, typ string, predicted bool) []time.Time {
	var out []time.Time
	for _, x := range days {
		if x.Type == typ && x.Predicted == predicted {
			out = append(out, x.Date)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

func TestProjectsNextPeriodsFromAverage(t *testing.T) {
	days := Predict(regular(), Settings{}, d("2026-10-01"), d("2026-11-30"))
	want := append(dayRange("2026-10-24", "2026-10-28"), dayRange("2026-11-21", "2026-11-25")...)
	if got := datesOf(days, Period, true); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestOvulationIsFourteenDaysBeforeNextStart(t *testing.T) {
	days := Predict(regular(), Settings{}, d("2026-10-01"), d("2026-11-30"))
	if got := datesOf(days, Ovulation, true); !reflect.DeepEqual(got, []time.Time{d("2026-10-10"), d("2026-11-07")}) {
		t.Fatalf("ovulation %v", got)
	}
	fertile := map[time.Time]bool{}
	for _, x := range datesOf(days, Fertile, true) {
		fertile[x] = true
	}
	for _, x := range dayRange("2026-10-05", "2026-10-11") {
		if !fertile[x] {
			t.Fatalf("fertile window misses %v", x)
		}
	}
}

func TestActualSpansCarryMarkerIDs(t *testing.T) {
	days := Predict(regular(), Settings{}, d("2026-09-26"), d("2026-09-30"))
	if got := datesOf(days, Period, false); !reflect.DeepEqual(got, dayRange("2026-09-26", "2026-09-30")) {
		t.Fatalf("got %v", got)
	}
	marks := map[string]string{}
	for _, x := range days {
		if x.MarkerID != nil {
			marks[jtime.FormatDate(x.Date)] = *x.MarkerID + "/" + *x.MarkerType
		}
	}
	if marks["2026-09-26"] != "s3/START" || marks["2026-09-30"] != "e3/END" || len(marks) != 2 {
		t.Fatalf("markers %v", marks)
	}
}

func TestManualCycleLengthOverridesAverage(t *testing.T) {
	thirty := 30
	got := datesOf(Predict(regular(), Settings{CycleLength: &thirty}, d("2026-10-01"), d("2026-11-30")), Period, true)
	if len(got) == 0 || !got[0].Equal(d("2026-10-26")) {
		t.Fatalf("got %v", got)
	}
	found := false
	for _, x := range got {
		found = found || x.Equal(d("2026-11-25"))
	}
	if !found {
		t.Fatalf("11/25 missing: %v", got)
	}
}

func TestAverageIsClamped(t *testing.T) {
	markers := []Marker{{"s1", d("2026-07-01"), Start}, {"s2", d("2026-08-30"), Start}}
	got := datesOf(Predict(markers, Settings{}, d("2026-10-01"), d("2026-10-31")), Period, true)
	/* 8/30 + 45 days = 10/14 */
	if len(got) == 0 || !got[0].Equal(d("2026-10-14")) {
		t.Fatalf("got %v", got)
	}
}

func TestNoStartMarkersMeansNoPrediction(t *testing.T) {
	if got := Predict([]Marker{{"e1", d("2026-09-30"), End}}, Settings{}, d("2026-10-01"), d("2026-10-31")); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestSpansPairing(t *testing.T) {
	spans := Spans([]Marker{{"e0", d("2026-07-30"), End}, {"s1", d("2026-08-01"), Start}, {"s2", d("2026-08-29"), Start}, {"e2", d("2026-09-02"), End}})
	if len(spans) != 3 || spans[0].Start != nil || spans[1].End != nil || spans[2].StartMarker != "s2" || spans[2].EndMarker != "e2" {
		t.Fatalf("spans %+v", spans)
	}
}

func TestSharedSpansShowConfirmedAndNext(t *testing.T) {
	got := SharedSpans(append(regular(), Marker{"s4", d("2026-10-24"), Start}), Settings{}, d("2026-09-01"), d("2026-11-30"))
	want := []Shared{
		{Start: d("2026-08-29"), End: d("2026-09-02")},
		{Start: d("2026-09-26"), End: d("2026-09-30")},
		{Start: d("2026-11-21"), End: d("2026-11-25"), Predicted: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}
