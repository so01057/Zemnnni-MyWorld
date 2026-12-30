package blocks

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

/* sidePhotos are n made-up side dish photos named s1.jpg, s2.jpg and on. */
func sidePhotos(n int) []Photo {
	var out []Photo
	for i := 1; i <= n; i++ {
		out = append(out, at(fmt.Sprintf("s%d.jpg", i), KindSide, "", 4, 0.9, fmt.Sprintf("지어낸 반찬 %d", i)))
	}
	return out
}

/* The side dishes are planned after the menu board and before the first ordered dish, in one slot, with or without a menu board (T-40dp). */
func TestSideDishesArePlannedBeforeTheOrderedDishes(t *testing.T) {
	for n, shape := range map[int]string{1: TypeImage, 3: TypeImageGroup, 5: TypeImageStrip} {
		for _, board := range []bool{true, false} {
			t.Run(fmt.Sprintf("%d photos, menu board %v", n, board), func(t *testing.T) {
				photos := []Photo{at("01.jpg", KindOther, "", 4, 0.9, "물컵"), at("02.jpg", KindFood, "", 4, 0.9, "모를 접시"),
					at("03.jpg", KindFood, "지어낸 만두", 4, 0.9, "만두"), at("04.jpg", KindFood, "지어낸 국수", 4, 0.9, "국수")}
				photos = append(photos, sidePhotos(n)...)
				photos = append(photos, at("05.jpg", KindInterior, "", 4, 0.9, "창가"), at("06.jpg", KindExterior, "", 4, 0.9, "간판"))
				want := []string{KindExterior, KindInterior}
				if board {
					photos = append(photos, at("07.jpg", KindMenuboard, "", 4, 0.9, "메뉴판"))
					want = append(want, KindMenuboard)
				}
				want = append(want, KindSide, "지어낸 국수", "지어낸 만두", "메뉴 모름", KindOther)
				p, note := BuildPlan(photos, planMenus)
				if p == nil {
					t.Fatal(note)
				}
				if got := p.SlotNames(); !reflect.DeepEqual(got, want) {
					t.Fatalf("slots = %v, want %v", got, want)
				}
				var sides []Slot
				for _, s := range p.Slots {
					if s.Kind == KindSide {
						sides = append(sides, s)
					}
				}
				if len(sides) != 1 || sides[0].Shape != shape || len(sides[0].Files) != n || sides[0].Menu != "" {
					t.Fatalf("side slots = %+v, want one %s of %d", sides, shape, n)
				}
			})
		}
	}
}

/* An ordered dish that looks like a side dish keeps its own slot in the owner's order. */
func TestAnOrderedSideDishIsAnOrderedDish(t *testing.T) {
	menus := []Menu{{Name: "지어낸 국수"}, {Name: "지어낸 김치"}}
	p, _ := BuildPlan([]Photo{at("01.jpg", KindFood, "지어낸 김치", 4, 0.9, "김치 접시"), at("02.jpg", KindFood, "지어낸 국수", 4, 0.9, "국수"),
		at("03.jpg", KindSide, "", 4, 0.9, "나물")}, menus)
	if got := strings.Join(p.SlotNames(), ","); got != "밑반찬,지어낸 국수,지어낸 김치" {
		t.Fatalf("slots = %s", got)
	}
}

/* sided is a made-up plan of 외관, 밑반찬, 지어낸 국수, 지어낸 만두. */
func sided() Context {
	photos := []Photo{at("01.jpg", KindExterior, "", 4, 0.9, "간판"), at("02.jpg", KindSide, "", 4, 0.9, "나물"),
		at("03.jpg", KindFood, "지어낸 국수", 4, 0.9, "국수"), at("04.jpg", KindFood, "지어낸 만두", 4, 0.9, "만두")}
	p, _ := BuildPlan(photos, planMenus)
	return Brief{Photos: photos, Menus: planMenus, Plan: p}.Context()
}

