package report

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

/* 2027-01-02 00:30 in Korea, still January 1st in UTC. */
var testNow = time.Date(2027, 1, 1, 15, 30, 0, 0, time.UTC)

func daily(date string) Input {
	return Input{Kind: KindDaily, Key: date, ReportDate: date, Title: "지어낸 보고", Summary: "지어낸 요약", Body: "# 지어낸 본문"}
}

func release(date string) Input {
	return Input{Kind: KindRelease, Key: "plan-20270101-0930", Service: "plan", ReportDate: date, Title: "지어낸 노트", Body: "본문"}
}

func with(in Input, change func(*Input)) Input {
	change(&in)
	return in
}

func quiet(in *Input) { off := false; in.Notify = &off }

/* badFields is the sorted-by-nothing set of fields check refused. */
func badFields(t *testing.T, in Input) map[string]string {
	t.Helper()
	_, err := check(in, testNow)
	if err == nil {
		return nil
	}
	var e *response.Error
	if !errors.As(err, &e) || e.Status != http.StatusBadRequest || len(e.Fields) == 0 {
		t.Fatalf("err = %v", err)
	}
	return e.Fields
}

func TestCheck(t *testing.T) {
	for name, c := range map[string]struct {
		in  Input
		bad string
	}{
		"daily":                       {daily("2027-01-02"), ""},
		"release":                     {release("2027-01-02"), ""},
		"empty summary":               {with(daily("2027-01-02"), func(i *Input) { i.Summary = "" }), ""},
		"summary may span lines":      {with(daily("2027-01-02"), func(i *Input) { i.Summary = "한 줄\n두 줄" }), ""},
		"unknown kind":                {with(daily("2027-01-02"), func(i *Input) { i.Kind = "weekly" }), "kind"},
		"daily key is not its date":   {with(daily("2027-01-02"), func(i *Input) { i.Key = "2027-01-01" }), "key"},
		"daily with a service":        {with(daily("2027-01-02"), func(i *Input) { i.Service = "plan" }), "service"},
		"release without a service":   {with(release("2027-01-02"), func(i *Input) { i.Service = "" }), "service"},
		"unknown service":             {with(release("2027-01-02"), func(i *Input) { i.Service = "mail" }), "service"},
		"key of 80":                   {with(release("2027-01-02"), func(i *Input) { i.Key = strings.Repeat("a", 80) }), ""},
		"key of 81":                   {with(release("2027-01-02"), func(i *Input) { i.Key = strings.Repeat("a", 81) }), "key"},
		"key with a slash":            {with(release("2027-01-02"), func(i *Input) { i.Key = "a/b" }), "key"},
		"key with a last newline":     {with(release("2027-01-02"), func(i *Input) { i.Key = "a\n" }), "key"},
		"title of 200":                {with(daily("2027-01-02"), func(i *Input) { i.Title = strings.Repeat("가", 200) }), ""},
		"title of 201":                {with(daily("2027-01-02"), func(i *Input) { i.Title = strings.Repeat("가", 201) }), "title"},
		"blank title":                 {with(daily("2027-01-02"), func(i *Input) { i.Title = " " }), "title"},
		"title with a newline":        {with(daily("2027-01-02"), func(i *Input) { i.Title = "가\n나" }), "title"},
		"title that changes its way":  {with(daily("2027-01-02"), func(i *Input) { i.Title = "가\u202e나" }), "title"},
		"quiet title is checked too":  {with(with(release("2027-01-02"), quiet), func(i *Input) { i.Title = "가\u2066나" }), "title"},
		"summary of 200":              {with(daily("2027-01-02"), func(i *Input) { i.Summary = strings.Repeat("가", 200) }), ""},
		"summary of 201":              {with(daily("2027-01-02"), func(i *Input) { i.Summary = strings.Repeat("가", 201) }), "summary"},
		"summary that changes itsway": {with(daily("2027-01-02"), func(i *Input) { i.Summary = "가\u202e나" }), "summary"},
		"empty body":                  {with(daily("2027-01-02"), func(i *Input) { i.Body = "" }), "body"},
		"body of 64KB":                {with(daily("2027-01-02"), func(i *Input) { i.Body = strings.Repeat("a", 64<<10) }), ""},
		"body over 64KB":              {with(daily("2027-01-02"), func(i *Input) { i.Body = strings.Repeat("a", 64<<10+1) }), "body"},
		"body with NUL":               {with(daily("2027-01-02"), func(i *Input) { i.Body = "a\x00b" }), "body"},
		"not a date":                  {release("2027-1-2"), "reportDate"},
		"tomorrow in Korea":           {daily("2027-01-03"), "reportDate"},
		"7 days ago":                  {daily("2026-12-26"), ""},
		"8 days ago":                  {daily("2026-12-25"), "reportDate"},
		"old release":                 {release("2026-12-25"), "reportDate"},
		"old quiet release":           {with(release("2026-12-25"), quiet), ""},
		"quiet release, a year ago":   {with(release("2026-01-02"), quiet), ""},
		"quiet release, older":        {with(release("2026-01-01"), quiet), "reportDate"},
		"old quiet daily":             {with(daily("2026-12-25"), quiet), "reportDate"},
	} {
		got := badFields(t, c.in)
		if c.bad == "" && got != nil || c.bad != "" && (len(got) != 1 || got[c.bad] == "") {
			t.Errorf("%s: refused %v, want %q", name, got, c.bad)
		}
	}
}

