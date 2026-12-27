// Package places looks a store up on the NAVER API HUB local search for the review form: the
// owner types the store's name, picks one of the results, and the review keeps it as its place
// (address and map coordinates). The local search knows no addresses, so an address is looked up
// on the Naver Maps geocoding with keys of its own (address.go). The service calls Naver itself so
// the keys stay on the server. With no keys a search answers 503 and nothing else of the review
// changes, the other search included.
package places

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

// Bounds of a search.
const (
	MaxQuery = 50
	Display  = 5
	// PerMinute is how many searches one member may make in a minute, by name and by address together.
	PerMinute = 10
	timeout   = 5 * time.Second
	maxBody   = 1 << 20
	maxError  = 64 << 10
	path      = "/search/v1/local"
)

// Errors of the search, after the desktop app's REVIEW029.
var (
	ErrNoKeys = &response.Error{Status: http.StatusServiceUnavailable, Code: "REVIEW030",
		Detail: "가게 검색을 쓸 수 없습니다. 가게 정보는 직접 넣어 주세요."}
	ErrNaver = &response.Error{Status: http.StatusBadGateway, Code: "REVIEW031",
		Detail: "가게 검색이 답하지 않았습니다. 잠시 뒤 다시 시도해 주세요."}
	ErrTooMany = &response.Error{Status: http.StatusTooManyRequests, Code: "REVIEW032",
		Detail: "검색을 너무 자주 했습니다. 1분 뒤 다시 시도해 주세요."}
)

// Config is a Naver API's address and the keys of its application (Client ID and Client Secret).
// The keys are secrets: no defaults, read only from the environment, never logged.
type Config struct {
	BaseURL      string
	ClientID     string
	ClientSecret string
}

func (c Config) trimmed() Config {
	return Config{BaseURL: strings.TrimRight(strings.TrimSpace(c.BaseURL), "/"),
		ClientID: strings.TrimSpace(c.ClientID), ClientSecret: strings.TrimSpace(c.ClientSecret)}
}

func (c Config) ready() bool { return c.ClientID != "" && c.ClientSecret != "" }

// Service searches with a per-member limit. search is the local search, maps the geocoding.
type Service struct {
	search Config
	maps   Config
	client *http.Client
	now    func() time.Time
	mu     sync.Mutex
	calls  map[string][]time.Time
}

// New builds the searches. The base URLs are https://naverapihub.apigw.ntruss.com for search and
// https://maps.apigw.ntruss.com for maps, or fake servers in tests. Each works without the other's keys.
func New(search, maps Config) *Service {
	return &Service{search: search.trimmed(), maps: maps.trimmed(),
		client: newClient(), now: time.Now, calls: map[string][]time.Time{}}
}

/* newClient is the client of both searches. It follows no redirects: a 3xx is an answer that was not 200. */
func newClient() *http.Client {
	return &http.Client{Timeout: timeout, Transport: withoutLocation{http.DefaultTransport},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

/* withoutLocation drops the Location of an answer. */
type withoutLocation struct{ next http.RoundTripper }

func (t withoutLocation) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.next.RoundTrip(req)
	if res != nil {
		res.Header.Del("Location")
	}
	return res, err
}

/*
Search looks query up for the member user: the query is 1 to MaxQuery characters on one line
(400), the keys must be set (503 REVIEW030), the member may search PerMinute times a minute (429
REVIEW032), and Naver must answer (502 REVIEW031). Only a search Naver answered counts toward
the limit: a refused query or a failed call does not. It returns at most Display places, each
cleaned so it fits a review's place as it is.
*/
func (s *Service) Search(ctx context.Context, user, query string) ([]blocks.Place, error) {
	query, ok := oneLine(query, MaxQuery)
	if !ok {
		return nil, badQuery(fmt.Sprintf("가게 이름을 한 줄로 1자부터 %d자까지 넣어 주세요.", MaxQuery))
	}
	if !s.search.ready() {
		return nil, ErrNoKeys
	}
	at, ok := s.allow(user)
	if !ok {
		return nil, ErrTooMany
	}
	var body struct {
		Items []item `json:"items"`
	}
	if err := s.call(ctx, s.search, path, url.Values{"query": {query}, "display": {strconv.Itoa(Display)}}, &body); err != nil {
		s.release(user, at)
		logFailure(ctx, "[places] 네이버 지역 검색 실패", err)
		return nil, ErrNaver
	}
	out := []blocks.Place{}
	for _, it := range body.Items {
		if p, ok := it.place(); ok {
			out = append(out, p)
		}
		if len(out) == Display {
			break
		}
	}
	return out, nil
}

/* oneLine trims query and says whether it is 1 to most characters without a line break or another control character. */
func oneLine(query string, most int) (string, bool) {
	query = strings.TrimSpace(query)
	n := utf8.RuneCountInString(query)
	return query, n > 0 && n <= most && strings.IndexFunc(query, unicode.IsControl) < 0
}

func badQuery(why string) error {
	return &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.",
		Fields: map[string]string{"query": why}}
}

/* logFailure keeps only the status and error code of an answer that was not 200, or why there was no answer to read. */
func logFailure(ctx context.Context, msg string, err error) {
	var he *hubError
	if errors.As(err, &he) {
		slog.WarnContext(ctx, msg, "status", he.status, "errorCode", he.code)
		return
	}
	slog.WarnContext(ctx, msg, "err", err)
}

