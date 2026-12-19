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
