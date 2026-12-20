package blocks

import (
	"strings"
	"testing"
)

/* Made-up dishes that are easy to mix up from a photo: one name inside the other. */
var tagMenus = []Menu{{Name: "지어낸 짬뽕"}, {Name: "지어낸 짬뽕탕"}, {Name: "가상 탕수육"}}

/* tagDoc is a draft of the given blocks: "img:<file>" is a photo, anything else a paragraph. */
func tagDoc(parts ...string) Document {
	d := Document{Title: "t"}
	for _, p := range parts {
		if f, ok := strings.CutPrefix(p, "img:"); ok {
			d.Blocks = append(d.Blocks, Block{Type: TypeImage, File: f})
			continue
		}
		d.Blocks = append(d.Blocks, Block{Type: TypeText, HTML: "<p>" + p + "</p>"})
	}
	return d
}

func tagCheck(d Document, tags map[string]string) Finding {
	files := []string{}
	for _, b := range d.Blocks {
		if b.Type == TypeImage {
			files = append(files, b.File)
		}
	}
	for _, f := range Check(d, Context{Files: files, Menus: tagMenus, PhotoMenus: tags}, nil) {
		if f.Code == CheckPhotoMenuTag {
			return f
		}
	}
	panic("no PHOTO_MENU_TAG finding")
}

func TestPhotoMenuTagHoldsTheWriterToTheOwnersTag(t *testing.T) {
	tags := map[string]string{"01_a.jpg": "지어낸 짬뽕탕", "02_b.jpg": NoMenu}
	cases := []struct {
		name  string
		doc   Document
		pass  bool
		issue string
	}{
		{"tagged dish named next to it", tagDoc("지어낸 짬뽕탕 국물이 붉어요", "img:01_a.jpg", "가게 안은 넓어요", "img:02_b.jpg", "창가 자리"), true, ""},
		{"tagged dish named after it", tagDoc("img:01_a.jpg", "지어낸짬뽕탕이 나왔어요", "img:02_b.jpg", "창가 자리"), true, ""},
		{"a shorter dish's name is another dish", tagDoc("지어낸 짬뽕 국물이 붉어요", "img:01_a.jpg", "가게 안은 넓어요", "img:02_b.jpg", "창가 자리"), false,
			`1번째 사진(2번 블록, 01_a.jpg)은 사람이 지정한 메뉴가 "지어낸 짬뽕탕"인데 곁의 글이 다른 메뉴(지어낸 짬뽕)로 소개합니다`},
		{"no dish named next to it", tagDoc("img:01_a.jpg", "따끈해 보여요", "img:02_b.jpg", "창가 자리"), false, "곁의 글이 그 메뉴를 말하지 않습니다"},
		{"no words next to it at all", tagDoc("img:01_a.jpg", "img:02_b.jpg", "창가 자리"), false, "곁의 글이 그 메뉴를 말하지 않습니다"},
		{"no-menu photo introduced as a dish", tagDoc("지어낸 짬뽕탕 국물이 붉어요", "img:01_a.jpg", "가상 탕수육이 바삭해 보여요", "img:02_b.jpg"), false,
			"2번째 사진(4번 블록, 02_b.jpg)은 사람이 '메뉴 아님'으로 지정했는데 곁의 글이 메뉴(가상 탕수육)로 소개합니다"},
		{"no-menu photo next to words about the tagged dish's photo", tagDoc("img:01_a.jpg", "지어낸 짬뽕탕이 나왔어요", "img:02_b.jpg"), true, ""},
		{"no-menu photo with one plain neighbour", tagDoc("지어낸 짬뽕탕", "img:01_a.jpg", "가상 탕수육도 시켰어요", "img:02_b.jpg", "창가 자리가 밝아요"), true, ""},
	}
	for _, c := range cases {
		f := tagCheck(c.doc, tags)
		if f.Pass != c.pass || (c.issue != "" && !strings.Contains(strings.Join(f.Issues, "\n"), c.issue)) {
			t.Errorf("%s: %+v", c.name, f)
		}
	}
}

func TestPhotoMenuTagLeavesUntaggedPhotosToTheWriter(t *testing.T) {
	d := tagDoc("지어낸 짬뽕 국물이 붉어요", "img:01_a.jpg", "img:02_b.jpg", "가상 탕수육")
	for _, tags := range []map[string]string{nil, {}} {
		if f := tagCheck(d, tags); !f.Pass || len(f.Issues) != 0 {
			t.Fatalf("no tags must pass as before: %+v", f)
		}
	}
}

func TestMissingDishSaysWhichPhotoTheOwnerTagged(t *testing.T) {
	d := tagDoc("img:01_a.jpg", "지어낸 짬뽕 국물", "img:02_b.jpg", "가상 탕수육")
	c := Context{Files: []string{"01_a.jpg", "02_b.jpg"}, Menus: tagMenus, PhotoMenus: map[string]string{"02_b.jpg": "지어낸 짬뽕탕"}}
	f := menusMentioned(d, c)
	if f.Pass || len(f.Issues) != 1 || !strings.Contains(f.Issues[0], `"지어낸 짬뽕탕"`) ||
		!strings.Contains(f.Issues[0], "사람이 이 메뉴로 지정한 사진(02_b.jpg) 바로 곁에") {
		t.Fatalf("finding = %+v", f)
	}
	c.PhotoMenus = nil
	if f := menusMentioned(d, c); strings.Contains(f.Issues[0], "지정한 사진") {
		t.Fatalf("without a tag the issue stays as before: %+v", f)
	}
}

func TestMenuPhotosTakeTheOwnersTagFirst(t *testing.T) {
	photos := []Photo{{File: "01_a.jpg", Caption: "지어낸 짬뽕"}, {File: "02_b.jpg", Menu: "지어낸 짬뽕"}, {File: "03_c.jpg", Caption: "지어낸 짬뽕", Menu: NoMenu},
		{File: "04_d.jpg", Caption: "가상 탕수육", Menu: "지어낸 짬뽕탕"}}
	if files, tagged := MenuPhotos(photos, "지어낸 짬뽕", tagMenus); !tagged || strings.Join(files, ",") != "02_b.jpg" {
		t.Fatalf("tagged = %v %v", files, tagged)
	}
	if files, tagged := MenuPhotos(photos, "가상 탕수육", tagMenus); tagged || len(files) != 0 {
		t.Fatalf("a photo tagged with another dish is never offered by its caption: %v %v", files, tagged)
	}
	photos[1].Menu = ""
	if files, tagged := MenuPhotos(photos, "지어낸 짬뽕", tagMenus); tagged || strings.Join(files, ",") != "01_a.jpg" {
		t.Fatalf("captions of untagged photos, as before: %v %v", files, tagged)
	}
}
