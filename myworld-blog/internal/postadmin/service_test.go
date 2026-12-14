package postadmin

import (
	"testing"
	"time"
)

func TestTodayIsKoreanDate(t *testing.T) {
	late := time.Date(2026, 12, 14, 16, 30, 0, 0, time.UTC)
	if got := Today(late).Format(time.DateOnly); got != "2026-12-15" {
		t.Fatalf("16:30 UTC is the next day in Korea, got %s", got)
	}
}

func TestItemFormatsDraftAndPublished(t *testing.T) {
	s := NewService(nil, "https://blog.example.test/")
	modified := time.Date(2026, 12, 14, 1, 5, 0, 0, time.UTC)
	draft := s.item(postRow{PostID: "p1", Slug: "a", StatusCode: "DRAFT", ModifyDt: &modified}, nil)
	if draft.Public || draft.PublicURL != "" || draft.PublishDateText != "날짜 없음" ||
		draft.ModifyText != "2026.12.14 10:05" || draft.Tags == nil {
		t.Fatalf("draft = %+v", draft)
	}
	day := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	pub := s.item(postRow{Slug: "a", StatusCode: StatusPublished, PublishDate: &day}, []string{"go"})
	if !pub.Public || pub.PublicURL != "https://blog.example.test/posts/a" || pub.PublishDate != "2026-12-08" ||
		pub.PublishDateText != "2026년 12월 8일" {
		t.Fatalf("published = %+v", pub)
	}
}

func TestPublishDate(t *testing.T) {
	now := time.Date(2026, 12, 14, 16, 30, 0, 0, time.UTC)
	first := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	asked := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	day := func(d *time.Time) string {
		if d == nil {
			return "keep"
		}
		return d.Format(time.DateOnly)
	}
	for _, c := range []struct {
		name              string
		status            string
		requested, stored *time.Time
		want              string
	}{
		{"first publish uses today in Korea", StatusPublished, nil, nil, "2026-12-15"},
		{"republish keeps the first date", StatusPublished, nil, &first, "keep"},
		{"asked date replaces the first date", StatusPublished, &asked, &first, "2026-12-20"},
		{"unpublish keeps the date", "DRAFT", nil, &first, "keep"},
		{"draft without a date stays without one", "DRAFT", nil, nil, "keep"},
		{"hide keeps the date", "HIDDEN", nil, &first, "keep"},
	} {
		if got := day(publishDate(c.status, c.requested, c.stored, now)); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestPublicURLEscapesSlug(t *testing.T) {
	s := NewService(nil, "https://blog.example.test")
	if got := s.item(postRow{Slug: "한글 글", StatusCode: StatusPublished}, nil).PublicURL; got != "https://blog.example.test/posts/%ED%95%9C%EA%B8%80%20%EA%B8%80" {
		t.Fatalf("publicUrl = %s", got)
	}
}

func TestCheckCode(t *testing.T) {
	for _, ok := range []string{"go-study", "a1"} {
		if checkCode(ok) != nil {
			t.Errorf("%q should pass", ok)
		}
	}
	for _, bad := range []string{"", "Go", "a_b", "-a", "a--b"} {
		if checkCode(bad) == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}
