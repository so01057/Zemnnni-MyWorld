// Package collect reads the owner's public Naver blog posts over plain HTTP, no browser: the post
// list (PostTitleListAsync) and each post's view page (PostView), turned into post.Post with the
// body as ordered blocks. It is polite on purpose: one request at a time with a pause between,
// and posts already stored are never fetched again, so a stopped run resumes where it left off.
package collect

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

// UserAgent is an ordinary desktop browser. The pages are public; a bot-looking agent only
// gets a different page.
const UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// MinRequestDelay is the floor for the pause between post requests. Settings cannot go lower.
const MinRequestDelay = time.Second

// maxPages stops a list that never ends, whatever Naver answers.
const maxPages = 1000

// Pacing is how long the collector waits. Before each post request it waits Request plus a
// random part of Jitter; between list pages it waits Page.
type Pacing struct {
	Request time.Duration
	Jitter  time.Duration
	Page    time.Duration
}

// DefaultPacing is 1.5 s + 0~1 s per post and 0.8 s per list page.
var DefaultPacing = Pacing{Request: 1500 * time.Millisecond, Jitter: time.Second, Page: 800 * time.Millisecond}

// Store is what the collector needs from the database.
type Store interface {
	KnownLogNos(ctx context.Context) (map[string]bool, error)
	SavePost(ctx context.Context, p post.Post) error
}

// Result counts one run. Skipped holds posts already stored and posts without a public body.
type Result struct {
	New     int
	Skipped int
	Failed  int
}

// Collector runs one collection against one blog.
type Collector struct {
	baseURL string
	blogID  string
	http    *http.Client
	store   Store
	pacing  Pacing
	sleep   func(context.Context, time.Duration) error
	now     func() time.Time
}

// New builds a collector. baseURL is https://blog.naver.com in production and a test server in
// tests. A Request delay below MinRequestDelay is raised to it.
func New(baseURL, blogID string, store Store, pacing Pacing) *Collector {
	if pacing.Request < MinRequestDelay {
		pacing.Request = MinRequestDelay
	}
	if pacing.Jitter < 0 {
		pacing.Jitter = 0
	}
	if pacing.Page < 0 {
		pacing.Page = 0
	}
	return &Collector{baseURL: baseURL, blogID: blogID, http: &http.Client{Timeout: 30 * time.Second},
		store: store, pacing: pacing, sleep: sleepCtx, now: time.Now}
}

// Run lists the blog, then fetches and stores every post not stored yet, at most limit of them
// when limit > 0. progress, when set, sees the counts after each post. A list request that fails
// ends the run with an error; a single post that fails only counts as Failed.
//
// No error or log line it makes holds the blog id: a failed request names its URL, so the id is
// replaced with *** first.
func (c *Collector) Run(ctx context.Context, limit int, progress func(Result)) (Result, error) {
	res, err := c.run(ctx, limit, progress)
	return res, c.redact(err)
}

func (c *Collector) run(ctx context.Context, limit int, progress func(Result)) (Result, error) {
	var res Result
	known, err := c.store.KnownLogNos(ctx)
	if err != nil {
		return res, err
	}
	items, skipped, err := c.list(ctx, known, limit)
	res.Skipped = skipped
	if err != nil {
		return res, err
	}
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	for _, it := range items {
		if err := c.sleep(ctx, c.requestDelay()); err != nil {
			return res, err
		}
		switch err := c.collectOne(ctx, it); {
		case err == nil:
			res.New++
		case errors.Is(err, errNotPublic):
			res.Skipped++
			slog.InfoContext(ctx, "[Collector] 공개 본문이 없어 건너뜀", "logNo", it.LogNo)
		case ctx.Err() != nil:
			return res, ctx.Err()
		default:
			res.Failed++
			slog.WarnContext(ctx, "[Collector] 글 수집 실패", "logNo", it.LogNo, "err", c.redact(err))
		}
		if progress != nil {
			progress(res)
		}
	}
	return res, nil
}

