package report

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// The two kinds of report. ck_bl_report_kind holds the same values.
const (
	KindDaily   = "daily"
	KindRelease = "release"
)

// Services are what a release note can be about. This is the only list: the screen shows the
// values the API answers.
var Services = []string{"auth", "gateway", "portfolio", "invest", "plan", "blog", "yuunnmy", "notify",
	"home", "admin", "transcribe", "autopost", "notify-app", "infra"}

// keepOf is how many reports of each kind a user keeps. The oldest go first.
var keepOf = map[string]int{KindDaily: 400, KindRelease: 2000}

const (
	maxSummary = 200
	/* Counted in bytes: it bounds what is stored. */
	maxBody = 64 << 10

	recentDays = 7

	defaultLimit = 30
	maxLimit     = 100

	dateLayout = "2006-01-02"
)

var (
	kst        = time.FixedZone("KST", 9*60*60)
	keyPattern = regexp.MustCompile(`^[a-z0-9-]{1,80}$`)
	idPattern  = regexp.MustCompile(`^[0-9A-Z]{26}$`)
)

// Input is the body of POST /reports. There is no owner in it: it is always the caller.
type Input struct {
	Kind       string
	Key        string
	Service    string
	ReportDate string
	Title      string
	Summary    string
	Body       string
	/* nil means yes. false stores the report without a notification. */
	Notify *bool
}

// Saved is the answer to a save. Path is where the blog screen opens the report.
type Saved struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
	Path string `json:"path"`
}

// Item is one report in a list.
type Item struct {
	Kind           string `json:"kind"`
	Key            string `json:"key"`
	Service        string `json:"service,omitempty"`
	ReportDate     string `json:"reportDate"`
	ReportDateText string `json:"reportDateText"`
	Title          string `json:"title"`
	Summary        string `json:"summary"`
	Path           string `json:"path"`
}

// Detail is one report with its markdown body.
type Detail struct {
	Item
	Body string `json:"body"`
}

// Page is one page of a list. NextBefore is the before value of the next page, nil on the last.
// Services are the values the service filter takes.
type Page struct {
	Items      []Item   `json:"items"`
	HasNext    bool     `json:"hasNext"`
	NextBefore *string  `json:"nextBefore"`
	Services   []string `json:"services"`
}

// Service holds the report rules.
type Service struct {
	repo *Repository
	now  func() time.Time
}

