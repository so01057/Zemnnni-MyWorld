package holiday

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/reminder"
)

// Item is one special day from the API.
type Item struct {
	Locdate   string
	DateName  string
	IsHoliday string
}

// Client calls the KASI special-day API on data.go.kr.
type Client struct {
	base string
	key  string
	http *http.Client
}

// NewClient builds a client. key must be the "Decoding" service key: the encoded key would be
// encoded again here and fail authentication.
func NewClient(base, key string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), key: key, http: &http.Client{Timeout: 30 * time.Second}}
}

// Enabled reports whether a key is set.
func (c *Client) Enabled() bool { return c != nil && c.key != "" }

// Fetch returns one operation's items for a year. Errors are logged and give an empty list,
// so one failing source never stops the others.
func (c *Client) Fetch(ctx context.Context, src Source, year int) []Item {
	if !c.Enabled() {
		slog.WarnContext(ctx, "[SpecialDayApiClient] DATA_GO_KR_API_KEY 미설정 - 동기화 생략")
		return nil
	}
	q := url.Values{}
	/* The parameter name is case sensitive: ServiceKey (guide v1.4). */
	q.Set("ServiceKey", c.key)
	q.Set("pageNo", "1")
	q.Set("numOfRows", "200")
	q.Set("solYear", strconv.Itoa(year))
	q.Set("_type", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/"+src.Operation+"?"+q.Encode(), nil)
	if err != nil {
		return nil
	}
	resp, err := c.http.Do(req)
	if err != nil {
		slog.ErrorContext(ctx, "[SpecialDayApiClient] 특일 정보 조회 실패", "operation", src.Operation, "year", year, "message", err.Error())
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		slog.ErrorContext(ctx, "[SpecialDayApiClient] 특일 정보 조회 실패", "operation", src.Operation, "year", year, "status", resp.StatusCode)
		return nil
	}
	items, err := ParseItems(body)
	if err != nil {
		slog.WarnContext(ctx, "[SpecialDayApiClient] 특일 정보 응답 오류", "operation", src.Operation, "message", err.Error())
		return nil
	}
	return items
}

// ParseItems reads the JSON response. items.item is an array, a single object when there is
// one result, or "" when there are none: a data.go.kr habit. locdate comes as a number.
func ParseItems(body []byte) ([]Item, error) {
	var root struct {
		Response struct {
			Header struct {
				ResultCode string `json:"resultCode"`
				ResultMsg  string `json:"resultMsg"`
			} `json:"header"`
			Body struct {
				Items json.RawMessage `json:"items"`
			} `json:"body"`
		} `json:"response"`
	}
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, err
	}
	if root.Response.Header.ResultCode != "00" {
		return nil, fmt.Errorf("resultCode %q: %s", root.Response.Header.ResultCode, root.Response.Header.ResultMsg)
	}
	var items struct {
		Item json.RawMessage `json:"item"`
	}
	if err := json.Unmarshal(root.Response.Body.Items, &items); err != nil {
		return []Item{}, nil
	}
	raw := bytes.TrimSpace(items.Item)
	var list []map[string]any
	switch {
	case len(raw) == 0 || raw[0] == 'n':
		return []Item{}, nil
	case raw[0] == '[':
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
	case raw[0] == '{':
		var one map[string]any
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, err
		}
		list = append(list, one)
	default:
		return []Item{}, nil
	}
	out := []Item{}
	for _, m := range list {
		holiday := text(m["isHoliday"])
		if holiday == "" {
			holiday = "N"
		}
		out = append(out, Item{Locdate: text(m["locdate"]), DateName: text(m["dateName"]), IsHoliday: holiday})
	}
	return out, nil
}

/* JsonNode.asText for strings and numbers. */
func text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// Reconciler moves legacy recurring events when holidays change (event.Service).
type Reconciler interface {
	ReconcileHolidayChanges(ctx context.Context, changed []time.Time) (int, error)
}

