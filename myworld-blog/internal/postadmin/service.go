package postadmin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/content"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/post"
)

// StatusPublished is the only status the public API shows. It has a publish date (the
// ck_bl_post_publish_date constraint), so publishing fills one in when the post has none.
const StatusPublished = "PUBLISHED"

var (
	ErrSlugTaken = &response.Error{Status: http.StatusConflict, Code: "BLOG006", Detail: "이미 쓰고 있는 주소입니다.",
		Fields: map[string]string{"slug": "이미 쓰고 있는 주소입니다."}}
	ErrCodeTaken = &response.Error{Status: http.StatusConflict, Code: "BLOG007", Detail: "이미 있는 코드입니다.",
		Fields: map[string]string{"code": "이미 있는 코드입니다."}}
)

var kst = time.FixedZone("KST", 9*60*60)

// PostInput is the body of POST /admin/posts and PUT /admin/posts/{postId}.
type PostInput struct {
	Slug         string   `json:"slug"`
	Title        string   `json:"title"`
	Summary      string   `json:"summary"`
	Body         string   `json:"body"`
	CategoryCode string   `json:"categoryCode"`
	SeriesCode   string   `json:"seriesCode"`
	SeriesOrder  int      `json:"seriesOrder"`
	PRNumber     int      `json:"prNumber"`
	Tags         []string `json:"tags"`
}

// StatusInput is the body of PUT /admin/posts/{postId}/status. PublishDate (YYYY-MM-DD) is
// optional: publishing without one keeps the post's date, or uses today when it has none
// (see publishDate).
type StatusInput struct {
	Status      string `json:"status"`
	PublishDate string `json:"publishDate"`
}

// PostItem is a post in the admin list. Display fields arrive formatted.
type PostItem struct {
	PostID          string   `json:"postId"`
	Slug            string   `json:"slug"`
	Title           string   `json:"title"`
	Summary         string   `json:"summary"`
	Status          string   `json:"status"`
	StatusName      string   `json:"statusName"`
	Public          bool     `json:"public"`
	CategoryCode    string   `json:"categoryCode"`
	CategoryName    string   `json:"categoryName"`
	SeriesCode      string   `json:"seriesCode,omitempty"`
	SeriesTitle     string   `json:"seriesTitle,omitempty"`
	SeriesOrder     int      `json:"seriesOrder,omitempty"`
	PRNumber        int      `json:"prNumber,omitempty"`
	Tags            []string `json:"tags"`
	PublishDate     string   `json:"publishDate,omitempty"`
	PublishDateText string   `json:"publishDateText"`
	ModifyText      string   `json:"modifyText,omitempty"`
	// PublicURL is the reader's page of a published post on the blog web app.
	PublicURL string `json:"publicUrl,omitempty"`
}

// PostDetail is one post for the editor: the list fields plus the markdown body.
type PostDetail struct {
	PostItem
	Body string `json:"body"`
}

// StatusItem is a post status code for the editor's status picker.
type StatusItem struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// CategoryItem is a category on the admin screen. The body of POST and PUT has the same fields.
type CategoryItem struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
	UseYN     string `json:"useYn"`
	PostCount int    `json:"postCount"`
}

// SeriesItem is a series on the admin screen. The body of POST and PUT has the same fields.
type SeriesItem struct {
	Code        string `json:"code"`
	Title       string `json:"title"`
	Description string `json:"description"`
	UseYN       string `json:"useYn"`
	PostCount   int    `json:"postCount"`
}

// Service checks admin input and turns rows into ready-to-draw responses.
type Service struct {
	repo   *Repository
	webURL string
}

// NewService takes webURL, the origin of the public blog web app that publicUrl points to.
func NewService(repo *Repository, webURL string) *Service {
	return &Service{repo: repo, webURL: strings.TrimRight(webURL, "/")}
}

const maxPageSize = 50