// NewService takes the clock because the dates a report may have depend on today in Korea.
func NewService(repo *Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

// Save stores one report of userID and reports whether it is new. Only a new one is notified.
func (s *Service) Save(ctx context.Context, userID string, in Input) (*Saved, bool, error) {
	x, err := check(in, s.now())
	if err != nil {
		return nil, false, err
	}
	var event *notifyevent.Event
	if notifies(in) {
		event = newEvent(userID, x)
	}
	created, err := s.repo.Save(ctx, userID, x, event, keepOf[x.Kind])
	if err != nil {
		return nil, false, err
	}
	msg := "[report] 보고를 고침"
	if created {
		msg = "[report] 보고를 저장함"
	}
	slog.InfoContext(ctx, msg, "kind", x.Kind, "key", x.Key, "bytes", len(x.Body))
	return &Saved{Kind: x.Kind, Key: x.Key, Path: pathOf(x.Kind, x.Key)}, created, nil
}

// List is one page of the user's reports, newest first. limit is the raw query value: empty
// means defaultLimit, above maxLimit means maxLimit.
func (s *Service) List(ctx context.Context, userID, kind, service, before, limit string) (*Page, error) {
	f := filter{Kind: kind, Service: service}
	bad := map[string]string{}
	if kind != "" && !validKind(kind) {
		bad["kind"] = kindRule
	}
	if service != "" && !slices.Contains(Services, service) {
		bad["service"] = serviceRule()
	}
	if before != "" {
		c, ok := parseCursor(before)
		if !ok {
			bad["before"] = "앞 답의 nextBefore 값이어야 한다"
		}
		f.Before = &c
	}
	size := defaultLimit
	if limit != "" {
		n, err := strconv.Atoi(limit)
		if err != nil || n < 1 {
			bad["limit"] = "1 이상의 숫자여야 한다"
		}
		size = min(n, maxLimit)
	}
	if len(bad) > 0 {
		return nil, invalid(bad)
	}
	/* One more than asked tells whether another page follows. */
	rows, err := s.repo.List(ctx, userID, f, size+1)
	if err != nil {
		return nil, err
	}
	page := &Page{Items: []Item{}, Services: Services}
	if len(rows) > size {
		rows = rows[:size]
		next := cursor{Date: rows[size-1].Date, ID: rows[size-1].ReportID}.String()
		page.HasNext, page.NextBefore = true, &next
	}
	for _, x := range rows {
		page.Items = append(page.Items, itemOf(x))
	}
	return page, nil
}

// Get returns one report of the user. Someone else's and a missing one are the same 404.
func (s *Service) Get(ctx context.Context, userID, kind, key string) (*Detail, error) {
	if !validKind(kind) || !keyPattern.MatchString(key) {
		return nil, response.ErrNotFound
	}
	x, ok, err := s.repo.Get(ctx, userID, kind, key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, response.ErrNotFound
	}
	return &Detail{Item: itemOf(x), Body: x.Body}, nil
}

// Delete removes one report of the user, with the same 404 as Get.
func (s *Service) Delete(ctx context.Context, userID, kind, key string) error {
	if !validKind(kind) || !keyPattern.MatchString(key) {
		return response.ErrNotFound
	}
	ok, err := s.repo.Delete(ctx, userID, kind, key)
	if err != nil {
		return err
	}
	if !ok {
		return response.ErrNotFound
	}
	slog.InfoContext(ctx, "[report] 보고를 지움", "kind", kind, "key", key)
	return nil
}

// RemoveUser deletes everything a withdrawn user has here.
func (s *Service) RemoveUser(ctx context.Context, userID string) (int64, error) {
	return s.repo.RemoveUser(ctx, userID)
}

const kindRule = "daily 또는 release여야 한다"

func serviceRule() string { return strings.Join(Services, ", ") + " 중 하나여야 한다" }

func validKind(kind string) bool { return kind == KindDaily || kind == KindRelease }

func notifies(in Input) bool { return in.Notify == nil || *in.Notify }

// check applies every input rule and names each field that breaks one.
func check(in Input, now time.Time) (row, error) {
	bad := map[string]string{}
	if !validKind(in.Kind) {
		bad["kind"] = kindRule
	}
	date, err := time.Parse(dateLayout, in.ReportDate)
	if err != nil {
		bad["reportDate"] = "YYYY-MM-DD 날짜여야 한다"
	} else if why := checkDate(in, date, now); why != "" {
		bad["reportDate"] = why
	}
	switch {
	case !keyPattern.MatchString(in.Key):
		bad["key"] = "[a-z0-9-] 1~80자여야 한다"
	case in.Kind == KindDaily && in.Key != in.ReportDate:
		bad["key"] = "daily의 key는 reportDate와 같아야 한다"
	}
	switch {
	case in.Kind == KindDaily && in.Service != "":
		bad["service"] = "daily에는 넣지 않는다"
	case in.Kind == KindRelease && !slices.Contains(Services, in.Service):
		bad["service"] = serviceRule()
	}
	if why := contractRefuses(in.Title, ""); why != "" {
		bad["title"] = why
	}
	if why := contractRefuses("-", in.Summary); why != "" {
		bad["summary"] = why
	} else if utf8.RuneCountInString(in.Summary) > maxSummary {
		bad["summary"] = fmt.Sprintf("%d자를 넘는다", maxSummary)
	}
	switch {
	case strings.TrimSpace(in.Body) == "":
		bad["body"] = "비어 있다"
	case len(in.Body) > maxBody:
		bad["body"] = "64KB를 넘는다"
	case !utf8.ValidString(in.Body) || strings.ContainsRune(in.Body, 0):
		bad["body"] = "UTF-8 문자열이 아니다"
	}
	if len(bad) > 0 {
		return row{}, invalid(bad)
	}
	return row{Kind: in.Kind, Key: in.Key, Service: in.Service, Date: date, Title: in.Title, Summary: in.Summary, Body: in.Body}, nil
}

// checkDate says why date is out of range, or nothing. Today is the date in Korea.
func checkDate(in Input, date, now time.Time) string {
	y, m, d := now.In(kst).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	oldest, why := today.AddDate(0, 0, -recentDays), "오늘부터 7일 전까지여야 한다"
	if in.Kind == KindRelease && !notifies(in) {
		oldest, why = today.AddDate(-1, 0, 0), "오늘부터 1년 전까지여야 한다"
	}
	if date.After(today) || date.Before(oldest) {
		return why
	}
	return ""
}

// contractRefuses asks the notification contract itself about a title and a summary, so a
// report is never saved that its notification could not carry. It is asked even when no
// notification is made: the rule for a title does not depend on that.
func contractRefuses(title, summary string) string {
	e := newEvent("-", row{Kind: KindDaily, Key: "-", Title: title, Summary: summary})
	e.Version, e.EventID, e.OccurredAt = notifyevent.Version, ids.NewULID(), time.Unix(0, 0)
	err := e.Validate()
	if err == nil {
		return ""
	}
	/* "<ErrInvalid>: <field>: <why>". The contract's messages never hold the value. */
	msg := err.Error()
	return msg[strings.LastIndex(msg, ": ")+2:]
}

// newEvent is the notification of a new report. The report's body never goes in.
func newEvent(userID string, x row) *notifyevent.Event {
	return &notifyevent.Event{UserID: userID, Service: notifyevent.ServiceBlog, Type: "report." + x.Kind, Level: notifyevent.LevelInfo,
		Title: x.Title, Body: x.Summary, Path: pathOf(x.Kind, x.Key), DedupeKey: "report." + x.Kind + ":" + x.Key}
}

func pathOf(kind, key string) string { return "/reports/" + kind + "/" + key }

func itemOf(x row) Item {
	return Item{Kind: x.Kind, Key: x.Key, Service: x.Service, ReportDate: x.Date.Format(dateLayout),
		ReportDateText: x.Date.Format("2006년 1월 2일"), Title: x.Title, Summary: x.Summary, Path: pathOf(x.Kind, x.Key)}
}

// cursor is the last report of a page: the list goes on with what sorts after it. It holds the
// sort values themselves, so it still works when that report is deleted.
type cursor struct {
	Date time.Time
	ID   string
}

func (c cursor) String() string { return c.Date.Format(dateLayout) + "_" + c.ID }

func parseCursor(s string) (cursor, bool) {
	date, id, _ := strings.Cut(s, "_")
	d, err := time.Parse(dateLayout, date)
	return cursor{Date: d, ID: id}, err == nil && idPattern.MatchString(id)
}

func invalid(fields map[string]string) error {
	return &response.Error{Status: response.ErrInvalidRequest.Status, Code: response.ErrInvalidRequest.Code,
		Detail: response.ErrInvalidRequest.Detail, Fields: fields}
}
