package setting

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

func TestPatchRequestTellsNullFromMissing(t *testing.T) {
	var in PatchRequest
	if err := json.Unmarshal([]byte(`{"defaultCycleLength":null,"historyCycleCount":3,"extra":1}`), &in); err != nil {
		t.Fatal(err)
	}
	if !in.DefaultCycleLength.Sent || in.DefaultCycleLength.Value != nil {
		t.Errorf("null: %+v, want sent without a value", in.DefaultCycleLength)
	}
	if !in.HistoryCycleCount.Sent || in.HistoryCycleCount.Value == nil || *in.HistoryCycleCount.Value != 3 {
		t.Errorf("value: %+v, want sent 3", in.HistoryCycleCount)
	}
	if in.NotificationTime.Sent || in.ShowHolidaysYn.Sent {
		t.Error("a missing field counts as sent")
	}
	for body, want := range map[string]bool{`{}`: true, `{"extra":1}`: true, `{"notificationTime":null}`: false, `{"showPeriodYn":"N"}`: false} {
		var in PatchRequest
		if err := json.Unmarshal([]byte(body), &in); err != nil || in.empty() != want {
			t.Errorf("empty(%s) = %v, %v, want %v", body, in.empty(), err, want)
		}
	}
}

func TestPatchRequestCheck(t *testing.T) {
	for _, tc := range []struct {
		body, code string
		clock      *jtime.Clock
	}{
		{body: `{}`},
		{body: `{"showHolidaysYn":"Y","showAnniversariesYn":"N","showPeriodYn":"N"}`},
		{body: `{"defaultCycleLength":null,"historyCycleCount":null,"notificationTime":null}`},
		{body: `{"defaultCycleLength":15,"historyCycleCount":24,"notificationTime":" "}`},
		{body: `{"notificationTime":"07:30"}`, clock: new(jtime.ClockOf(7, 30))},
		{body: `{"showHolidaysYn":null}`, code: "COMMON400"},
		{body: `{"showAnniversariesYn":""}`, code: "COMMON400"},
		{body: `{"showPeriodYn":"n"}`, code: "COMMON400"},
		{body: `{"notificationTime":"25:00"}`, code: "COMMON400"},
		{body: `{"defaultCycleLength":14}`, code: "PLAN041"},
		{body: `{"defaultCycleLength":61}`, code: "PLAN041"},
		{body: `{"historyCycleCount":1}`, code: "PLAN042"},
		{body: `{"historyCycleCount":25}`, code: "PLAN042"},
		{body: `{"showHolidaysYn":"N","historyCycleCount":25}`, code: "PLAN042"},
	} {
		var in PatchRequest
		if err := json.Unmarshal([]byte(tc.body), &in); err != nil {
			t.Fatalf("%s: %v", tc.body, err)
		}
		clock, err := in.check()
		code := ""
		var e *response.Error
		if errors.As(err, &e) {
			code = e.Code
		}
		if code != tc.code || (err != nil) != (tc.code != "") {
			t.Errorf("check(%s) = %v, want code %q", tc.body, err, tc.code)
		}
		if (clock == nil) != (tc.clock == nil) || clock != nil && *clock != *tc.clock {
			t.Errorf("check(%s) time = %v, want %v", tc.body, clock, tc.clock)
		}
	}
}
