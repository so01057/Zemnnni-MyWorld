package blocks

import (
	"slices"
	"strings"
	"testing"
)

/* tagFacts are made-up facts: no real shop, menu or address. */
func tagFacts() TagFacts {
	return TagFacts{
		StoreName: "지어낸 식당",
		Category:  "국수",
		Location:  "가상역 근처",
		Place: &Place{Name: "지어낸 식당 본점", Category: "음식점>국수", Address: "서울특별시 가상구 지어동 123-4",
			RoadAddress: "서울특별시 가상구 상상로 45 2층"},
		Menus: []string{"지어낸 국수", "가짜 만두"},
		Board: []string{"지어낸 국수", "없는 냉면"},
	}
}

func TestCleanTags(t *testing.T) {
	long := strings.Repeat("가", TagMaxChars+1)
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"hash spaces punctuation go", []string{"#지어낸 국수", "가상구-맛집!", " #Noodle "}, []string{"지어낸국수", "가상구맛집", "Noodle"}},
		{"only Hangul Latin digits", []string{"국수🍜", "面条국수", "2인세트"}, []string{"국수", "2인세트"}},
		{"too short or long", []string{"가", "#", long, "가나"}, []string{"가나"}},
		{"repeats without case", []string{"Noodle", "noodle", "NOODLE", "국수", "#국수"}, []string{"Noodle", "국수"}},
		{"nil is empty", nil, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CleanTags(c.in); !slices.Equal(got, c.want) {
				t.Fatalf("CleanTags(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
	var many []string
	for i := range MaxTags + 5 {
		many = append(many, "태그"+string(rune('가'+i)))
	}
	if got := CleanTags(many); len(got) != MaxTags {
		t.Fatalf("at most %d tags, got %d", MaxTags, len(got))
	}
}

func TestRegions(t *testing.T) {
	got := Regions(tagFacts())
	want := []string{"가상역", "지어동", "가상구", "서울"}
	if !slices.Equal(got, want) {
		t.Fatalf("Regions = %q, want %q", got, want)
	}
	f := TagFacts{Location: "종로3가역 3번 출구", Place: &Place{Address: "경기도 상상시 꿈나라1동 7"}}
	if got, want := Regions(f), []string{"종로3가역", "꿈나라1동", "상상"}; !slices.Equal(got, want) {
		t.Fatalf("Regions = %q, want %q", got, want)
	}
}

func TestSuggestTags(t *testing.T) {
	f := tagFacts()
	cases := []struct {
		name string
		raw  []string
		want []string
	}{
		{
			name: "dish category region first, then the rest, filled to ten",
			raw:  []string{"#데이트", "#지어낸국수", "가상구맛집", "#혼밥"},
			want: []string{"지어낸국수", "가상구맛집", "데이트", "혼밥", "가상역국수", "가상역맛집", "지어동국수", "지어동맛집", "가상구국수", "서울국수"},
		},
		{
			name: "no dish left uneaten, no detailed address, no superlative",
			raw: []string{"없는냉면", "없는냉면맛집", "지어낸국수", "상상로맛집", "상상로45", "123번지", "2층", "국수1등", "최고의국수", "가상구최강",
				"가상역", "가상역국수", "지어동국수", "가상구국수", "가상구맛집", "서울국수", "서울맛집", "가짜만두", "지어낸식당", "가상역가짜만두"},
			want: []string{"지어낸국수", "가상역", "가상역국수", "지어동국수", "가상구국수", "가상구맛집", "서울국수", "서울맛집", "가짜만두", "가상역가짜만두",
				"지어낸식당"},
		},
		{
			name: "banned ones go before the cut to twenty",
			raw: []string{"상상로45", "국수1등", "없는냉면", "지어낸국수", "가상역", "가상역국수", "지어동국수", "가상구국수", "가상구맛집", "서울국수",
				"서울맛집", "가짜만두", "가상역가짜만두", "지어동맛집", "가상역맛집", "가상구가짜만두", "서울가짜만두", "지어동가짜만두",
				"데이트", "혼밥", "점심", "저녁", "가족모임"},
			want: []string{"지어낸국수", "가상역", "가상역국수", "지어동국수", "가상구국수", "가상구맛집", "서울국수", "서울맛집", "가짜만두", "가상역가짜만두",
				"지어동맛집", "가상역맛집", "가상구가짜만두", "서울가짜만두", "지어동가짜만두", "데이트", "혼밥", "점심", "저녁", "가족모임"},
		},
		{
			name: "nothing from the writer is all fill",
			raw:  nil,
			want: []string{"가상역국수", "가상역맛집", "지어동국수", "지어동맛집", "가상구국수", "가상구맛집", "서울국수", "서울맛집", "가상역지어낸국수", "가상역가짜만두"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SuggestTags(c.raw, f); !slices.Equal(got, c.want) {
				t.Fatalf("SuggestTags = %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestSuggestTagsMakesNothingUp(t *testing.T) {
	f := TagFacts{StoreName: "지어낸 식당", Menus: []string{"지어낸 국수"}}
	got := SuggestTags(nil, f)
	if want := []string{"지어낸식당", "지어낸국수"}; !slices.Equal(got, want) {
		t.Fatalf("with no region or category only what the facts give: %q, want %q", got, want)
	}
	if got := SuggestTags(nil, TagFacts{}); got == nil || len(got) != 0 {
		t.Fatalf("no facts, no tags: %#v", got)
	}
	f.Location = "가상역"
	got = SuggestTags(nil, f)
	if want := []string{"가상역맛집", "가상역지어낸국수", "지어낸식당", "지어낸국수"}; !slices.Equal(got, want) {
		t.Fatalf("SuggestTags = %q, want %q", got, want)
	}
}

func TestSuggestTagsKeepsAtMostTwenty(t *testing.T) {
	var raw []string
	for i := range 30 {
		raw = append(raw, "지어낸국수"+string(rune('가'+i)))
	}
	if got := SuggestTags(raw, tagFacts()); len(got) != MaxTags {
		t.Fatalf("at most %d, got %d", MaxTags, len(got))
	}
}

func TestBriefTagFacts(t *testing.T) {
	b := Brief{StoreName: "지어낸 식당", Category: "국수", Location: "가상역", Menus: []Menu{{Name: "지어낸 국수"}},
		Photos: []Photo{{File: "01.jpg", Seen: &PhotoInsight{MenuItems: []MenuLine{{Name: "없는 냉면"}}}}, {File: "02.jpg"}}}
	f := b.TagFacts()
	if !slices.Equal(f.Menus, []string{"지어낸 국수"}) || !slices.Equal(f.Board, []string{"없는 냉면"}) || f.Location != "가상역" || f.Category != "국수" {
		t.Fatalf("TagFacts = %+v", f)
	}
}

/*
TestTagsBlockSurvivesTheCleaning is the export's tags line: one centred text block of hashtags,
which Sanitize keeps centred and Unmark leaves alone, since a # that starts a word is a hashtag.
*/
func TestTagsBlockSurvivesTheCleaning(t *testing.T) {
	if TagsBlock(nil) != nil {
		t.Fatal("no tags, no block")
	}
	b := TagsBlock([]string{"지어낸국수", "가상구맛집"})
	want := `<p style="text-align:center">#지어낸국수 #가상구맛집</p>`
	if b.Type != TypeText || b.HTML != want {
		t.Fatalf("TagsBlock = %+v", b)
	}
	if got, changed := Unmark(b.HTML); changed || got != want {
		t.Fatalf("Unmark changed the hashtags: %q %v", got, changed)
	}
	if got, removed := Sanitize(b.HTML); got != want || len(removed) > 0 {
		t.Fatalf("Sanitize = %q, removed %v", got, removed)
	}
}