func (s *Service) ListPosts(ctx context.Context, status string, page, size int) (response.Page[PostItem], error) {
	if page < 0 {
		page = 0
	}
	if size <= 0 || size > maxPageSize {
		size = 20
	}
	rows, total, err := s.repo.ListPosts(ctx, strings.ToUpper(status), page, size)
	if err != nil {
		return response.Page[PostItem]{}, err
	}
	postIDs := make([]string, len(rows))
	for i, x := range rows {
		postIDs[i] = x.PostID
	}
	tags, err := s.repo.TagsOf(ctx, postIDs)
	if err != nil {
		return response.Page[PostItem]{}, err
	}
	items := make([]PostItem, len(rows))
	for i, x := range rows {
		items[i] = s.item(x, tags[x.PostID])
	}
	return response.NewPage(items, page, size, total), nil
}

// GetPost returns the post in any status, or response.ErrNotFound.
func (s *Service) GetPost(ctx context.Context, postID string) (PostDetail, error) {
	x, ok, err := s.repo.FindPost(ctx, postID)
	if err != nil {
		return PostDetail{}, err
	}
	if !ok {
		return PostDetail{}, response.ErrNotFound
	}
	tags, err := s.repo.TagsOf(ctx, []string{postID})
	if err != nil {
		return PostDetail{}, err
	}
	return PostDetail{PostItem: s.item(x, tags[postID]), Body: x.Body}, nil
}

// CreatePost stores a new draft. Tags that do not exist yet are created with it.
func (s *Service) CreatePost(ctx context.Context, in PostInput, actor string) (PostDetail, error) {
	f, err := s.fields(ctx, in)
	if err != nil {
		return PostDetail{}, err
	}
	postID := ids.NewULID()
	if err := s.repo.InsertPost(ctx, postID, f, actor); err != nil {
		return PostDetail{}, slugErr(err)
	}
	return s.GetPost(ctx, postID)
}

// UpdatePost rewrites a post in any status. A published post changes on the public site at once.
func (s *Service) UpdatePost(ctx context.Context, postID string, in PostInput, actor string) (PostDetail, error) {
	f, err := s.fields(ctx, in)
	if err != nil {
		return PostDetail{}, err
	}
	ok, err := s.repo.UpdatePost(ctx, postID, f, actor)
	if err != nil {
		return PostDetail{}, slugErr(err)
	}
	if !ok {
		return PostDetail{}, response.ErrNotFound
	}
	return s.GetPost(ctx, postID)
}

// SetStatus publishes (PUBLISHED), unpublishes (DRAFT) or hides (HIDDEN) a post.
func (s *Service) SetStatus(ctx context.Context, postID string, in StatusInput, actor string) (PostDetail, error) {
	status := strings.ToUpper(strings.TrimSpace(in.Status))
	known, err := s.repo.CodeExists(ctx, "bl_post_status", "status_code", status)
	if err != nil {
		return PostDetail{}, err
	}
	if !known {
		return PostDetail{}, invalid("status", "없는 상태입니다.")
	}
	var date *time.Time
	if in.PublishDate != "" {
		d, err := time.Parse(time.DateOnly, in.PublishDate)
		if err != nil {
			return PostDetail{}, invalid("publishDate", "날짜는 YYYY-MM-DD 로 써 주세요.")
		}
		date = &d
	}
	current, ok, err := s.repo.FindPost(ctx, postID)
	if err != nil {
		return PostDetail{}, err
	}
	if !ok {
		return PostDetail{}, response.ErrNotFound
	}
	date = publishDate(status, date, current.PublishDate, time.Now())
	if _, err := s.repo.SetStatus(ctx, postID, status, date, actor); err != nil {
		return PostDetail{}, err
	}
	return s.GetPost(ctx, postID)
}

// publishDate is the date to store with a status change, or nil to keep the stored one.
// A date the admin asked for always wins. The first publish without one uses today. Publishing
// again after DRAFT or HIDDEN keeps the first date: it is the date readers saw, the list and
// series order follow it, and pulling a post back for a fix must not move it to the top.
// An admin who wants a new date sends it.
func publishDate(status string, requested, stored *time.Time, now time.Time) *time.Time {
	if requested != nil || status != StatusPublished || stored != nil {
		return requested
	}
	today := Today(now)
	return &today
}

