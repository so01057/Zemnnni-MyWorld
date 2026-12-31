package writer

import (
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

func TestParseTakesTheJSONOutOfTheAnswer(t *testing.T) {
	d, err := Parse("초안입니다.\n```json\n" + `{"title":"t","blocks":[{"type":"text","html":"<p>가</p>"}]}` + "\n```\n끝")
	if err != nil || d.Title != "t" || len(d.Blocks) != 1 || d.Blocks[0].HTML != "<p>가</p>" {
		t.Fatalf("parse = %+v, %v", d, err)
	}
	if _, err := Parse(`{"title":"t","blocks":[]}`); err == nil {
		t.Fatal("a draft without blocks must fail")
	}
}

func TestRevisePromptShowsHTMLAsWritten(t *testing.T) {
	p, err := RevisePrompt(blocks.Brief{StoreName: "지어낸 식당"}, blocks.Document{Title: "t",
		Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: `<p style="text-align:center">가</p>`}}}, []string{"1번 블록 고치기"})
	if err != nil || !strings.Contains(p, `{"type":"text","html":"<p style=\"text-align:center\">가</p>"}`) || !strings.Contains(p, "- 1번 블록 고치기") ||
		!strings.Contains(p, "협찬 글이 아니다") {
		t.Fatalf("prompt = %s, %v", p, err)
	}
}

func TestMenuPhotosDoNotTakeALongerDishsPhoto(t *testing.T) {
	b := blocks.Brief{Menus: []blocks.Menu{{Name: "라떼"}, {Name: "바닐라 라떼"}},
		Photos: []blocks.Photo{{File: "01_a.jpg", Caption: "바닐라라떼 한 잔"}, {File: "02_b.jpg", Caption: "바닐라 라떼 거품"}, {File: "03_c.jpg", Caption: "따뜻한 라떼"}}}
	p, err := MenusPrompt(b, blocks.Document{Title: "t", Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: "<p>가</p>"}}}, []string{"라떼", "바닐라 라떼"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, "- 라떼 (이 메뉴 사진: 03_c.jpg)\n") || !strings.Contains(p, "- 바닐라 라떼 (이 메뉴 사진: 01_a.jpg, 02_b.jpg)\n") {
		t.Fatalf("prompt = %s", p)
	}
}

func TestPhotoListCarriesTheOwnersMenuTag(t *testing.T) {
	b := blocks.Brief{StoreName: "지어낸 식당", Menus: []blocks.Menu{{Name: "지어낸 짬뽕"}, {Name: "지어낸 짬뽕탕"}},
		Photos: []blocks.Photo{{File: "01_a.jpg", Caption: "국물", Menu: "지어낸 짬뽕탕", JPEG: []byte{1}}, {File: "02_b.jpg", Menu: blocks.NoMenu},
			{File: "03_c.jpg", Caption: "창가"}}}
	p := Prompt(b)
	for _, want := range []string{"1 (파일 이름 01_a.jpg) 메뉴: 지어낸 짬뽕탕(사람이 지정) 설명: 국물\n", "2 (파일 이름 02_b.jpg) 메뉴: 메뉴 아님(사람이 지정) (이미지 없음",
		"3 (파일 이름 03_c.jpg) 설명: 창가 (이미지 없음"} {
		if !strings.Contains(p, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, p)
		}
	}
	if img := Images(b.Photos); len(img) != 1 || img[0].Label != "사진 1 (파일 이름 01_a.jpg) 메뉴: 지어낸 짬뽕탕(사람이 지정) 설명: 국물" {
		t.Fatalf("images = %+v", img)
	}
	if s := System(blocks.Concept{}, 0); !strings.Contains(s, "반드시 그 메뉴 이름 그대로 소개") || !strings.Contains(s, "메뉴로 소개하지 않고") {
		t.Fatalf("system must hold the writer to the tags:\n%s", s)
	}
}

