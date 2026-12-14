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
	s := NewService(nil, "/api/v1/blog")
	modified := time.Date(2026, 12, 14, 1, 5, 0, 0, time.UTC)
	draft := s.item(postRow{PostID: "p1", Slug: "a", StatusCode: "DRAFT", ModifyDt: &modified}, nil)
	if draft.Public || draft.PublicURL != "" || draft.PublishDateText != "날짜 없음" ||
		draft.ModifyText != "2026.12.14 10:05" || draft.Tags == nil {
		t.Fatalf("draft = %+v", draft)
	}
	day := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	pub := s.item(postRow{Slug: "a", StatusCode: StatusPublished, PublishDate: &day}, []string{"go"})
	if !pub.Public || pub.PublicURL != "/api/v1/blog/posts/a" || pub.PublishDate != "2026-12-08" ||
		pub.PublishDateText != "2026년 12월 8일" {
		t.Fatalf("published = %+v", pub)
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