// Syncer stores the API data and reacts to changed days off.
type Syncer struct {
	repo       *Repository
	client     *Client
	reconciler Reconciler
	now        func() time.Time
}

func NewSyncer(repo *Repository, client *Client, reconciler Reconciler) *Syncer {
	return &Syncer{repo: repo, client: client, reconciler: reconciler, now: time.Now}
}

// SyncYear upserts one year of every source.
func (s *Syncer) SyncYear(ctx context.Context, year int) {
	for _, src := range Sources {
		items := s.client.Fetch(ctx, src, year)
		slog.InfoContext(ctx, "[HolidaySyncService] 특일 정보 조회 완료", "sourceType", src.Type, "year", year, "count", len(items))
		for _, it := range items {
			date, err := time.ParseInLocation("20060102", it.Locdate, time.UTC)
			if len(it.Locdate) != 8 || err != nil || strings.TrimSpace(it.DateName) == "" {
				continue
			}
			isHoliday := "N"
			if it.IsHoliday == "Y" {
				isHoliday = "Y"
			}
			if err := s.repo.Upsert(ctx, src.Type, date, it.DateName, isHoliday); err != nil {
				/* One bad row must not stop the rest. */
				slog.ErrorContext(ctx, "[HolidaySyncService] 특일 정보 저장 실패", "sourceType", src.Type, "locdate", it.Locdate, "name", it.DateName, "error", err.Error())
			}
		}
	}
}

// SyncCurrentAndNext syncs this year and next (so next year's days show in December), then
// moves legacy avoid-holiday events around days whose day-off status changed.
func (s *Syncer) SyncCurrentAndNext(ctx context.Context) {
	if !s.client.Enabled() {
		slog.WarnContext(ctx, "[SpecialDayApiClient] DATA_GO_KR_API_KEY 미설정 - 동기화 생략")
		return
	}
	year := s.now().In(reminder.KST).Year()
	from, to := jtime.Day(year, 1, 1), jtime.Day(year+1, 12, 31)
	before, err := s.repo.HolidayDates(ctx, from, to)
	if err != nil {
		slog.ErrorContext(ctx, "[HolidaySyncScheduler] 특일 정보 동기화 실패", "error", err.Error())
		return
	}
	s.SyncYear(ctx, year)
	s.SyncYear(ctx, year+1)
	slog.InfoContext(ctx, "[HolidaySyncScheduler] 특일 정보 동기화 완료", "years", []int{year, year + 1})
	after, err := s.repo.HolidayDates(ctx, from, to)
	if err != nil {
		slog.ErrorContext(ctx, "[HolidaySyncScheduler] 특일 정보 동기화 실패", "error", err.Error())
		return
	}
	changed := Changed(before, after)
	if len(changed) == 0 {
		return
	}
	slog.InfoContext(ctx, "[HolidaySyncScheduler] 공휴일 변경 감지", "count", len(changed))
	n, err := s.reconciler.ReconcileHolidayChanges(ctx, changed)
	if err != nil {
		slog.ErrorContext(ctx, "[HolidaySyncScheduler] 반복 일정 재조정 실패", "error", err.Error())
		return
	}
	if n > 0 {
		slog.InfoContext(ctx, "[HolidaySyncScheduler] 공휴일 변경으로 반복 일정 재조정 완료", "count", n)
	}
}

// Changed is the symmetric difference of two date sets, in order.
func Changed(before, after map[time.Time]bool) []time.Time {
	var out []time.Time
	for d := range before {
		if !after[d] {
			out = append(out, d)
		}
	}
	for d := range after {
		if !before[d] {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// Run syncs once at startup, then at the top of every hour, until ctx ends.
func (s *Syncer) Run(ctx context.Context) {
	s.SyncCurrentAndNext(ctx)
	for {
		now := s.now()
		next := now.Truncate(time.Hour).Add(time.Hour)
		select {
		case <-ctx.Done():
			return
		case <-time.After(next.Sub(now)):
		}
		s.SyncCurrentAndNext(ctx)
	}
}
