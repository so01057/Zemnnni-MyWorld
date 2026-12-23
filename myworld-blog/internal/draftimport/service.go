// Package draftimport saves the blog drafts that workers leave on PRs into bl_post once the PR
// is merged. It reads the public GitHub REST API (no token: the repository is public), keeps
// only comments by the repository owner, and saves through postadmin.Service.CreatePost, so a
// draft passes the same checks as one written in /manage. Posts are always DRAFT: this package
// never publishes, edits or hides a post. Publishing stays with the owner in /manage.
package draftimport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/postadmin"
)

// Actor is the creator and modifier of what the importer writes. It is no person.
const Actor = "draft-import"

// Statuses of a bl_draft_import row, from the bl_draft_import_status code table.
const (
	StatusWaiting = "WAITING"
	StatusSaved   = "SAVED"
	StatusExists  = "EXISTS"
	StatusInvalid = "INVALID"
	StatusClosed  = "CLOSED"
)

// FirstSince is where the very first run starts reading comments: the day posts moved to the
// database (PR #65). Every draft left since then is in range.
var FirstSince = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

const (
	// Overlap is how far before the last good run the next one starts reading, so a comment
	// GitHub lists late is not missed. Reading one twice changes nothing.
	Overlap = 24 * time.Hour
	// DefaultBudget is the GitHub requests one run may spend out of the 60 an hour allowed
	// without a token. What is left over waits for the next run.
	DefaultBudget = 40
	maxReason     = 1000
	// reasonTooLarge starts the reason of a row for a comment that was skipped unread.
	reasonTooLarge = "코멘트가 응답 크기 상한을 넘어 본문을 읽지 않았다. 초안인지는 모른다. "
	// maxPerPage is the page size the comment list starts with, the largest GitHub allows.
	maxPerPage = 100
)

// Store is what the importer keeps between runs. Repository is the database one.
type Store interface {
	Since(ctx context.Context) (time.Time, bool, error)
	SaveSince(ctx context.Context, t time.Time) error
	Find(ctx context.Context, pr int) (Record, bool, error)
	Insert(ctx context.Context, x Record) error
	InsertTooLarge(ctx context.Context, x Record) error
	ReplaceDraft(ctx context.Context, x Record) error
	Waiting(ctx context.Context) ([]Record, error)
	Finish(ctx context.Context, pr int, status, reason, postID string) error
	FindPost(ctx context.Context, slug string, prNumbers []int) (ExistingPost, bool, error)
}

// Poster saves a new draft post. postadmin.Service is the real one.
type Poster interface {
	CreatePost(ctx context.Context, in postadmin.PostInput, actor string) (postadmin.PostDetail, error)
}

// Importer runs the import. Build it with New.
type Importer struct {
	repo   string
	base   string
	store  Store
	posts  Poster
	http   *http.Client
	budget int
	// maxBody overrides the response size limit. Only tests set it.
	maxBody int
	// perPage is the comment page size the next run starts with. A run that had to shrink it
	// and then ran out of requests leaves it small, so the next one does not shrink it again.
	perPage int
	now     func() time.Time
}

// Options changes what New sets up. Tests use it to point at a fake GitHub server; the
// service passes none.
type Options struct {
	BaseURL string
	Budget  int
	HTTP    *http.Client
	Now     func() time.Time
}

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

// ValidRepo reports whether repo is an owner/name pair.
func ValidRepo(repo string) bool { return repoPattern.MatchString(repo) }

// New builds an importer for repo (owner/name) that reads GitHubAPI.
func New(repo string, store Store, posts Poster, opt Options) *Importer {
	im := &Importer{repo: repo, base: GitHubAPI, store: store, posts: posts, budget: DefaultBudget, perPage: maxPerPage, now: time.Now,
		http: &http.Client{Timeout: requestTimeout, CheckRedirect: noRedirect}}
	if opt.BaseURL != "" {
		im.base = strings.TrimRight(opt.BaseURL, "/")
	}
	if opt.Budget > 0 {
		im.budget = opt.Budget
	}
	if opt.HTTP != nil {
		c := *opt.HTTP
		c.CheckRedirect = noRedirect
		im.http = &c
	}
	if opt.Now != nil {
		im.now = opt.Now
	}
	return im
}

// Result counts what one run did. RetryAt is set when GitHub asked to wait.
type Result struct {
	Comments int
	Saved    int
	Exists   int
	Invalid  int
	Closed   int
	Waiting  int
	Complete bool
	RetryAt  time.Time
}

