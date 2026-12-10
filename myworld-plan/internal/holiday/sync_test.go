package holiday

import (
	"reflect"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

/* data.go.kr sends items.item as an array, a single object for one result, or "" for none. */
func TestParseItemsShapes(t *testing.T) {
	many := `{"response":{"header":{"resultCode":"00","resultMsg":"NORMAL SERVICE."},"body":{"items":{"item":[
		{"dateKind":"01","dateName":"1월1일","isHoliday":"Y","locdate":20260101,"seq":1},
		{"dateKind":"01","dateName":"설날","isHoliday":"Y","locdate":20260217,"seq":1}]},"numOfRows":200,"pageNo":1,"totalCount":2}}}`
	one := `{"response":{"header":{"resultCode":"00"},"body":{"items":{"item":{"dateName":"식목일","isHoliday":"N","locdate":"20260405"}}}}}`
	none := `{"response":{"header":{"resultCode":"00"},"body":{"items":"","totalCount":0}}}`
	got, err := ParseItems([]byte(many))
	want := []Item{{"20260101", "1월1일", "Y"}, {"20260217", "설날", "Y"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("many: %v %v", got, err)
	}
	if got, err := ParseItems([]byte(one)); err != nil || !reflect.DeepEqual(got, []Item{{"20260405", "식목일", "N"}}) {
		t.Fatalf("one: %v %v", got, err)
	}
	if got, err := ParseItems([]byte(none)); err != nil || len(got) != 0 {
		t.Fatalf("none: %v %v", got, err)
	}
	if _, err := ParseItems([]byte(`{"response":{"header":{"resultCode":"30","resultMsg":"SERVICE KEY IS NOT REGISTERED ERROR."}}}`)); err == nil {
		t.Fatal("an error result code must fail")
	}
}

func TestChangedIsSymmetricDifference(t *testing.T) {
	a, b, c := jtime.Day(2026, 1, 1), jtime.Day(2026, 3, 1), jtime.Day(2026, 5, 5)
	got := Changed(map[time.Time]bool{a: true, b: true}, map[time.Time]bool{b: true, c: true})
	if !reflect.DeepEqual(got, []time.Time{a, c}) {
		t.Fatalf("got %v", got)
	}
}
