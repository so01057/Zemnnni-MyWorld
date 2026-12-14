package dayphoto

import (
	"errors"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

func code(err error) string {
	var e *response.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func day(cover string, ids ...string) Day {
	d := Day{}
	for _, id := range ids {
		yn := "N"
		if id == cover {
			yn = "Y"
		}
		d = append(d, Photo{ID: id, CoverYn: yn})
	}
	return d
}

func TestFirstPhotoBecomesCover(t *testing.T) {
	if got := (Day{}).NewPhotoCoverYn(); got != "Y" {
		t.Fatalf("first photo cover_yn = %s", got)
	}
	if got := day("a", "a").NewPhotoCoverYn(); got != "N" {
		t.Fatalf("second photo cover_yn = %s", got)
	}
	if got := (Day{}).Cover(); got != "" {
		t.Fatalf("no photos, cover %q", got)
	}
}

func TestSetCover(t *testing.T) {
	d := day("a", "a", "b")
	if changed, err := d.SetCover("b"); err != nil || !changed {
		t.Fatalf("move to b = %v, %v", changed, err)
	}
	if changed, err := d.SetCover("a"); err != nil || changed {
		t.Fatalf("already the cover = %v, %v", changed, err)
	}
	if _, err := d.SetCover("x"); code(err) != "PLAN045" {
		t.Fatalf("photo of another day = %v", err)
	}
}

func TestDeletingCoverPromotesNextOldest(t *testing.T) {
	d := day("a", "a", "b", "c")
	if got := d.CoverAfterDelete("a"); got != "b" {
		t.Fatalf("after deleting the cover = %q, want the next oldest b", got)
	}
	if got := d.CoverAfterDelete("b"); got != "" {
		t.Fatalf("deleting a non-cover moves the cover to %q", got)
	}
	if got := day("b", "a", "b", "c").CoverAfterDelete("b"); got != "a" {
		t.Fatalf("a moved cover goes back to the oldest left, got %q", got)
	}
	if got := day("a", "a").CoverAfterDelete("a"); got != "" {
		t.Fatalf("last photo deleted leaves no cover, got %q", got)
	}
}