// Today is the date in Korea at now, the date a post published now carries.
func Today(now time.Time) time.Time {
	y, m, d := now.In(kst).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (s *Service) Statuses(ctx context.Context) ([]StatusItem, error) {
	rows, err := s.repo.Statuses(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StatusItem, len(rows))
	for i, x := range rows {
		out[i] = StatusItem(x)
	}
	return out, nil
}

func (s *Service) Categories(ctx context.Context) ([]CategoryItem, error) {
	rows, err := s.repo.Categories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CategoryItem, len(rows))
	for i, x := range rows {
		out[i] = CategoryItem(x)
	}
	return out, nil
}

// SaveCategory creates the category when create is true, otherwise updates the one at code.
func (s *Service) SaveCategory(ctx context.Context, code string, in CategoryItem, create bool, actor string) (CategoryItem, error) {
	x := categoryRow{Code: strings.TrimSpace(code), Name: strings.TrimSpace(in.Name), SortOrder: in.SortOrder, UseYN: yn(in.UseYN)}
	if err := checkCode(x.Code); err != nil {
		return CategoryItem{}, err
	}
	if x.Name == "" || utf8.RuneCountInString(x.Name) > 100 {
		return CategoryItem{}, invalid("name", "이름은 1~100자로 써 주세요.")
	}
	if create {
		if err := s.repo.InsertCategory(ctx, x, actor); err != nil {
			return CategoryItem{}, codeErr(err)
		}
	} else if ok, err := s.repo.UpdateCategory(ctx, x, actor); err != nil || !ok {
		return CategoryItem{}, notFoundOr(err)
	}
	return find(s.Categories(ctx))(func(c CategoryItem) bool { return c.Code == x.Code })
}

func (s *Service) Series(ctx context.Context) ([]SeriesItem, error) {
	rows, err := s.repo.Series(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SeriesItem, len(rows))
	for i, x := range rows {
		out[i] = SeriesItem{Code: x.Code, Title: x.Title, Description: deref(x.Description), UseYN: x.UseYN, PostCount: x.PostCount}
	}
	return out, nil
}

