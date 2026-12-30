package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
)

type fakeLimiter struct {
	over refusal
	err  error
}

func (f fakeLimiter) Take(context.Context, string) (refusal, error) { return f.over, f.err }

func post(t *testing.T, fs *fakeStore, limit sendLimiter, userID, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewHandler(NewService(fs, &fakeAnnouncer{}, testKeep), limit).Routes(r)
	req := httptest.NewRequest(http.MethodPost, "/send", strings.NewReader(body))
	if userID != "" {
		req.Header.Set(authheader.HeaderUserID, userID)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestSendStoresForTheCallerInTheSystemRoom(t *testing.T) {
	fs := &fakeStore{}
	rec := post(t, fs, fakeLimiter{}, "u", `{"title":"제목","body":"한 줄\n두 줄","dedupeKey":"k"}`)
	var out struct {
		Data Sent `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusCreated || !isID(out.Data.ID) {
		t.Fatalf("send = %d %s", rec.Code, rec.Body)
	}
	e := fs.inserted
	if e.UserID != "u" || e.Service != "system" || e.Type != "api.message" || e.Level != "info" || e.Path != "" ||
		e.Title != "제목" || e.Body != "한 줄\n두 줄" || e.DedupeKey != "api:k" || time.Since(e.OccurredAt) > time.Minute {
		t.Fatalf("stored = %+v", e)
	}

	/* Left out, null and empty are the same: a fresh key every time, level info. */
	keys := map[string]bool{}
	for _, body := range []string{`{"title":"제목"}`, `{"title":"제목","dedupeKey":null,"level":null}`, `{"title":"제목","dedupeKey":"","level":""}`} {
		if rec := post(t, fs, fakeLimiter{}, "u", body); rec.Code != http.StatusCreated {
			t.Fatalf("%s = %d %s", body, rec.Code, rec.Body)
		}
		if !strings.HasPrefix(fs.inserted.DedupeKey, "api:") || fs.inserted.Level != "info" {
			t.Fatalf("stored = %+v", fs.inserted)
		}
		keys[fs.inserted.DedupeKey] = true
	}
	if len(keys) != 3 {
		t.Fatalf("requests without a key shared one: %v", keys)
	}
}

func TestSendRepeatAnswersTheEarlierID(t *testing.T) {
	fs := &fakeStore{notStored: true, earlierID: "EARLIER"}
	if rec := post(t, fs, fakeLimiter{}, "u", `{"title":"제목","dedupeKey":"k"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":"EARLIER"`) {
		t.Fatalf("repeat = %d %s", rec.Code, rec.Body)
	}
}

func TestSendKeepsOnlyTheNewest(t *testing.T) {
	const body = `{"title":"제목","dedupeKey":"k"}`
	fs := &fakeStore{}
	if rec := post(t, fs, fakeLimiter{}, "u", body); rec.Code != http.StatusCreated || len(fs.trims) != 1 || fs.trims[0] != "u system api.message 7" {
		t.Fatalf("send = %d, trims %v", rec.Code, fs.trims)
	}
	/* A repeat added nothing, so there is nothing to remove. */
	fs = &fakeStore{notStored: true, earlierID: "EARLIER"}
	if post(t, fs, fakeLimiter{}, "u", body); len(fs.trims) != 0 {
		t.Fatalf("a repeat trimmed: %v", fs.trims)
	}
	/* The notification is stored: a failed removal is logged and does not fail the request. */
	logs := captureLogs(t)
	if rec := post(t, &fakeStore{trimErr: errors.New("database down")}, fakeLimiter{}, "u", body); rec.Code != http.StatusCreated {
		t.Fatalf("with a failing removal = %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(logs.String(), "옛 알림을 지우지 못함") {
		t.Fatalf("logs = %s", logs)
	}
}

/* The caller goes away the moment the row is stored: the rest still happens. */
func TestAStoredNotificationIsAnnouncedWhenTheCallerLeaves(t *testing.T) {
	logs := captureLogs(t)
	for name, save := range map[string]func(context.Context, *Service) error{
		"send": func(ctx context.Context, s *Service) error {
			return third(s.Send(ctx, "u", SendInput{Title: "제목"}))
		},
		"receive": func(ctx context.Context, s *Service) error { return second(s.Save(ctx, madeUp())) },
	} {
		ctx, leave := context.WithCancel(context.Background())
		out := &fakeAnnouncer{}
		if err := save(ctx, NewService(&fakeStore{onInsert: leave}, out, testKeep)); err != nil || len(out.signals) != 1 {
			t.Errorf("%s: %v, signals %+v", name, err, out.signals)
		}
	}
	if logs.Len() != 0 {
		t.Errorf("logs = %s", logs)
	}
}

func third[A, B any](_ A, _ B, err error) error { return err }

func TestSendRefusesBadBodies(t *testing.T) {
	long := func(n int) string { return strings.Repeat("가", n) }
	for name, c := range map[string]struct{ body, field string }{
		"no title":          {`{}`, "title"},
		"blank title":       {`{"title":"  "}`, "title"},
		"long title":        {`{"title":"` + long(notifyevent.MaxTitle+1) + `"}`, "title"},
		"control in title":  {`{"title":"a\nb"}`, "title"},
		"bidi in title":     {`{"title":"a\u202eb"}`, "title"},
		"title is a number": {`{"title":1}`, "title"},
		"long body":         {`{"title":"a","body":"` + long(notifyevent.MaxBody+1) + `"}`, "body"},
		"NUL in body":       {`{"title":"a","body":"a\u0000"}`, "body"},
		"level":             {`{"title":"a","level":"loud"}`, "level"},
		"blank key":         {`{"title":"a","dedupeKey":" "}`, "dedupeKey"},
		"long key":          {`{"title":"a","dedupeKey":"` + long(MaxSentKey+1) + `"}`, "dedupeKey"},
		"control in key":    {`{"title":"a","dedupeKey":"a\tb"}`, "dedupeKey"},
		"path":              {`{"title":"a","path":"/x"}`, "path"},
		"userId":            {`{"title":"a","userId":"other"}`, "userId"},
		"other case":        {`{"Title":"a"}`, "Title"},
		"not JSON":          {`title=a`, ""},
		"two values":        {`{"title":"a"}{"title":"b"}`, ""},
		"array":             {`[]`, ""},
		"empty":             {``, ""},
		"broken UTF-8":      {"{\"title\":\"a\xff\"}", ""},
	} {
		fs := &fakeStore{}
		rec := post(t, fs, fakeLimiter{}, "u", c.body)
		var p struct {
			Code   string            `json:"code"`
			Errors map[string]string `json:"errors"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != http.StatusBadRequest || p.Code != "COMMON400" {
			t.Errorf("%s = %d %s, want 400", name, rec.Code, rec.Body)
		}
		if (c.field == "") != (len(p.Errors) == 0) || (c.field != "" && p.Errors[c.field] == "") {
			t.Errorf("%s: errors = %v, want %q named", name, p.Errors, c.field)
		}
		if fs.calls != 0 {
			t.Errorf("%s reached the store", name)
		}
	}
	/* The longest values the contract allows pass, and so does a body of exactly 16KB. */
	ok := `{"title":"` + long(notifyevent.MaxTitle) + `","body":"` + long(notifyevent.MaxBody) + `","dedupeKey":"` + long(MaxSentKey) + `"}`
	ok += strings.Repeat(" ", maxSendBody-len(ok))
	if rec := post(t, &fakeStore{}, fakeLimiter{}, "u", ok); rec.Code != http.StatusCreated {
		t.Errorf("the longest values = %d %s", rec.Code, rec.Body)
	}
	if rec := post(t, &fakeStore{}, fakeLimiter{}, "u", ok+" "); rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "COMMON413") {
		t.Errorf("over 16KB = %d %s", rec.Code, rec.Body)
	}
}

func TestSendNeedsAUserRoomInTheLimitAndRedis(t *testing.T) {
	fs := &fakeStore{}
	if rec := post(t, fs, fakeLimiter{}, "", `{"title":"a"}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("no user = %d", rec.Code)
	}
	rec := post(t, fs, fakeLimiter{over: refusal{wait: 1200 * time.Millisecond}}, "u", `{"title":"a"}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "2" || !strings.Contains(rec.Body.String(), "COMMON429") {
		t.Errorf("over the limit = %d, Retry-After %q, %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body)
	}
	rec = post(t, fs, fakeLimiter{over: refusal{wait: 90 * time.Minute, daily: true}}, "u", `{"title":"a"}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "5400" || !strings.Contains(rec.Body.String(), "NOTIFY001") {
		t.Errorf("over the daily limit = %d, Retry-After %q, %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body)
	}
	captureLogs(t)
	if rec := post(t, fs, fakeLimiter{err: errors.New("redis down")}, "u", `{"title":"a"}`); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "COMMON503") {
		t.Errorf("without Redis = %d %s", rec.Code, rec.Body)
	}
	if fs.calls != 0 {
		t.Errorf("a refused request reached the store")
	}
}

/* Every way a send can end, with a title and a body that must not show up in any log line. */
func TestSendNeverLogsTitleOrBody(t *testing.T) {
	logs := captureLogs(t)
	const body = `{"title":"비밀제목","body":"비밀본문","dedupeKey":"k"}`
	post(t, &fakeStore{}, fakeLimiter{}, "u", body)
	post(t, &fakeStore{notStored: true, earlierID: "E"}, fakeLimiter{}, "u", body)
	post(t, &fakeStore{notStored: true}, fakeLimiter{}, "u", body)
	post(t, &fakeStore{insertErr: errors.New("database down")}, fakeLimiter{}, "u", body)
	post(t, &fakeStore{}, fakeLimiter{err: errors.New("redis down")}, "u", body)
	post(t, &fakeStore{}, fakeLimiter{}, "u", strings.Replace(body, `"k"`, `"k","level":"비밀"`, 1))
	if logs.Len() == 0 {
		t.Fatal("the failures logged nothing, so this test proves nothing")
	}
	if strings.Contains(logs.String(), "비밀") {
		t.Fatalf("content in the logs: %s", logs)
	}
}

/* limiterPods is the limiter of two instances that share one Redis. */
func limiterPods(t *testing.T, mr *miniredis.Miniredis, daily int, now func() time.Time) []sendLimiter {
	t.Helper()
	var pods []sendLimiter
	for range 2 {
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = rdb.Close() })
		l := NewRedisSendLimiter(rdb, daily).(redisSendLimiter)
		l.now = now
		pods = append(pods, l)
	}
	return pods
}

func TestRedisSendLimiterDailyLimit(t *testing.T) {
	const daily = 1000
	mr := miniredis.RunT(t)
	/* 09:00 in Korea, and midnight there is 15:00 UTC. */
	now := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	pods := limiterPods(t, mr, daily, func() time.Time { return now })
	pass := func(d time.Duration) {
		now = now.Add(d)
		mr.FastForward(d)
	}
	take := func(pod int, user string) refusal {
		t.Helper()
		over, err := pods[pod].Take(context.Background(), user)
		if err != nil {
			t.Fatal(err)
		}
		return over
	}
	for i := range daily {
		if i > 0 && i%SendLimit == 0 {
			/* One more in the same minute is refused by the minute and does not count in the day. */
			if over := take(0, "u"); over.wait == 0 || over.daily {
				t.Fatalf("past the minute's limit = %+v", over)
			}
			pass(SendWindow)
		}
		if over := take(i%2, "u"); over != (refusal{}) {
			t.Fatalf("request %d was refused: %+v", i+1, over)
		}
	}
	pass(SendWindow)
	midnight := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	for pod := range pods {
		if over := take(pod, "u"); !over.daily || over.wait != midnight.Sub(now) {
			t.Fatalf("over the daily limit on pod %d = %+v, want until midnight", pod, over)
		}
	}
	if over := take(0, "other"); over != (refusal{}) {
		t.Fatalf("another user was refused: %+v", over)
	}
	pass(midnight.Sub(now) - time.Second)
	if over := take(0, "u"); !over.daily || over.wait != time.Second {
		t.Fatalf("a second before midnight = %+v", over)
	}
	pass(time.Second)
	for pod := range pods {
		if over := take(pod, "u"); over != (refusal{}) {
			t.Fatalf("the next day was refused on pod %d: %+v", pod, over)
		}
	}
	/* Every key ends by itself. */
	pass(26 * time.Hour)
	if keys := mr.Keys(); len(keys) != 0 {
		t.Fatalf("keys left: %v", keys)
	}
}

func TestRedisSendLimiterCountsOverAllInstances(t *testing.T) {
	mr := miniredis.RunT(t)
	pods := limiterPods(t, mr, 1000, time.Now)
	ctx := context.Background()
	take := func(pod int, user string) time.Duration {
		t.Helper()
		over, err := pods[pod].Take(ctx, user)
		if err != nil || over.daily {
			t.Fatal(over, err)
		}
		return over.wait
	}
	for i := range SendLimit {
		if wait := take(i%2, "u"); wait != 0 {
			t.Fatalf("request %d was refused: %s", i+1, wait)
		}
	}
	mr.FastForward(20 * time.Second)
	for pod := range pods {
		if wait := take(pod, "u"); wait != 40*time.Second {
			t.Fatalf("over the limit on pod %d = %s, want the 40s left", pod, wait)
		}
	}
	if wait := take(0, "other"); wait != 0 {
		t.Fatalf("another user was refused: %s", wait)
	}
	mr.FastForward(40 * time.Second)
	if wait := take(0, "u"); wait != 0 {
		t.Fatalf("the next window was refused: %s", wait)
	}
}

/* Redis takes the connection and never answers: an error within the limit, not a hanging request. */
func TestRedisSendLimiterGivesUpOnASilentRedis(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	rdb := redis.NewClient(&redis.Options{Addr: ln.Addr().String()})
	defer func() { _ = rdb.Close() }()
	start := time.Now()
	if _, err := NewRedisSendLimiter(rdb, 1000).Take(context.Background(), "u"); err == nil {
		t.Fatal("a silent Redis must be an error")
	}
	if took := time.Since(start); took > sendRedisTimeout+sendRedisIO+time.Second {
		t.Fatalf("gave up after %s", took)
	}
}
