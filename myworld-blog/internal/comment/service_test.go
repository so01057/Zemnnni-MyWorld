package comment

import (
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
)

func ptr(s string) *string { return &s }

var t0 = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func TestTreeNestsRepliesAndHidesWhatUsersMayNotSee(t *testing.T) {
	rows := []row{
		{CommentID: "A", AuthorName: "가", Body: "첫 댓글", StatusCode: StatusShown, CreateDt: t0, AuthorUserID: ptr("U1")},
		{CommentID: "B", AuthorName: "나", Body: "숨김", StatusCode: StatusHidden, CreateDt: t0},
		{CommentID: "C", AuthorName: "다", Body: "지운 부모", StatusCode: StatusShown, Deleted: true, CreateDt: t0},
		{CommentID: "D", AuthorName: "라", Body: "지운 부모, 답글 없음", StatusCode: StatusShown, Deleted: true, CreateDt: t0},
		{CommentID: "A1", ParentID: ptr("A"), AuthorName: "마", Body: "답글", StatusCode: StatusShown, CreateDt: t0},
		{CommentID: "A2", ParentID: ptr("A"), AuthorName: "바", Body: "보류 답글", StatusCode: StatusHeld, CreateDt: t0},
		{CommentID: "C1", ParentID: ptr("C"), AuthorName: "사", Body: "남은 답글", StatusCode: StatusShown, CreateDt: t0},
	}

	got := tree(rows, authheader.User{ID: "U1", Role: authheader.RoleUser})
	if len(got.Comments) != 2 || got.Comments[0].ID != "A" || got.Comments[1].ID != "C" {
		t.Fatalf("top level = %+v", got.Comments)
	}
	if len(got.Comments[0].Replies) != 1 || got.Comments[0].Replies[0].ID != "A1" {
		t.Fatalf("replies of A = %+v", got.Comments[0].Replies)
	}
	if !got.Comments[0].Mine || !got.Comments[0].Member || got.Comments[0].Status != "" {
		t.Fatalf("A flags = %+v", got.Comments[0])
	}
	deleted := got.Comments[1]
	if !deleted.Deleted || deleted.Body != "" || deleted.AuthorName != "" {
		t.Fatalf("deleted placeholder leaks content: %+v", deleted)
	}
	if got.Count != 3 {
		t.Fatalf("count = %d, want 3 (A, A1, C1)", got.Count)
	}

	admin := tree(rows, authheader.User{ID: "ADM", Role: authheader.RoleAdmin})
	if len(admin.Comments) != 3 || admin.Comments[1].Status != StatusHidden || len(admin.Comments[0].Replies) != 2 {
		t.Fatalf("admin view = %+v", admin.Comments)
	}
}

func TestStatusForHoldsManyLinks(t *testing.T) {
	if statusFor("참고 https://a.com http://b.com HTTPS://c.com", 3) != StatusShown {
		t.Fatal("three links should show")
	}
	if statusFor(strings.Repeat("https://x.com ", 4), 3) != StatusHeld {
		t.Fatal("four links should be held")
	}
}

func TestIPHashChangesWithDayAndSecretButNotWithinADay(t *testing.T) {
	s := &Service{ipSecret: "s1", now: func() time.Time { return t0 }}
	a, b := s.IPHash("1.2.3.4"), s.IPHash("1.2.3.4")
	if a != b || len(a) != 64 || strings.Contains(a, "1.2.3.4") {
		t.Fatalf("same day hash = %q, %q", a, b)
	}
	if s.IPHash("") != "" {
		t.Fatal("no IP should give no hash")
	}
	next := &Service{ipSecret: "s1", now: func() time.Time { return t0.Add(24 * time.Hour) }}
	other := &Service{ipSecret: "s2", now: func() time.Time { return t0 }}
	if next.IPHash("1.2.3.4") == a || other.IPHash("1.2.3.4") == a {
		t.Fatal("hash must change with the day and the secret")
	}
}

func TestCreatedTextIsKoreanTime(t *testing.T) {
	if got := createdText(time.Date(2026, 12, 8, 15, 30, 0, 0, time.UTC)); got != "2026.12.09 00:30" {
		t.Fatalf("got %q", got)
	}
}