func TestArrangePutsTheSideDishesBackBeforeTheOrderedDishes(t *testing.T) {
	d := Document{Title: "t", Blocks: []Block{txt("가게 앞 간판이 밝았어요"), img("01.jpg"), txt("지어낸 국수는 국물이 맑았어요"), img("03.jpg"),
		txt("지어낸 만두는 주름이 촘촘했어요"), img("04.jpg"), txt("반찬은 나물이 나왔어요"), img("02.jpg")}}
	got, notes := Arrange(d, sided(), false)
	var files []string
	for _, b := range got.Blocks {
		if b.File != "" {
			files = append(files, b.File)
		}
	}
	if strings.Join(files, ",") != "01.jpg,02.jpg,03.jpg,04.jpg" || len(notes) != 1 || notes[0] != fmt.Sprintf(FixOrder, "1→3→4→2") {
		t.Fatalf("photos = %v, notes = %v", files, notes)
	}
}

func TestTheWordsByASideDishPhotoAreAboutTheSideDishes(t *testing.T) {
	c := sided()
	front := []Block{txt("가게 앞 간판이 밝았어요"), img("01.jpg")}
	dishes := []Block{txt("지어낸 국수는 국물이 맑았어요"), img("03.jpg"), txt("지어낸 만두는 주름이 촘촘했어요"), img("04.jpg")}
	cases := []struct {
		name string
		side []Block
		want string
	}{
		{"one block before", []Block{txt("반찬은 나물이 나왔어요"), img("02.jpg")}, ""},
		{"two blocks after", []Block{txt("상이 차려졌어요"), img("02.jpg"), txt("반찬은 나물이 나왔어요"), txt("소스도 함께 나왔어요")}, ""},
		{"an ordered dish introduced", []Block{txt("지어낸 만두부터 나왔어요"), img("02.jpg"), txt("반찬은 나물이 나왔어요")}, "시킨 메뉴(지어낸 만두)를 소개합니다"},
		{"no word of the side dishes", []Block{img("02.jpg")}, "사진 곁에 밑반찬 이야기가 없습니다"},
		{"three blocks after", []Block{txt("상이 차려졌어요"), img("02.jpg"), txt("반찬은 나물이 나왔어요"), txt("소스도 함께 나왔어요"), txt("국물도 따뜻했어요")}, "글 블록 3개입니다"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bs := append(append(append([]Block{}, front...), tc.side...), dishes...)
			var side []string
			for _, x := range finding(Check(Document{Title: "t", Blocks: bs}, c, nil), CheckPhotoPlanText).Issues {
				if strings.Contains(x, "2번째 칸(밑반찬)") {
					side = append(side, x)
				}
			}
			got := strings.Join(side, "\n")
			if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
				t.Fatalf("issues = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWithOrderFollowsTheOwnersOrder(t *testing.T) {
	p := sided().Plan
	cases := []struct {
		names []string
		want  string
		ok    bool
	}{
		{[]string{"외관", "지어낸 국수", "지어낸 만두", "밑반찬"}, "외관,지어낸 국수,지어낸 만두,밑반찬", true},
		{[]string{"지어낸  만두", "밑반찬"}, "외관,지어낸 만두,밑반찬,지어낸 국수", true},
		{[]string{"밑반찬", "없는 메뉴"}, "외관,밑반찬,지어낸 국수,지어낸 만두", false},
		{nil, "외관,밑반찬,지어낸 국수,지어낸 만두", false},
	}
	for _, tc := range cases {
		got, ok := p.WithOrder(tc.names)
		if ok != tc.ok || strings.Join(got.SlotNames(), ",") != tc.want {
			t.Errorf("WithOrder(%v) = %v %v, want %s", tc.names, got.SlotNames(), ok, tc.want)
		}
	}
	if got := strings.Join(p.SlotNames(), ","); got != "외관,밑반찬,지어낸 국수,지어낸 만두" {
		t.Fatalf("the plan itself must not change: %s", got)
	}
	if got, ok := (*Plan)(nil).WithOrder([]string{"외관", "내부"}); got != nil || ok {
		t.Fatalf("no plan stays no plan: %v %v", got, ok)
	}
}
