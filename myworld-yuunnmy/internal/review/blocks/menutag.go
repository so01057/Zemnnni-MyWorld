package blocks

import (
	"fmt"
	"strings"
)

// NoMenu is the photo tag of a photo the owner marked as no dish (the store, the menu board): the
// writer never introduces it as one.
const NoMenu = "__none__"

/*
MenuPhotos are the photos of one ordered dish, the owner's tags first: the photos tagged with it
when there are any (tagged is then true). Otherwise the untagged photos whose caption names it
(Mentions, so a "바닐라라떼" caption is not a "라떼" photo when both were ordered); a photo tagged
with another dish or NoMenu is never offered.
*/
func MenuPhotos(photos []Photo, menu string, menus []Menu) (files []string, tagged bool) {
	for _, p := range photos {
		if p.Menu != "" && p.Menu == menu {
			files = append(files, p.File)
		}
	}
	if len(files) > 0 {
		return files, true
	}
	for _, p := range photos {
		if p.Menu == "" && Mentions(p.Caption, menu, menus) {
			files = append(files, p.File)
		}
	}
	return files, false
}

/* taggedFiles are the photos of c tagged with menu, in order. */
func taggedFiles(c Context, menu string) []string {
	var out []string
	for _, f := range c.Files {
		if t := c.PhotoMenus[f]; t != "" && t == menu {
			out = append(out, f)
		}
	}
	return out
}

/*
photoMenuTag holds the writer to the owner's photo tags, judged on the words right before and
after each tagged photo (the blocks PHOTO_TEXT looks at):
  - a photo tagged with a dish needs a neighbour that names that dish (Mentions); words that name
    only other dishes, or no words at all, fail it
  - a photo tagged NoMenu fails when every neighbour with words names a dish that no other photo
    next to those words can be (an untagged photo, or one tagged with that dish)

Untagged photos are left to the writer, as before. It is for the report and the writer's fixes; it
never stops a save.
*/
func photoMenuTag(d Document, c Context) Finding {
	f := Finding{Code: CheckPhotoMenuTag, Name: "사람이 지정한 메뉴로 사진 소개", Pass: true, Issues: []string{}}
	n := 0
	for i, b := range d.Blocks {
		if b.Type != TypeImage {
			continue
		}
		n++
		tag := c.PhotoMenus[b.File]
		if tag == "" {
			continue
		}
		var near []int
		for _, j := range []int{i - 1, i + 1} {
			if j >= 0 && j < len(d.Blocks) && isWords(d, c, j) {
				near = append(near, j)
			}
		}
		which := fmt.Sprintf("%d번째 사진(%d번 블록, %s)", n, i+1, b.File)
		if tag == NoMenu {
			if claimed := claimedMenus(d, c, i, near); len(claimed) > 0 {
				f.Pass = false
				f.Issues = append(f.Issues, fmt.Sprintf("%s은 사람이 '메뉴 아님'으로 지정했는데 곁의 글이 메뉴(%s)로 소개합니다. 이 사진은 메뉴로 소개하지 않고 보이는 장면대로 씁니다.",
					which, strings.Join(claimed, ", ")))
			}
			continue
		}
		said, others := false, []string{}
		for _, j := range near {
			text := bodyText(d.Blocks[j])
			if Mentions(text, tag, c.Menus) {
				said = true
				break
			}
			others = appendNew(others, namedMenus(text, c.Menus)...)
		}
		if said {
			continue
		}
		f.Pass = false
		if len(others) > 0 {
			f.Issues = append(f.Issues, fmt.Sprintf("%s은 사람이 지정한 메뉴가 %q인데 곁의 글이 다른 메뉴(%s)로 소개합니다. 바로 앞이나 뒤 문단에서 목록 이름 그대로(%q) 소개해 주세요.",
				which, tag, strings.Join(others, ", "), tag))
		} else {
			f.Issues = append(f.Issues, fmt.Sprintf("%s은 사람이 지정한 메뉴가 %q인데 곁의 글이 그 메뉴를 말하지 않습니다. 바로 앞이나 뒤 문단에서 목록 이름 그대로(%q) 소개해 주세요.",
				which, tag, tag))
		}
	}
	return f
}

/*
claimedMenus are the dishes the words around the NoMenu photo at block i pass off as it: empty when
any neighbour names no dish, or names only dishes another photo next to it can be.
*/
func claimedMenus(d Document, c Context, i int, near []int) []string {
	if len(near) == 0 {
		return nil
	}
	var out []string
	for _, j := range near {
		named := namedMenus(bodyText(d.Blocks[j]), c.Menus)
		var left []string
		for _, m := range named {
			if !otherPhotoCanBe(d, c, i, j, m) {
				left = append(left, m)
			}
		}
		if len(left) == 0 {
			return nil
		}
		out = appendNew(out, left...)
	}
	return out
}

/* otherPhotoCanBe reports whether a photo next to block j, other than block i, may show menu. */
func otherPhotoCanBe(d Document, c Context, i, j int, menu string) bool {
	for _, k := range []int{j - 1, j + 1} {
		if k == i || k < 0 || k >= len(d.Blocks) || d.Blocks[k].Type != TypeImage {
			continue
		}
		if t := c.PhotoMenus[d.Blocks[k].File]; t == "" || t == menu {
			return true
		}
	}
	return false
}

/* namedMenus are the ordered dishes text names, in the owner's order. */
func namedMenus(text string, menus []Menu) []string {
	var out []string
	for _, m := range menus {
		if Mentions(text, m.Name, menus) {
			out = append(out, oneLine(m.Name))
		}
	}
	return out
}

func appendNew(list []string, xs ...string) []string {
	for _, x := range xs {
		found := false
		for _, y := range list {
			found = found || x == y
		}
		if !found {
			list = append(list, x)
		}
	}
	return list
}
