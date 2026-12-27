package blocks

import (
	"slices"
	"strings"
	"testing"
)

func TestShortNames(t *testing.T) {
	for name, want := range map[string]string{
		"가상역 (고속철도)":      "가상역",
		"가상역(고속철도)":       "가상역",
		"가상역 （고속철도）":      "가상역",
		"가상역 (고속 (남)) 광장": "가상역 광장",
		"지어낸 식당 본점":       "지어낸 식당",
		"지어낸 식당 허구점":      "지어낸 식당",
		"지어낸 식당 허구점 (2층)": "지어낸 식당 허구점|지어낸 식당",
		"편의점":             "",
		"가 본점":            "",
		"(가상)":            "",
		"가상역 (고속철도":       "",
		"지어낸 식당 점":        "",
		"지어낸 항구":          "",
	} {
		if got := strings.Join(shortNames(name), "|"); got != want {
			t.Errorf("shortNames(%q) = %q, want %q", name, got, want)
		}
	}
}

/* Each story names its place and is followed by the next; a card the writer left out goes where its story ends. */
func TestVlogPlaceCardsByShortNames(t *testing.T) {
	named := func(names ...string) []Place {
		var out []Place
		for _, n := range names {
			out = append(out, Place{Name: n})
		}
		return out
	}
	for name, c := range map[string]struct {
		places []Place
		in     []Block
		want   string
	}{
		"brackets": {named("가상역 (고속철도)", "허구 선착장"), []Block{txt("가상역에서 내렸어요"), txt("허구 선착장"), txt("끝")},
			"text [가상역 (고속철도)] text [허구 선착장] text"},
		"a branch": {named("지어낸 식당 본점", "허구 선착장"), []Block{txt("지어낸 식당에 갔어요"), txt("허구 선착장"), txt("끝")},
			"text [지어낸 식당 본점] text [허구 선착장] text"},
		"both": {named("지어낸 식당 허구점 (2층)", "허구 선착장"), []Block{txt("지어낸식당"), txt("허구 선착장"), txt("끝")},
			"text [지어낸 식당 허구점 (2층)] text [허구 선착장] text"},
		"the later place": {named("허구 선착장", "가상역 (고속철도)", "지어낸 항구"), []Block{txt("허구 선착장"), txt("가상역"), txt("지어낸 항구"), txt("끝")},
			"text [허구 선착장] text [가상역 (고속철도)] text [지어낸 항구] text"},
		"the same without brackets": {named("가상역 (고속)", "가상역 (일반)"), []Block{txt("가상역"), txt("끝")},
			"text text [가상역 (고속)] [가상역 (일반)]"},
		"a short name that is another's whole one": {named("가상역", "가상역 (고속)"), []Block{txt("가상역"), txt("끝")},
			"text [가상역] text [가상역 (고속)]"},
		"a longer name of another": {named("가상역 (고속)", "가상역 광장"), []Block{txt("가상역"), txt("가상역 광장"), txt("끝")},
			"text [가상역 (고속)] text [가상역 광장] text"},
		"only the longer name is said": {named("가상역 광장 (남쪽)", "가상역 (고속)"), []Block{txt("가상역 광장"), txt("끝")},
			"text [가상역 광장 (남쪽)] text [가상역 (고속)]"},
		"brackets alone":      {named("(가상)"), []Block{txt("가상"), txt("끝")}, "text text [(가상)]"},
		"an unclosed bracket": {named("가상역 (고속"), []Block{txt("가상역"), txt("끝")}, "text text [가상역 (고속]"},
		"the whole name, then the short word at the end": {named("가상 백화점", "허구 선착장"), []Block{txt("가상 백화점에 갔어요"), txt("허구 선착장"), txt("가상에서 돌아왔어요")},
			"text [가상 백화점] text [허구 선착장] text"},
		"the whole name, then the short word in the next story": {named("가상 백화점", "허구 선착장"), []Block{txt("가상 백화점"), txt("가상에서 배를 타고 허구 선착장"), txt("끝")},
			"text [가상 백화점] text [허구 선착장] text"},
		"another's short name hides the word": {named("가상", "가상 카페 본점"), []Block{txt("가상에 갔어요"), txt("가상 카페에 갔어요"), txt("끝")},
			"text [가상] text [가상 카페 본점] text"},
		"a card with a short name": {named("가상역 (고속철도)", "지어낸 식당 본점"), []Block{txt("1"), card("가상역"), txt("2"), card("지어낸 식당"), txt("3")},
			"text [가상역 (고속철도)] text [지어낸 식당 본점] text"},
		"a card with a short name twice": {named("가상역 (고속철도)"), []Block{card("가상역"), txt("1"), card("가상역")}, "[가상역 (고속철도)] text"},
		"a card two places would take":   {named("가상역 (고속)", "가상역 (일반)"), []Block{card("가상역"), txt("1")}, "text [가상역 (고속)] [가상역 (일반)]"},
	} {
		d, _ := Normalize(Document{Title: "t", Blocks: c.in}, Context{PostType: PostVlog, Places: c.places})
		if got := strings.ReplaceAll(layout(d), " ]", "]"); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

func TestAHandSaveDoesNotTakeAShortNameCard(t *testing.T) {
	c := Context{PostType: PostVlog, Places: []Place{{Name: "가상역 (고속철도)"}}, Edited: true}
	d, _ := Normalize(Document{Title: "t", Blocks: []Block{txt("1"), card("가상역"), txt("2")}}, c)
	if got := layout(d); strings.Contains(got, "[") {
		t.Errorf("got %s, want no card", got)
	}
}

func TestVlogTagsAreNotFilledWithTheRegionsDailyBesideAPlaces(t *testing.T) {
	f := TagFacts{Vlog: true, StoreName: "바람 부는 날", Places: []Place{{Name: "지어낸 항구", Address: "모래동 1-2"}}}
	got := SuggestTags([]string{"지어낸항구일상"}, f)
	if len(got) != MinTags || slices.Contains(got, "모래동일상") || !slices.Contains(got, "모래동브이로그") {
		t.Errorf("got %v", got)
	}
}

/* Tags the writer left out stay out even when nothing else is left to fill with. */
func TestVlogRewrittenTagsMayEndShort(t *testing.T) {
	f := TagFacts{Vlog: true, StoreName: "바람 부는 날"}
	got := SuggestRewrittenTags([]string{"산책"}, FillTags(f), f)
	if !slices.Equal(got, []string{"산책"}) {
		t.Errorf("got %v", got)
	}
}

func TestVlogTagsKeepOnePlaceWithEachDailyWord(t *testing.T) {
	places := []Place{{Name: "지어낸 항구 (남쪽)", Address: "지어낸시 가상구 모래동 1-2"}, {Name: "가상 카페 본점", Address: "지어낸시 허구구 바람동 3-4"}}
	f := TagFacts{Vlog: true, StoreName: "바람 부는 날", Places: places}
	has := func(tags []string, want ...string) []string {
		return slices.DeleteFunc(slices.Clone(want), func(w string) bool { return !slices.Contains(tags, w) })
	}
	daily := []string{"지어낸항구일상", "가상카페일상", "가상카페본점일상", "지어낸항구남쪽일상", "가상카페브이로그", "지어낸항구브이로그"}
	for name, c := range map[string]struct {
		raw, want []string
	}{
		"the writer's first of each":   {daily, []string{"지어낸항구일상", "가상카페브이로그"}},
		"the first region's one there": {append([]string{"모래동일상"}, daily...), []string{"모래동일상", "가상카페브이로그"}},
	} {
		got := SuggestTags(c.raw, f)
		if found := has(got, append([]string{"모래동일상"}, daily...)...); !slices.Equal(found, c.want) || len(got) < MinTags {
			t.Errorf("%s: %v of %v, want %v", name, found, got, c.want)
		}
	}
	if got := SuggestTags([]string{"지어낸항구가상카페", "지어낸항구남쪽가상카페본점"}, f); len(has(got, "지어낸항구가상카페", "지어낸항구남쪽가상카페본점")) != 0 {
		t.Errorf("short names joined: %v", got)
	}

	before := []string{"바람동일상", "지어낸항구가상카페", "지어낸항구일상", "가상카페일상"}
	got := SuggestRewrittenTags(append([]string{"지어낸항구남쪽일상"}, before...), before, f)
	if len(has(got, before...)) != len(before) || slices.Contains(got, "지어낸항구남쪽일상") || slices.Contains(got, "모래동일상") {
		t.Errorf("the owner's tags = %v", got)
	}
	got = SuggestRewrittenTags([]string{"산책"}, append([]string{"일상", "모래동브이로그"}, before...), f)
	if found := has(got, append([]string{"일상", "모래동브이로그"}, before...)...); len(found) != 0 || len(got) < MinTags {
		t.Errorf("tags the writer left out came back: %v of %v", found, got)
	}

	review := tagFacts()
	raw := []string{"지어낸식당일상"}
	if got, want := SuggestRewrittenTags(raw, []string{"가상역국수"}, review), SuggestTags(raw, review); !slices.Equal(got, want) {
		t.Errorf("a store review = %v, want %v", got, want)
	}
}
