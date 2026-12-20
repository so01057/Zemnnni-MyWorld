package blocks

import "testing"

func TestNoAddressUnitsAfterNumbers(t *testing.T) {
	sideRoad := &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로12길 34"}
	mainRoad := &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 12"}
	for _, tc := range []struct {
		name, body string
		place      *Place
		pass       bool
	}{
		{"space before a floor", "지어낸로 12길 2 층이에요", mainRoad, true},
		{"space before an ordinal", "지어낸로 12길 3 번째 집이에요", mainRoad, true},
		{"space before minutes", "지어낸로 12 길 1 분 거리예요", mainRoad, true},
		{"number then another number", "지어낸로 12길 34 2층이에요", mainRoad, false},
		{"decimal km", "지어낸로 12길 1.5km 걸어요", mainRoad, true},
		{"decimal killo", "지어낸로 12길 0.3 킬로 거리예요", mainRoad, true},
		{"english floor", "지어낸로 12길 2F 입니다", mainRoad, true},
		{"english floor lower", "지어낸로 12길 2f 입니다", mainRoad, true},
		{"basement", "지어낸로 12길 B1 입니다", mainRoad, true},
		{"basement floor", "지어낸로 12길 B1층 입니다", mainRoad, true},
		{"letters after F", "지어낸로 12길 2Fa 입니다", mainRoad, false},
		{"side road place, floor", "지어낸로 12길 34층이에요", sideRoad, true},
		{"side road place, squashed floor", "지어낸로12길 34층이에요", sideRoad, true},
		{"side road place, spaced floor", "지어낸로12길 34 층이에요", sideRoad, true},
		{"side road place, english floor", "지어낸로 12길 34F 입니다", sideRoad, true},
		{"side road place, number", "지어낸로12길 34", sideRoad, false},
		{"side road place, spaced road", "지어낸로 12 길 34", sideRoad, false},
		{"side road place, particle", "지어낸로12길 34에 있는", sideRoad, false},
		{"main road, floor", "지어낸로 12층이에요", mainRoad, true},
		{"main road, number", "지어낸로 12에 있어요", mainRoad, false},
	} {
		d := Document{Title: "t", Blocks: []Block{text(tc.body), tc.place.Block()}}
		if f := find(checked(d, Context{Place: tc.place}), CheckNoAddress); f.Pass != tc.pass {
			t.Fatalf("%s: pass=%v, want %v: %+v", tc.name, f.Pass, tc.pass, f)
		}
	}
}
