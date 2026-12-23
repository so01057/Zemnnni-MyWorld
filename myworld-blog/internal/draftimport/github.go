package draftimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GitHubAPI is the only host the importer calls. Tests point the client at a fake server; the
// service never reads the host from its settings.
const GitHubAPI = "https://api.github.com"

const (
	requestTimeout = 15 * time.Second
	maxBodyBytes   = 8 << 20
	userAgent      = "myworld-blog-draft-import"
)

var (
	errBudget   = errors.New("이번 차례에 부를 수 있는 GitHub 요청 수를 다 썼다")
	errNotFound = errors.New("GitHub 404")
)

// rateLimited means GitHub said to stop (403 with no requests left, or 429) until Until.
type rateLimited struct{ Until time.Time }

func (e *rateLimited) Error() string {
	return "GitHub 요청 한도에 걸렸다. " + e.Until.UTC().Format(time.RFC3339) + "까지 쉰다"
}

// client reads the public REST API without a token: the repository is public, and the
// unauthenticated limit is 60 requests an hour, so each run spends at most budget of them.
type client struct {
	base   string
	http   *http.Client
	budget int
	calls  int
	now    func() time.Time
}

type ghComment struct {
	ID                int64     `json:"id"`
	Body              string    `json:"body"`
	AuthorAssociation string    `json:"author_association"`
	IssueURL          string    `json:"issue_url"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type ghPull struct {
	State    string     `json:"state"`
	MergedAt *time.Time `json:"merged_at"`
}

var nextLink = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// get reads one JSON response into v and returns the next page's URL from the Link header.
// A next URL outside base is ignored, so the client never leaves the GitHub host.
func (c *client) get(ctx context.Context, url string, v any) (string, error) {
	if !strings.HasPrefix(url, c.base+"/") {
		return "", fmt.Errorf("GitHub 밖 주소는 부르지 않는다: %s", url)
	}
	if c.calls >= c.budget {
		return "", errBudget
	}
	c.calls++
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if limit := c.rateLimit(resp); limit != nil {
		return "", limit
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", errNotFound
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("GitHub %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return "", err
	}
	if len(b) > maxBodyBytes {
		return "", fmt.Errorf("GitHub 응답이 %d바이트를 넘는다", maxBodyBytes)
	}
	if err := json.Unmarshal(b, v); err != nil {
		return "", fmt.Errorf("GitHub 응답을 읽지 못했다: %w", err)
	}
	next := ""
	if m := nextLink.FindStringSubmatch(resp.Header.Get("Link")); m != nil && strings.HasPrefix(m[1], c.base+"/") {
		next = m[1]
	}
	return next, nil
}

// rateLimit reads 403 and 429 answers. With no reset time it waits an hour.
func (c *client) rateLimit(resp *http.Response) *rateLimited {
	if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusForbidden {
		return nil
	}
	retryAfter := resp.Header.Get("Retry-After")
	if resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") != "0" && retryAfter == "" {
		return nil
	}
	now := c.now()
	if s, err := strconv.Atoi(retryAfter); err == nil && s > 0 {
		return &rateLimited{Until: now.Add(time.Duration(s) * time.Second)}
	}
	if s, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && s > 0 {
		if until := time.Unix(s, 0); until.After(now) {
			return &rateLimited{Until: until}
		}
		return &rateLimited{Until: now.Add(time.Minute)}
	}
	return &rateLimited{Until: now.Add(time.Hour)}
}