/*
list walks the list pages. It stops when a page brings no logNo this run has not seen (Naver
repeats the last page past the end), when the run has seen totalCount posts, or when it has
limit new posts. It returns the posts not stored yet, oldest page last, and how many it skipped
because they are stored.
*/
func (c *Collector) list(ctx context.Context, known map[string]bool, limit int) ([]ListItem, int, error) {
	seen := map[string]bool{}
	var items []ListItem
	skipped := 0
	for page := 1; page <= maxPages; page++ {
		if page > 1 {
			if err := c.sleep(ctx, c.pacing.Page); err != nil {
				return items, skipped, err
			}
		}
		body, err := c.get(ctx, c.listURL(page))
		if err != nil {
			return items, skipped, fmt.Errorf("list page %d: %w", page, err)
		}
		lp, err := ParseList(body)
		if err != nil {
			return items, skipped, fmt.Errorf("list page %d: %w", page, err)
		}
		fresh := 0
		for _, it := range lp.Items {
			if seen[it.LogNo] {
				continue
			}
			seen[it.LogNo] = true
			fresh++
			if known[it.LogNo] {
				skipped++
				continue
			}
			items = append(items, it)
		}
		switch {
		case fresh == 0:
			return items, skipped, nil
		case lp.TotalCount > 0 && len(seen) >= lp.TotalCount:
			return items, skipped, nil
		case limit > 0 && len(items) >= limit:
			return items, skipped, nil
		}
	}
	return items, skipped, nil
}

var errNotPublic = errors.New("no public body")

func (c *Collector) collectOne(ctx context.Context, it ListItem) error {
	body, err := c.get(ctx, c.postURL(it.LogNo))
	if err != nil {
		return err
	}
	parsed, ok, err := ParsePost(body)
	if err != nil {
		return err
	}
	if !ok {
		return errNotPublic
	}
	p := post.Post{
		LogNo:      it.LogNo,
		Title:      parsed.Title,
		CategoryNo: it.CategoryNo,
		Editor:     parsed.Editor,
		Blocks:     parsed.Blocks,
		Source:     post.SourceUnknown,
	}
	if p.Title == "" {
		p.Title = it.Title
	}
	now := c.now()
	if p.PublishedAt = ParseDate(parsed.PublishDate, now); p.PublishedAt == nil {
		p.PublishedAt = ParseDate(it.AddDate, now)
	}
	return c.store.SavePost(ctx, p)
}

func (c *Collector) listURL(page int) string {
	q := url.Values{}
	q.Set("blogId", c.blogID)
	q.Set("viewdate", "")
	q.Set("currentPage", strconv.Itoa(page))
	q.Set("categoryNo", "0")
	q.Set("parentCategoryNo", "")
	q.Set("countPerPage", "30")
	return c.baseURL + "/PostTitleListAsync.naver?" + q.Encode()
}

func (c *Collector) postURL(logNo string) string {
	q := url.Values{}
	q.Set("blogId", c.blogID)
	q.Set("logNo", logNo)
	q.Set("redirect", "Dlog")
	q.Set("widgetTypeCall", "true")
	return c.baseURL + "/PostView.naver?" + q.Encode()
}

func (c *Collector) get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept-Language", "ko-KR,ko;q=0.9")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, c.redact(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return body, c.redact(err)
}

// Redacted stands in for the blog id in errors and logs.
const Redacted = "***"

// Redact replaces the blog id, as written and as URL-encoded, with ***. An id shorter than three
// characters is left alone, so it cannot shred a message.
func Redact(s, blogID string) string {
	if len(blogID) < 3 {
		return s
	}
	for _, v := range []string{blogID, url.QueryEscape(blogID), url.PathEscape(blogID)} {
		s = strings.ReplaceAll(s, v, Redacted)
	}
	return s
}

/* redactedError says its cause's message without the blog id and still unwraps to the cause. */
type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }

func (c *Collector) redact(err error) error {
	if err == nil {
		return nil
	}
	msg := Redact(err.Error(), c.blogID)
	if msg == err.Error() {
		return err
	}
	return &redactedError{msg: msg, err: err}
}

func (c *Collector) requestDelay() time.Duration {
	d := c.pacing.Request
	if c.pacing.Jitter > 0 {
		d += time.Duration(rand.Int64N(int64(c.pacing.Jitter) + 1))
	}
	return d
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