// Run imports once now and then every interval until ctx ends. A run GitHub turned away with
// a rate limit waits until the limit resets. Errors only log: the service keeps serving.
func (im *Importer) Run(ctx context.Context, every time.Duration) {
	slog.Info("[Importer] 블로그 초안 가져오기 시작", "repo", im.repo, "every", every.String())
	for {
		res, err := im.RunOnce(ctx)
		if errors.Is(err, errBudget) {
			slog.Info("[Importer] 요청 수 상한에 닿아 남은 것은 다음 차례로 넘긴다")
		} else if err != nil && !errors.Is(err, context.Canceled) {
			slog.Warn("[Importer] 초안 가져오기 실패, 다음 차례에 다시 시도", "error", err.Error())
		}
		slog.Info("[Importer] 초안 가져오기 차례 끝", "comments", res.Comments, "saved", res.Saved, "exists", res.Exists,
			"invalid", res.Invalid, "closed", res.Closed, "waiting", res.Waiting, "complete", res.Complete)
		wait := every
		if d := res.RetryAt.Sub(im.now()); d > wait {
			wait = d
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// RunOnce reads the draft comments changed since the cursor, then checks the merge of every
// PR still waiting and saves the merged ones. It stops at the request budget or a rate limit;
// what is left is picked up next run.
func (im *Importer) RunOnce(ctx context.Context) (Result, error) {
	var res Result
	start := im.now()
	// The comment list may spend half the budget, so the merge checks always get the rest.
	gh := &client{base: im.base, http: im.http, budget: (im.budget + 1) / 2, maxBody: im.maxBody, now: im.now}
	since, ok, err := im.store.Since(ctx)
	if err != nil {
		return res, err
	}
	if !ok {
		since = FirstSince
	}
	lastSeen, listErr := im.readComments(ctx, gh, since, &res)
	switch {
	case listErr == nil:
		res.Complete = true
		if err := im.store.SaveSince(ctx, start.Add(-Overlap)); err != nil {
			return res, err
		}
	case lastSeen.After(since):
		if err := im.store.SaveSince(ctx, lastSeen); err != nil {
			return res, err
		}
	}
	gh.budget = im.budget
	if !errors.Is(listErr, errBudget) && stop(listErr, &res) {
		return res, listErr
	}
	checkErr := im.checkWaiting(ctx, gh, &res)
	stop(checkErr, &res)
	return res, errors.Join(listErr, checkErr)
}

// stop reports whether err ends the run: a rate limit, the budget, or a cancelled context.
func stop(err error, res *Result) bool {
	var limit *rateLimited
	if errors.As(err, &limit) {
		res.RetryAt = limit.Until
		return true
	}
	return errors.Is(err, errBudget) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// readComments reads every page of issue comments updated since, oldest change first, and
// records the draft ones. It returns the latest updated_at it got through.
//
// Anyone can comment on a public repository, so a page of long comments can pass the response
// size limit. Such a page is read again in smaller pages, starting at the last comment that
// was read. A single comment over the limit is skipped, so it cannot hold the import up; what
// the cut-off answer still shows of it (id, PR, author) is logged and recorded.
func (im *Importer) readComments(ctx context.Context, gh *client, since time.Time, res *Result) (time.Time, error) {
	lastSeen := since
	next := im.commentsURL(lastSeen, im.perPage)
	for next != "" {
		var page []ghComment
		n, err := gh.get(ctx, next, &page)
		switch {
		case errors.Is(err, errTooLarge) && im.perPage > 1:
			im.perPage /= 2
			slog.Warn("[Importer] 코멘트 쪽이 크기 상한을 넘어 더 작게 나눠 다시 읽는다", "perPage", im.perPage)
			next = im.commentsURL(lastSeen, im.perPage)
			continue
		case errors.Is(err, errTooLarge):
			var big *tooLargeError
			errors.As(err, &big)
			if err := im.recordTooLarge(ctx, peekComment(big.head), next, res); err != nil {
				return lastSeen, err
			}
			next = n
			continue
		case err != nil:
			return lastSeen, err
		}
		for _, c := range page {
			if err := im.record(ctx, c, res); err != nil {
				return lastSeen, err
			}
			if c.UpdatedAt.After(lastSeen) {
				lastSeen = c.UpdatedAt
			}
		}
		next = n
	}
	im.perPage = maxPerPage
	return lastSeen, nil
}

func (im *Importer) commentsURL(since time.Time, perPage int) string {
	q := url.Values{"since": {since.UTC().Format(time.RFC3339)}, "sort": {"updated"}, "direction": {"asc"},
		"per_page": {strconv.Itoa(perPage)}}
	return im.base + "/repos/" + im.repo + "/issues/comments?" + q.Encode()
}

// record keeps a draft comment by the owner as its PR's draft. Anyone can comment on a public
// repository, so a draft by anybody else is never stored: only its PR number is logged.
func (im *Importer) record(ctx context.Context, c ghComment, res *Result) error {
	if !HasMarker(c.Body) {
		return nil
	}
	pr := im.prNumber(c.IssueURL)
	if pr == 0 {
		slog.Warn("[Importer] 초안 코멘트의 PR 번호를 읽지 못해 건너뜀", "commentId", c.ID)
		return nil
	}
	if c.AuthorAssociation != "OWNER" {
		slog.Warn("[Importer] 저장소 주인이 아닌 사람의 초안 코멘트라 건너뜀", "pr", pr)
		return nil
	}
	res.Comments++
	x := Record{PRNumber: pr, CommentID: c.ID, CommentCreate: c.CreatedAt, CommentUpdate: c.UpdatedAt, CommentBody: c.Body}
	old, ok, err := im.store.Find(ctx, pr)
	switch {
	case err != nil:
		return err
	case !ok:
		return im.store.Insert(ctx, x)
	case old.Status != StatusWaiting && old.Status != StatusInvalid:
		return nil
	case tooLargeRow(old) || newer(x, old):
		return im.store.ReplaceDraft(ctx, x)
	}
	return nil
}

// recordTooLarge logs a comment that was skipped for its size and, when the owner may have
// written it, leaves an INVALID row for its PR, so the owner can see which PR's draft was not
// saved. c holds only what peekComment could read; the body is never read or stored. A PR that
// already has a row keeps it, so the same comment adds a row once. A comment known to be by
// somebody else is only logged, as record does with their drafts. GitHub sends the author
// after the body, so on a real response the author is unknown and anybody's comment gets the
// row; it gives way to any draft read for the PR (tooLargeRow).
func (im *Importer) recordTooLarge(ctx context.Context, c ghComment, url string, res *Result) error {
	pr := im.prNumber(c.IssueURL)
	author := c.AuthorAssociation
	if author == "" {
		author = "모름"
	}
	if c.ID == 0 || pr == 0 {
		slog.Warn("[Importer] 코멘트 하나가 크기 상한을 넘어 건너뜀, 코멘트 id나 PR 번호를 읽지 못해 기록하지 못함",
			"pr", pr, "commentId", c.ID, "author", author, "url", url)
		return nil
	}
	slog.Warn("[Importer] 코멘트 하나가 크기 상한을 넘어 건너뜀", "pr", pr, "commentId", c.ID, "author", author)
	reason := reasonTooLarge + "작성자: OWNER"
	switch c.AuthorAssociation {
	case "OWNER":
	case "":
		reason = reasonTooLarge + "작성자가 저장소 주인인지 모른다"
	default:
		return nil
	}
	if _, ok, err := im.store.Find(ctx, pr); err != nil || ok {
		return err
	}
	res.Invalid++
	return im.store.InsertTooLarge(ctx, Record{PRNumber: pr, CommentID: c.ID, CommentCreate: c.CreatedAt, CommentUpdate: c.UpdatedAt,
		Status: StatusInvalid, Reason: reason})
}

// tooLargeRow reports whether old is the row of a comment skipped for its size. It holds no
// draft (a draft's body is never empty), so any draft read for the PR replaces it.
func tooLargeRow(old Record) bool { return old.Status == StatusInvalid && old.CommentBody == "" }

// newer reports whether comment c should replace the stored one: the same comment edited
// later, or a comment posted after it (the last draft on a PR wins, as in blog-draft.mjs).
func newer(c, old Record) bool {
	if c.CommentID == old.CommentID {
		return c.CommentUpdate.After(old.CommentUpdate)
	}
	if !c.CommentCreate.Equal(old.CommentCreate) {
		return c.CommentCreate.After(old.CommentCreate)
	}
	return c.CommentID > old.CommentID
}

// prNumber reads the number from an issue_url of this repository, or 0.
func (im *Importer) prNumber(issueURL string) int {
	prefix := im.base + "/repos/" + im.repo + "/issues/"
	if !strings.HasPrefix(issueURL, prefix) {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(issueURL, prefix))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// checkWaiting asks GitHub whether each waiting PR is merged and settles the ones that are.
func (im *Importer) checkWaiting(ctx context.Context, gh *client, res *Result) error {
	waiting, err := im.store.Waiting(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for i, x := range waiting {
		var pull ghPull
		_, err := gh.get(ctx, fmt.Sprintf("%s/repos/%s/pulls/%d", im.base, im.repo, x.PRNumber), &pull)
		switch {
		case errors.Is(err, errNotFound):
			err = im.finish(ctx, x, StatusClosed, "PR이 아닌 이슈의 코멘트다", "", res)
		case err != nil:
		case pull.MergedAt != nil:
			err = im.save(ctx, x, res)
		case pull.State == "closed":
			err = im.finish(ctx, x, StatusClosed, "머지 없이 닫혔다", "", res)
		default:
			res.Waiting++
		}
		if stop(err, res) {
			res.Waiting += len(waiting) - i
			return err
		}
		if err != nil {
			slog.Warn("[Importer] PR 확인 실패, 다음 차례에 다시 확인", "pr", x.PRNumber, "error", err.Error())
			res.Waiting++
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// save turns a merged PR's draft into a DRAFT post. When a post with the same slug or PR
// number is already there it creates nothing. That also covers a run that stopped after the
// post was saved but before the row was: the next run finds its own post and marks it SAVED.
func (im *Importer) save(ctx context.Context, x Record, res *Result) error {
	draft, ok := ExtractDraft(x.CommentBody)
	if !ok {
		return im.finish(ctx, x, StatusInvalid, "초안 코멘트에 ```markdown 블록이 없다", "", res)
	}
	p, err := ParsePost(draft)
	if err != nil {
		return im.finish(ctx, x, StatusInvalid, err.Error(), "", res)
	}
	form, problems, warnings := ToForm(p)
	for _, w := range warnings {
		slog.Info("[Importer] 초안 칸 경고", "pr", x.PRNumber, "warning", w)
	}
	if len(problems) > 0 {
		return im.finish(ctx, x, StatusInvalid, fieldText(problems), "", res)
	}
	in := ToInput(form, x.PRNumber)
	prs := []int{x.PRNumber}
	if in.PRNumber != x.PRNumber {
		prs = append(prs, in.PRNumber)
	}
	if found, ok, err := im.store.FindPost(ctx, in.Slug, prs); err != nil {
		return err
	} else if ok {
		if found.Creator == Actor && found.PRNumber == in.PRNumber {
			return im.finish(ctx, x, StatusSaved, "지난 차례에 저장한 글이다", found.PostID, res)
		}
		return im.finish(ctx, x, StatusExists, "같은 slug나 PR 번호의 글이 이미 있다", found.PostID, res)
	}
	post, err := im.posts.CreatePost(ctx, in, Actor)
	var bad *response.Error
	switch {
	case errors.Is(err, postadmin.ErrSlugTaken):
		return im.finish(ctx, x, StatusExists, "같은 slug의 글이 이미 있다", "", res)
	case errors.As(err, &bad) && bad.Status == http.StatusBadRequest:
		reason := bad.Detail
		if len(bad.Fields) > 0 {
			reason = fieldText(bad.Fields)
		}
		return im.finish(ctx, x, StatusInvalid, reason, "", res)
	case err != nil:
		return err
	}
	slog.Info("[Importer] 초안 저장", "pr", x.PRNumber, "postId", post.PostID, "slug", post.Slug, "status", post.Status)
	return im.finish(ctx, x, StatusSaved, "", post.PostID, res)
}

func (im *Importer) finish(ctx context.Context, x Record, status, reason, postID string, res *Result) error {
	if utf8.RuneCountInString(reason) > maxReason {
		reason = string([]rune(reason)[:maxReason])
	}
	if err := im.store.Finish(ctx, x.PRNumber, status, reason, postID); err != nil {
		return err
	}
	switch status {
	case StatusSaved:
		res.Saved++
	case StatusExists:
		res.Exists++
	case StatusInvalid:
		res.Invalid++
	case StatusClosed:
		res.Closed++
	}
	if status != StatusSaved {
		slog.Info("[Importer] 초안 처리", "pr", x.PRNumber, "status", status, "reason", reason)
	}
	return nil
}

// fieldText joins field problems as "field: message" in field order, so the reason reads the
// same every time.
func fieldText(fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + ": " + fields[k]
	}
	return strings.Join(parts, " / ")
}