/*
allow counts one search of user in the last minute and gives back its time, or says no when
there were PerMinute already. Users with none left in the window are forgotten. The search is
counted before Naver answers so that searches at the same moment cannot pass the limit together;
release takes it back when the call fails.
*/
func (s *Service) allow(user string) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	since := now.Add(-time.Minute)
	for u, ts := range s.calls {
		kept := ts[:0]
		for _, t := range ts {
			if t.After(since) {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(s.calls, u)
		} else {
			s.calls[u] = kept
		}
	}
	if len(s.calls[user]) >= PerMinute {
		return time.Time{}, false
	}
	s.calls[user] = append(s.calls[user], now)
	return now, true
}

/* release takes back the search of user counted at at, so a failed call leaves the limit as it was. */
func (s *Service) release(user string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := s.calls[user]
	for i, t := range ts {
		if t.Equal(at) {
			ts = append(ts[:i], ts[i+1:]...)
			break
		}
	}
	if len(ts) == 0 {
		delete(s.calls, user)
	} else {
		s.calls[user] = ts
	}
}

/*
hubError is an answer that was not 200: its HTTP status and the error code in its body, when
there is one. The search API puts it at the top ({"errorCode": "SE02", ...}), the API gateway
under "error" ({"error": {"errorCode": "200", ...}}), the geocoding in "status" ({"status":
"INVALID_REQUEST", ...}). Only these two go to the log, never the messages.
*/
type hubError struct {
	status int
	code   string
}

func (e *hubError) Error() string { return fmt.Sprintf("status %d errorCode %q", e.status, e.code) }

var errorCode = regexp.MustCompile(`^[A-Za-z0-9_-]{1,20}$`)

func readHubError(status int, r io.Reader) *hubError {
	var body struct {
		ErrorCode json.RawMessage `json:"errorCode"`
		Status    json.RawMessage `json:"status"`
		Error     struct {
			ErrorCode json.RawMessage `json:"errorCode"`
		} `json:"error"`
	}
	e := &hubError{status: status}
	if json.NewDecoder(io.LimitReader(r, maxError)).Decode(&body) != nil {
		return e
	}
	for _, raw := range []json.RawMessage{body.ErrorCode, body.Error.ErrorCode, body.Status} {
		c := strings.Trim(strings.TrimSpace(string(raw)), `"`)
		if errorCode.MatchString(c) {
			e.code = c
			return e
		}
	}
	return e
}

/*
item is one result of the local search. title has <b> around the matched words. mapx and mapy
are WGS84 longitude and latitude as text; the old developer center API gave them as whole
numbers (degrees times 10^7), and blocks.Place.Clean takes both shapes.
*/
type item struct {
	Title       string `json:"title"`
	Link        string `json:"link"`
	Category    string `json:"category"`
	Address     string `json:"address"`
	RoadAddress string `json:"roadAddress"`
	Mapx        string `json:"mapx"`
	Mapy        string `json:"mapy"`
}

/* call asks one Naver API with its keys and reads the JSON of a 200 answer into out. */
func (s *Service) call(ctx context.Context, cfg Config, path string, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.BaseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return withoutURL(err)
	}
	req.Header.Set("X-NCP-APIGW-API-KEY-ID", cfg.ClientID)
	req.Header.Set("X-NCP-APIGW-API-KEY", cfg.ClientSecret)
	req.Header.Set("Accept", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return withoutURL(err)
	}
	defer func(b io.Closer) {
		if err := b.Close(); err != nil {
			slog.Warn("[places] close", "err", err)
		}
	}(res.Body)
	if res.StatusCode != http.StatusOK {
		return readHubError(res.StatusCode, res.Body)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(out); err != nil {
		return fmt.Errorf("답을 읽지 못함: %w", err)
	}
	return nil
}

/* withoutURL drops the request URL from err: it holds what the owner typed, and the log keeps only why the call failed. */
func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

var tags = regexp.MustCompile(`<[^>]*>`)

/*
place turns a result into a place that passes blocks.Place.Clean: tags out of the name, entities
decoded, control characters made spaces, every text cut to its bound, a link kept only when it
is an http(s) address and coordinates only when they are short numbers. A result without a name
is skipped.
*/
func (it item) place() (blocks.Place, bool) {
	p := blocks.Place{
		Name:        text(tags.ReplaceAllString(it.Title, ""), blocks.MaxPlaceName),
		Category:    text(it.Category, blocks.MaxPlaceCategory),
		Address:     text(it.Address, blocks.MaxPlaceAddress),
		RoadAddress: text(it.RoadAddress, blocks.MaxPlaceAddress),
		Mapx:        strings.TrimSpace(it.Mapx),
		Mapy:        strings.TrimSpace(it.Mapy),
		Link:        strings.TrimSpace(it.Link),
	}
	if p.Name == "" {
		return blocks.Place{}, false
	}
	if _, bad := (blocks.Place{Name: p.Name, Link: p.Link}).Clean(); len(bad) > 0 {
		p.Link = ""
	}
	if _, bad := (blocks.Place{Name: p.Name, Mapx: p.Mapx, Mapy: p.Mapy}).Clean(); len(bad) > 0 {
		p.Mapx, p.Mapy = "", ""
	}
	return p, true
}

func text(s string, most int) string { return cut(clean(s), most) }

/* clean decodes entities and leaves one line with single spaces. */
func clean(s string) string {
	s = html.UnescapeString(s)
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func cut(s string, most int) string {
	if utf8.RuneCountInString(s) > most {
		s = strings.TrimSpace(string([]rune(s)[:most]))
	}
	return s
}
