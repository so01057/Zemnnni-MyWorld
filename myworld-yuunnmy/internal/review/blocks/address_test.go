package blocks

import "testing"

func TestNoAddressUnitsAfterNumbers(t *testing.T) {
	sideRoad := &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로12길 34"}
	mainRoad := &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 12"}
	lotPlace := &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 12", Address: "지어낸시 지어낸구 지어낸동 123-4"}
	sideLot := &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로12길 34", Address: "지어낸시 지어낸구 지어낸동 567-8"}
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
		{"main road, word after space", "지어낸로 12 분위기 좋은 집", mainRoad, false},
		{"main road, whole address then word", "지어낸시 지어낸구 지어낸로 12 분위기 좋은 집", mainRoad, false},
		{"main road, opening", "지어낸로 12 개업한 곳", mainRoad, false},
		{"lot address, word", "지어낸동 123-4 분위기 좋은 집", lotPlace, false},
		{"lot address, landmark", "지어낸동 123-4 명소", lotPlace, false},
		{"other side road number, mood", "지어낸로 12길 34 분위기 좋은 집", mainRoad, false},
		{"other side road number, opening", "지어낸로 12길 34 개업한 곳", mainRoad, false},
		{"other side road number, menu", "지어낸로 12길 34 menu", mainRoad, false},
		{"side road place, whole address then word", "지어낸시 지어낸구 지어낸로12길 34 분위기 좋은 집", sideRoad, false},
		{"side road place, mood", "지어낸로12길 34 분위기 좋은 집", sideRoad, false},
		{"side road place, entrance", "지어낸로12길 34 초입", sideRoad, false},
		{"side road place lot, word", "지어낸동 567-8 분위기 좋은 집", sideLot, false},
		{"spaced floor then particle", "지어낸로 12길 2 층에 있어요", mainRoad, true},
		{"spaced minutes then particle", "지어낸로 12길 1 분이면 도착", mainRoad, true},
		{"spaced people then particle", "지어낸로 12길 2 명이서 갔어요", mainRoad, true},
		{"spaced things then particle", "지어낸로 12길 3 개만 시켰어요", mainRoad, true},
		{"spaced hours then particle", "지어낸로 12길 3 시간이면 돼요", mainRoad, true},
		{"spaced english floor then 층", "지어낸로 12길 2 f층", mainRoad, true},
		{"spaced english floor then 층, upper", "지어낸로 12길 2 F층에 있어요", mainRoad, true},
		{"main road, minutes then particle", "지어낸로 12 분이면 도착", mainRoad, true},
		{"word after space, snack bar", "지어낸로 12길 2 분식집", mainRoad, false},
		{"word after space, district", "지어낸로 12길 3 명동", mainRoad, false},
		{"side road place, number then minutes", "지어낸로12길 34 분이면", sideRoad, true},
		{"period word starts a word, cup", "지어낸로 12개월드컵 소식", mainRoad, false},
		{"period word starts a word, restaurant", "지어낸로 12주일식당 갔어요", mainRoad, false},
		{"period word starts a word, signboard", "지어낸로 12주간판 보고", mainRoad, false},
		{"period 3 months bare", "지어낸로 3개월간 다녔어요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 3"}, true},
		{"period 2 weeks bare", "지어낸로 2주간 다녔어요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 2"}, true},
		{"period possessive", "지어낸로 2주간의 휴가 뒤에 왔어요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 2"}, true},
		{"period months of", "지어낸로 3개월의 기다림", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 3"}, true},
		{"period months or", "지어낸로 3개월이나 기다렸어요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 3"}, true},
		{"period months nth", "지어낸로 3개월차 단골이에요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 3"}, true},
		{"period weeks every", "지어낸로 2주일마다 와요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 2"}, true},
		{"period months aged glued", "지어낸로 6개월숙성 고기", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 6"}, true},
		{"period 2 weeks glued", "지어낸로 12주간 다녔어요", mainRoad, true},
		{"months glued", "지어낸로 3개월간 다녔어요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 3"}, true},
		{"years glued", "지어낸로 2년째 단골이에요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 2"}, true},
		{"ordinal", "지어낸로 5번째 방문이에요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 5"}, true},
		{"spaced years", "지어낸로 3 년째 단골이에요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 3"}, true},
		{"hours", "지어낸로 12시간 줄 섰어요", mainRoad, true},
		{"servings", "지어낸로 2인분 시켰어요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 2"}, true},
		{"weeks, days, times", "지어낸로 3주 2일 4회 갔어요", &Place{Name: "지어낸 식당", RoadAddress: "지어낸시 지어낸구 지어낸로 3"}, true},
		{"word starting with a unit letter, japanese food", "지어낸로 12 일식집", mainRoad, false},
		{"word starting with a unit letter, parking", "지어낸로 12주차장", mainRoad, false},
		{"word glued to the number, choice", "지어낸로 12초이스 메뉴가 좋아요", mainRoad, false},
		{"word glued to the number, dumpling", "지어낸로 12개만두 맛집", mainRoad, false},
		{"word glued to the number, opening", "지어낸로 12개업 소식", mainRoad, false},
		{"spaced word glued, choice", "지어낸로 12 초이스 메뉴", mainRoad, false},
		{"glued seconds then particle", "지어낸로 12길 30초에 나와요", mainRoad, true},
		{"glued people then particle", "지어낸로 12길 2명이서 갔어요", mainRoad, true},
		{"glued things then particle", "지어낸로 12길 3개만 시켰어요", mainRoad, true},
		{"glued minutes then ending", "지어낸로 12길 5분이면 도착", mainRoad, true},
		{"regress walking distance", "지어낸로 12길 5분거리에 있어요", mainRoad, true},
		{"regress minutes span", "지어낸로 12길 10분간 기다렸어요", mainRoad, true},
		{"regress portions", "지어낸로 12길 2명분 시켰어요", mainRoad, true},
		{"regress months", "지어낸로 12길 3개월 만에 갔어요", mainRoad, true},
		{"regress people only", "지어낸로 12길 2명밖에 없었어요", mainRoad, true},
		{"regress glued lot word", "지어낸동 123-4명소", lotPlace, false},
		{"regress things only", "지어낸로 12길 3개만 시켰는데", mainRoad, true},
		{"regress seconds spaced", "지어낸로 12길 12초 만에 나왔다", mainRoad, true},
		{"regress seconds glued", "지어낸로 12길 12초만에 나왔다", mainRoad, true},
		{"regress each", "지어낸로 12길 1개씩", mainRoad, true},
		{"regress about", "지어낸로 12길 5분쯤", mainRoad, true},
		{"regress roughly", "지어낸로 12길 5분정도", mainRoad, true},
		{"regress people ending", "지어낸로 12길 2명이라", mainRoad, true},
		{"regress spaced distance", "지어낸로 12길 5분 거리", mainRoad, true},
		{"side road place, mood still caught", "지어낸로12길 34 분위기", sideRoad, false},
	} {
		d := Document{Title: "t", Blocks: []Block{text(tc.body), tc.place.Block()}}
		if f := find(checked(d, Context{Place: tc.place}), CheckNoAddress); f.Pass != tc.pass {
			t.Fatalf("%s: pass=%v, want %v: %+v", tc.name, f.Pass, tc.pass, f)
		}
	}
}