/* A minute before midnight in Korea the next day is refused; at midnight it is taken. */
func TestCheckTurnsAtMidnightInKorea(t *testing.T) {
	midnight := time.Date(2027, 1, 1, 15, 0, 0, 0, time.UTC)
	if _, err := check(daily("2027-01-02"), midnight.Add(-time.Minute)); err == nil {
		t.Error("23:59 must refuse the next day")
	}
	if _, err := check(daily("2027-01-02"), midnight); err != nil {
		t.Errorf("00:00: %v", err)
	}
	if _, err := check(daily("2026-12-25"), midnight.Add(-time.Minute)); err != nil {
		t.Errorf("23:59, 7 days before: %v", err)
	}
	if _, err := check(daily("2026-12-25"), midnight); err == nil {
		t.Error("00:00 must refuse what is now 8 days ago")
	}
}

/* The event leaves the report's body out and passes the contract at the longest key. */
func TestNewEvent(t *testing.T) {
	x := row{Kind: KindRelease, Key: strings.Repeat("k", 80), Title: "제목", Summary: "요약", Body: "본문은 비밀"}
	e := newEvent("01reporttestuser", x)
	if e.Service != "blog" || e.Type != "report.release" || e.Title != "제목" || e.Body != "요약" || e.Level != "info" ||
		e.Path != "/reports/release/"+x.Key || e.DedupeKey != "report.release:"+x.Key {
		t.Fatalf("event = %+v", e)
	}
}

func TestCursor(t *testing.T) {
	c := cursor{Date: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), ID: "01JTESTREPORT0000000000001"}
	if got, ok := parseCursor(c.String()); !ok || got != c {
		t.Fatalf("round trip = %+v, %v", got, ok)
	}
	for _, bad := range []string{"x", "2027-01-01", "2027-01-01_", "2027-13-01_" + c.ID, "2027-01-01_" + c.ID + "0", c.ID} {
		if _, ok := parseCursor(bad); ok {
			t.Errorf("%q must not be a cursor", bad)
		}
	}
}

func TestReadInput(t *testing.T) {
	read := func(body string) (Input, error) {
		return readInput(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	}
	in, err := read(`{"kind":"daily","title":"제목","notify":false,"service":null}`)
	if err != nil || in.Kind != "daily" || in.Title != "제목" || in.Notify == nil || *in.Notify || in.Service != "" {
		t.Fatalf("in = %+v, %v", in, err)
	}
	if in, err = read(`{"notify":null}`); err != nil || !notifies(in) {
		t.Fatalf("null notify = %+v, %v", in, err)
	}
	for _, bad := range []string{``, `[]`, `{} {}`, `{"userId":"x"}`, `{"Title":"x"}`, `{"title":1}`, `{"notify":"no"}`, "{\"title\":\"\xff\"}",
		`{"body":"` + strings.Repeat("a", maxRequest) + `"}`} {
		if _, err := read(bad); err == nil {
			t.Errorf("%.40q must be refused", bad)
		}
	}
	/* The longest body still gets through when every byte is escaped. */
	if in, err = read(`{"body":"` + strings.Repeat(`\u0009`, maxBody) + `"}`); err != nil || len(in.Body) != maxBody {
		t.Fatalf("escaped body = %d, %v", len(in.Body), err)
	}
}