// SaveSeries creates the series when create is true, otherwise updates the one at code.
func (s *Service) SaveSeries(ctx context.Context, code string, in SeriesItem, create bool, actor string) (SeriesItem, error) {
	x := seriesRow{Code: strings.TrimSpace(code), Title: strings.TrimSpace(in.Title), Description: nullable(in.Description), UseYN: yn(in.UseYN)}
	if err := checkCode(x.Code); err != nil {
		return SeriesItem{}, err
	}
	if x.Title == "" || utf8.RuneCountInString(x.Title) > 200 {
		return SeriesItem{}, invalid("title", "제목은 1~200자로 써 주세요.")
	}
	if create {
		if err := s.repo.InsertSeries(ctx, x, actor); err != nil {
			return SeriesItem{}, codeErr(err)
		}
	} else if ok, err := s.repo.UpdateSeries(ctx, x, actor); err != nil || !ok {
		return SeriesItem{}, notFoundOr(err)
	}
	return find(s.Series(ctx))(func(c SeriesItem) bool { return c.Code == x.Code })
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

const (
	maxSlugLen = 120
	maxTagLen  = 60
	maxTags    = 10
)

// fields checks the input and computes what the reader needs from the body.
func (s *Service) fields(ctx context.Context, in PostInput) (PostFields, error) {
	slug := strings.TrimSpace(in.Slug)
	title := strings.TrimSpace(in.Title)
	switch {
	case !slugPattern.MatchString(slug) || len(slug) > maxSlugLen:
		return PostFields{}, invalid("slug", "주소는 영문 소문자, 숫자, 하이픈으로 120자 안에서 써 주세요.")
	case title == "" || utf8.RuneCountInString(title) > 200:
		return PostFields{}, invalid("title", "제목은 1~200자로 써 주세요.")
	case strings.TrimSpace(in.Body) == "":
		return PostFields{}, invalid("body", "본문을 써 주세요.")
	case in.SeriesOrder < 0 || in.PRNumber < 0:
		return PostFields{}, invalid("seriesOrder", "순서와 PR 번호는 0 이상이어야 합니다.")
	case in.SeriesCode != "" && in.SeriesOrder == 0:
		return PostFields{}, invalid("seriesOrder", "시리즈에 넣으려면 순서를 정해 주세요.")
	}
	if ok, err := s.repo.CodeExists(ctx, "bl_category", "category_code", in.CategoryCode); err != nil || !ok {
		return PostFields{}, errOr(err, invalid("categoryCode", "없는 카테고리입니다."))
	}
	if in.SeriesCode != "" {
		if ok, err := s.repo.CodeExists(ctx, "bl_series", "series_code", in.SeriesCode); err != nil || !ok {
			return PostFields{}, errOr(err, invalid("seriesCode", "없는 시리즈입니다."))
		}
	}
	tags := content.NormalizeTags(in.Tags)
	if len(tags) > maxTags {
		return PostFields{}, invalid("tags", "태그는 10개까지 붙일 수 있습니다.")
	}
	for _, t := range tags {
		if utf8.RuneCountInString(t) > maxTagLen {
			return PostFields{}, invalid("tags", "태그는 60자 안에서 써 주세요.")
		}
	}
	body := strings.ReplaceAll(in.Body, "\r\n", "\n")
	sum := sha256.Sum256([]byte(body))
	return PostFields{
		Slug:           slug,
		Title:          title,
		Summary:        nullable(in.Summary),
		BodySource:     body,
		BodyPlain:      content.Plain(body),
		BodyHash:       hex.EncodeToString(sum[:]),
		CategoryCode:   in.CategoryCode,
		SeriesCode:     nullable(in.SeriesCode),
		SeriesOrder:    positive(in.SeriesOrder),
		PRNumber:       positive(in.PRNumber),
		ReadingMinutes: content.ReadingMinutes(body),
		Tags:           tags,
	}, nil
}

func (s *Service) item(x postRow, tags []string) PostItem {
	if tags == nil {
		tags = []string{}
	}
	it := PostItem{
		PostID:          x.PostID,
		Slug:            x.Slug,
		Title:           x.Title,
		Summary:         deref(x.Summary),
		Status:          x.StatusCode,
		StatusName:      x.StatusName,
		Public:          x.StatusCode == StatusPublished,
		CategoryCode:    x.CategoryCode,
		CategoryName:    x.CategoryName,
		SeriesCode:      deref(x.SeriesCode),
		SeriesTitle:     deref(x.SeriesTitle),
		Tags:            tags,
		PublishDateText: "날짜 없음",
	}
	if x.SeriesOrder != nil {
		it.SeriesOrder = *x.SeriesOrder
	}
	if x.PRNumber != nil {
		it.PRNumber = *x.PRNumber
	}
	if x.PublishDate != nil {
		it.PublishDate = x.PublishDate.Format(time.DateOnly)
		it.PublishDateText = post.DateText(*x.PublishDate)
	}
	if x.ModifyDt != nil {
		it.ModifyText = x.ModifyDt.In(kst).Format("2006.01.02 15:04") // pgx reads TIMESTAMP as UTC
	}
	if it.Public {
		it.PublicURL = s.webURL + "/posts/" + url.PathEscape(x.Slug)
	}
	return it
}

var codePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func checkCode(code string) error {
	if !codePattern.MatchString(code) || len(code) > 40 {
		return invalid("code", "코드는 영문 소문자, 숫자, 하이픈으로 40자 안에서 써 주세요.")
	}
	return nil
}

func invalid(field, msg string) error {
	return &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: msg, Fields: map[string]string{field: msg}}
}

func slugErr(err error) error {
	if errors.Is(err, errDuplicate) {
		return ErrSlugTaken
	}
	return err
}

func codeErr(err error) error {
	if errors.Is(err, errDuplicate) {
		return ErrCodeTaken
	}
	return err
}

func notFoundOr(err error) error { return errOr(err, response.ErrNotFound) }

// errOr returns err when the lookup failed, otherwise the domain error for a missing row.
func errOr(err, missing error) error {
	if err != nil {
		return err
	}
	return missing
}

// find returns the first item that matches, or response.ErrNotFound.
func find[T any](items []T, err error) func(func(T) bool) (T, error) {
	return func(match func(T) bool) (T, error) {
		var zero T
		if err != nil {
			return zero, err
		}
		for _, it := range items {
			if match(it) {
				return it, nil
			}
		}
		return zero, response.ErrNotFound
	}
}

func yn(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), ids.No) {
		return ids.No
	}
	return ids.Yes
}

func nullable(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

func positive(n int) *int {
	if n <= 0 {
		return nil
	}
	return &n
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