func TestMenusPromptPointsAtTheTaggedPhoto(t *testing.T) {
	b := blocks.Brief{Menus: []blocks.Menu{{Name: "지어낸 짬뽕"}, {Name: "지어낸 짬뽕탕"}},
		Photos: []blocks.Photo{{File: "01_a.jpg", Caption: "지어낸 짬뽕"}, {File: "02_b.jpg", Menu: "지어낸 짬뽕"}}}
	p, err := MenusPrompt(b, blocks.Document{Title: "t", Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: "<p>가</p>"}}}, []string{"지어낸 짬뽕", "지어낸 짬뽕탕"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, "- 지어낸 짬뽕 (사람이 이 메뉴로 지정한 사진: 02_b.jpg)\n") || !strings.Contains(p, "- 지어낸 짬뽕탕 (설명에 이 메뉴가 적힌 사진 없음") {
		t.Fatalf("prompt = %s", p)
	}
}

func TestThePhotoPlanKeepsOneNotePerKnownPhoto(t *testing.T) {
	a, err := parse(`{"title":"t","photoPlan":[{"file":" 02_b.jpg ","kind":"음식","menu":"지어낸  국수","note":"맑은\n국물"},` +
		`{"file":"01_a.jpg","kind":"외관","menu":null,"note":"간판"},{"file":"02_b.jpg","kind":"기타","menu":"","note":"두 번째"},` +
		`{"file":"09_z.jpg","kind":"음식","menu":"모름","note":"없는 사진"}],"blocks":[{"type":"text","html":"<p>가</p>"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	got := blocks.CleanPhotoPlan(a.plan, []string{"01_a.jpg", "02_b.jpg"})
	if len(got) != 2 || got[0].File != "02_b.jpg" || *got[0].Menu != "지어낸 국수" || got[0].Note != "맑은 국물" || got[1].Menu != nil {
		t.Fatalf("plan = %+v", got)
	}
	if a, err := parse(`{"title":"t","photoPlan":{"x":1},"feedbackNote":3,"blocks":[{"type":"text","html":"<p>가</p>"}]}`); err != nil || a.plan != nil || a.note != "" {
		t.Fatalf("a plan that is no list is no plan, a note that is no string is no note, and the draft still reads: %+v, %v", a, err)
	}
}

func TestWriterAvoidsStockWritingAndChecksItself(t *testing.T) {
	s := System(blocks.Concept{}, 0)
	for _, part := range []string{"AI식 상투 표현을 쓰지 않는다", "~의 끝판왕", "같은 틀로 시작하거나 같은 말로 끝맺기", "뜻 없는 정리·마무리 문장", "같은 형용사",
		"답하기 전에 쓴 초안을 스스로 한 번 점검", "포스팅 컨셉의 분위기", "AI식 상투 표현 종류가 하나라도 있는지"} {
		if !strings.Contains(s, part) {
			t.Fatalf("writer system misses %q", part)
		}
	}
}

func TestStyleFixesMayRewriteTheWholeBlock(t *testing.T) {
	p, err := RevisePrompt(blocks.Brief{StoreName: "지어낸 식당"}, blocks.Document{Title: "t",
		Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 글</p>"}}}, []string{"[3. 말투 가이드·컨셉·글 구성과 어긋나는가] 1번 블록: 지어낸 지적 → 고칠 방향: 지어낸 방향"})
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"지적된 블록 전체를 말투 가이드와 컨셉에 맞게 다시 써도 된다", "다른 AI식 상투 표현(", "새로 만들지 않고",
		"사진 블록과 블록 순서는 바꾸지 않는다", "새 사실을 더하지 않으며", "문단 길이도 함께", "그 밖의 지적은 지적된 부분만 고치고", KeepOrder} {
		if !strings.Contains(p, part) {
			t.Fatalf("revise prompt misses %q", part)
		}
	}
}

/* The main dish is read from the answer; none, null or anything but a string is no dish, never a failure. */
func TestTheMainDishIsReadFromTheAnswer(t *testing.T) {
	for keys, want := range map[string]string{`,"mainMenu":" 지어낸  국수 "`: "지어낸 국수", ``: "", `,"mainMenu":null`: "", `,"mainMenu":["지어낸 국수"]`: ""} {
		a, err := parse(`{"title":"t","blocks":[{"type":"text","html":"<p>가</p>"}]` + keys + `}`)
		if err != nil || a.main != want {
			t.Errorf("%q: main = %q, %v; want %q", keys, a.main, err, want)
		}
	}
	if !strings.Contains(System(blocks.Concept{}, 0), MainMenuRule) || strings.Contains(VlogSystem(blocks.Concept{}, 0), "mainMenu") {
		t.Fatal("only a store review's writer is asked for the main dish")
	}
}
