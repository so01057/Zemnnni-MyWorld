package jtime

import (
	"encoding/json"
	"testing"
	"time"
)

func TestJSONShapesMatchJackson(t *testing.T) {
	v := struct {
		At    DateTime `json:"at"`
		Frac  DateTime `json:"frac"`
		Day   Date     `json:"day"`
		Clock Clock    `json:"clock"`
	}{
		At:    DateTime(time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)),
		Frac:  DateTime(time.Date(2026, 12, 10, 9, 0, 0, 123000000, time.UTC)),
		Day:   Date(Day(2026, 12, 10)),
		Clock: ClockOf(9, 0),
	}
	b, _ := json.Marshal(v)
	want := `{"at":"2026-12-10T09:00:00","frac":"2026-12-10T09:00:00.123","day":"2026-12-10","clock":"09:00:00"}`
	if string(b) != want {
		t.Fatalf("got %s", b)
	}
}

func TestReadsWhatClientsSend(t *testing.T) {
	var in struct {
		A *DateTime `json:"a"`
		B *DateTime `json:"b"`
		C *DateTime `json:"c"`
		D *Date     `json:"d"`
		E *Date     `json:"e"`
		F Clock     `json:"f"`
	}
	if err := json.Unmarshal([]byte(`{"a":"2026-12-10T09:30","b":"2026-12-10T09:30:15.5","c":"2026-12-10T00:30:00Z","d":"2026-12-10","e":"","f":"07:30"}`), &in); err != nil {
		t.Fatal(err)
	}
	if !in.A.Time().Equal(time.Date(2026, 12, 10, 9, 30, 0, 0, time.UTC)) || in.B.Time().Nanosecond() != 500000000 ||
		in.C.Time().Hour() != 0 || !in.D.Time().Equal(Day(2026, 12, 10)) || in.E.Value() != nil || in.F.Minutes() != 450 {
		t.Fatalf("%+v", in)
	}
	if err := json.Unmarshal([]byte(`{"a":"tomorrow"}`), &in); err == nil {
		t.Fatal("a bad date-time must fail")
	}
}

func TestAddMonthsClampsLikeJava(t *testing.T) {
	if got := AddMonths(Day(2026, 1, 31), 1); !got.Equal(Day(2026, 2, 28)) {
		t.Fatalf("got %v", got)
	}
	if got := AddMonths(Day(2026, 1, 31), 2); !got.Equal(Day(2026, 3, 31)) {
		t.Fatalf("got %v", got)
	}
	if got := AddMonths(Day(2024, 2, 29), 12); !got.Equal(Day(2025, 2, 28)) {
		t.Fatalf("got %v", got)
	}
	if got := AddMonths(Day(2026, 3, 15), -14); !got.Equal(Day(2025, 1, 15)) {
		t.Fatalf("got %v", got)
	}
	if n := MonthsBetween(Day(2000, 1, 15), Day(2026, 10, 1)); n != 26*12+9 {
		t.Fatalf("months %d", n)
	}
	if ClockOfTime(time.Date(2026, 1, 1, 7, 30, 0, 0, time.UTC)) != ClockOf(7, 30) {
		t.Fatal("clock of time")
	}
}
