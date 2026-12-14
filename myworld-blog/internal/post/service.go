package post

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Summary is a post in a list. Dates arrive formatted so the viewer just prints them.
type Summary struct {
	Slug            string   `json:"slug"`
	Title           string   `json:"title"`
	Summary         string   `json:"summary"`
	CategoryCode    string   `json:"categoryCode"`
	CategoryName    string   `json:"categoryName"`
	Tags            []string `json:"tags"`
	SeriesCode      string   `json:"seriesCode,omitempty"`
	SeriesTitle     string   `json:"seriesTitle,omitempty"`
	SeriesOrder     int      `json:"seriesOrder,omitempty"`
	PRNumber        int      `json:"prNumber,omitempty"`
	ReadingMinutes  int      `json:"readingMinutes"`
	PublishDate     string   `json:"publishDate"`
	PublishDateText string   `json:"publishDateText"`
	MarkdownURL     string   `json:"markdownUrl"`
}

// Detail is the post page: the source body for the rich viewer plus everything around it.
type Detail struct {
	Summary
	Body         string    `json:"body"`
	AssetBase    string    `json:"assetBase"`
	TOC          []Heading `json:"toc"`
	PrevInSeries *Summary  `json:"prevInSeries,omitempty"`
	NextInSeries *Summary  `json:"nextInSeries,omitempty"`
	Related      []Summary `json:"related"`
}

// Service is the logic layer between the handler and the repository.
type Service struct {
	repo     *Repository
	basePath string
}

func NewService(repo *Repository, basePath string) *Service {
	return &Service{repo: repo, basePath: basePath}
}

const maxPageSize = 50

func (s *Service) List(ctx context.Context, f Filter, page, size int) (response.Page[Summary], error) {
	if page < 0 {
		page = 0
	}
	if size <= 0 || size > maxPageSize {
		size = 10
	}
	rows, total, err := s.repo.List(ctx, f, page, size)
	if err != nil {
		return response.Page[Summary]{}, err
	}
	items, err := s.summaries(ctx, rows)
	if err != nil {
		return response.Page[Summary]{}, err
	}
	return response.NewPage(items, page, size, total), nil
}

// Get returns the detail, or response.ErrNotFound.
func (s *Service) Get(ctx context.Context, slug string) (Detail, error) {
	x, body, ok, err := s.repo.FindBySlug(ctx, slug)
	if err != nil {
		return Detail{}, err
	}
	if !ok {
		return Detail{}, response.ErrNotFound
	}
	sums, err := s.summaries(ctx, []row{x})
	if err != nil {
		return Detail{}, err
	}
	d := Detail{
		Summary:   sums[0],
		Body:      body.Source,
		AssetBase: s.basePath + "/assets/" + x.Slug + "/",
		TOC:       TOC(body.Source),
		Related:   []Summary{},
	}
	if x.SeriesCode != nil && x.SeriesOrder != nil {
		prev, next, err := s.repo.SeriesNeighbors(ctx, *x.SeriesCode, *x.SeriesOrder)
		if err != nil {
			return Detail{}, err
		}
		d.PrevInSeries, d.NextInSeries = s.one(prev), s.one(next)
	}
	related, err := s.repo.Related(ctx, x.PostID, 3)
	if err != nil {
		return Detail{}, err
	}
	if len(related) > 0 {
		if d.Related, err = s.summaries(ctx, related); err != nil {
			return Detail{}, err
		}
	}
	return d, nil
}

// Markdown returns the plain markdown with a small header, for LLMs and downloads.
func (s *Service) Markdown(ctx context.Context, slug string) (string, error) {
	x, body, ok, err := s.repo.FindBySlug(ctx, slug)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", response.ErrNotFound
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", x.Title)
	fmt.Fprintf(&b, "- 날짜: %s\n- 카테고리: %s\n", x.PublishDate.Format(time.DateOnly), x.CategoryName)
	if x.Summary != nil {
		fmt.Fprintf(&b, "- 요약: %s\n", *x.Summary)
	}
	b.WriteString("\n")
	b.WriteString(body.Plain)
	return b.String(), nil
}

// SourceDir returns the post's folder under the posts root, for serving its images. Posts
// written in the database have no folder and so no images.
func (s *Service) SourceDir(ctx context.Context, slug string) (string, error) {
	_, body, ok, err := s.repo.FindBySlug(ctx, slug)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", response.ErrNotFound
	}
	if body.SourceDir == nil {
		return "", response.ErrNotFound
	}
	return *body.SourceDir, nil
}

func (s *Service) Categories(ctx context.Context) ([]Group, error) { return s.repo.Categories(ctx) }
func (s *Service) Tags(ctx context.Context) ([]Group, error)       { return s.repo.Tags(ctx) }
func (s *Service) Series(ctx context.Context) ([]Group, error)     { return s.repo.Series(ctx) }

// LLMsTxt follows the llms.txt convention: a title, a one-line description, then links.
func (s *Service) LLMsTxt(ctx context.Context) (string, error) {
	rows, err := s.repo.All(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# myworld 개발 블로그\n\n")
	b.WriteString("> myworld 플랫폼을 만들며 배운 것. 각 글은 순수 Markdown으로 읽을 수 있다.\n\n")
	b.WriteString("## Posts\n\n")
	for _, x := range rows {
		fmt.Fprintf(&b, "- [%s](%s/posts/%s.md)", x.Title, s.basePath, x.Slug)
		if x.Summary != nil {
			fmt.Fprintf(&b, ": %s", *x.Summary)
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

func (s *Service) one(x *row) *Summary {
	if x == nil {
		return nil
	}
	sum := s.toSummary(*x, nil)
	return &sum
}

func (s *Service) summaries(ctx context.Context, rows []row) ([]Summary, error) {
	ids := make([]string, len(rows))
	for i, x := range rows {
		ids[i] = x.PostID
	}
	tags, err := s.repo.TagsOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, len(rows))
	for i, x := range rows {
		out[i] = s.toSummary(x, tags[x.PostID])
	}
	return out, nil
}

func (s *Service) toSummary(x row, tags []string) Summary {
	if tags == nil {
		tags = []string{}
	}
	return Summary{
		Slug:            x.Slug,
		Title:           x.Title,
		Summary:         deref(x.Summary),
		CategoryCode:    x.CategoryCode,
		CategoryName:    x.CategoryName,
		Tags:            tags,
		SeriesCode:      deref(x.SeriesCode),
		SeriesTitle:     deref(x.SeriesTitle),
		SeriesOrder:     derefInt(x.SeriesOrder),
		PRNumber:        derefInt(x.PRNumber),
		ReadingMinutes:  x.ReadingMinutes,
		PublishDate:     x.PublishDate.Format(time.DateOnly),
		PublishDateText: DateText(x.PublishDate),
		MarkdownURL:     s.basePath + "/posts/" + x.Slug + ".md",
	}
}

// DateText formats a date the way the Korean UI shows it: 2026년 12월 8일.
func DateText(t time.Time) string {
	return fmt.Sprintf("%d년 %d월 %d일", t.Year(), int(t.Month()), t.Day())
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefInt(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}
