package places

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* Made-up keys and results: no real store, and the fake server stands in for Naver. */
const (
	testID     = "test-client-id"
	testSecret = "test-client-secret"
)

const fakeAnswer = `{"lastBuildDate":"x","total":3,"start":1,"display":3,"items":[
{"title":"지어낸 <b>식당</b> &amp; 바","link":"https://example.com/shop","category":"한식&gt;국수","description":"","telephone":"",
 "address":"지어낸시 지어낸동 1","roadAddress":"지어낸시 지어낸로 2","mapx":"1270000000","mapy":"375000000"},
{"title":"<b></b>","link":"","category":"","address":"","roadAddress":"","mapx":"","mapy":""},
{"title":"링크가 이상한 곳","link":"javascript:alert(1)","category":"","address":"줄\n바꿈","roadAddress":"","mapx":"동쪽","mapy":"1"}]}`

type fakeNaver struct {
	srv   *httptest.Server
	got   []*http.Request
	reply func(w http.ResponseWriter)
}

func newFake(t *testing.T) *fakeNaver {
	f := &fakeNaver{reply: func(w http.ResponseWriter) { _, _ = w.Write([]byte(fakeAnswer)) }}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.got = append(f.got, r)
		f.reply(w)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func code(t *testing.T, err error) string {
	t.Helper()
	var re *response.Error
	if !errors.As(err, &re) {
		t.Fatalf("err = %v, want a response error", err)
	}
	return re.Code
}

func TestSearchCallsNaverAndCleansTheResults(t *testing.T) {
	f := newFake(t)
	s := New(Config{BaseURL: f.srv.URL + "/", ClientID: testID, ClientSecret: testSecret})
	got, err := s.Search(context.Background(), "user-1", " 지어낸 식당 ")
	if err != nil {
		t.Fatal(err)
	}
	r := f.got[0]
	if r.URL.Path != "/v1/search/local.json" || r.URL.Query().Get("query") != "지어낸 식당" || r.URL.Query().Get("display") != "5" ||
		r.Header.Get("X-Naver-Client-Id") != testID || r.Header.Get("X-Naver-Client-Secret") != testSecret {
		t.Fatalf("request = %s %v", r.URL, r.Header)
	}
	want := []blocks.Place{
		{Name: "지어낸 식당 & 바", Category: "한식>국수", Address: "지어낸시 지어낸동 1", RoadAddress: "지어낸시 지어낸로 2",
			Mapx: "1270000000", Mapy: "375000000", Link: "https://example.com/shop"},
		{Name: "링크가 이상한 곳", Address: "줄 바꿈"},
	}
	if len(got) != len(want) {
		t.Fatalf("places = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("place %d = %+v, want %+v", i, got[i], want[i])
		}
		if _, bad := got[i].Clean(); len(bad) > 0 {
			t.Fatalf("a result must be a valid place as it is: %q", bad)
		}
	}
}

func TestSearchRefusals(t *testing.T) {
	f := newFake(t)
	ctx := context.Background()
	if _, err := New(Config{BaseURL: f.srv.URL, ClientID: testID}).Search(ctx, "u", "식당"); code(t, err) != "REVIEW030" {
		t.Fatal("no keys must answer 503 REVIEW030")
	}
	s := New(Config{BaseURL: f.srv.URL, ClientID: testID, ClientSecret: testSecret})
	for _, q := range []string{"", "  ", strings.Repeat("가", MaxQuery+1), "a\nb"} {
		if _, err := s.Search(ctx, "u", q); code(t, err) != "COMMON400" {
			t.Fatalf("query %q must be 400", q)
		}
	}
	if len(f.got) != 0 {
		t.Fatal("a refused search must not call Naver")
	}
	f.reply = func(w http.ResponseWriter) { w.WriteHeader(http.StatusUnauthorized) }
	if _, err := s.Search(ctx, "u", "식당"); code(t, err) != "REVIEW031" {
		t.Fatal("a Naver error must answer 502 REVIEW031")
	}
	f.reply = func(w http.ResponseWriter) { _, _ = w.Write([]byte("<html>")) }
	if _, err := s.Search(ctx, "u", "식당"); code(t, err) != "REVIEW031" {
		t.Fatal("an unreadable answer must answer 502 REVIEW031")
	}
	f.reply = func(w http.ResponseWriter) { time.Sleep(300 * time.Millisecond) }
	s.client.Timeout = 50 * time.Millisecond
	if _, err := s.Search(ctx, "u", "식당"); code(t, err) != "REVIEW031" {
		t.Fatal("a timeout must answer 502 REVIEW031")
	}
}

func TestSearchIsLimitedPerMemberAndMinute(t *testing.T) {
	f := newFake(t)
	s := New(Config{BaseURL: f.srv.URL, ClientID: testID, ClientSecret: testSecret})
	at := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	ctx := context.Background()
	for i := 0; i < PerMinute; i++ {
		if _, err := s.Search(ctx, "u", "식당"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Search(ctx, "u", "식당"); code(t, err) != "REVIEW032" {
		t.Fatal("the eleventh search in a minute must answer 429 REVIEW032")
	}
	if _, err := s.Search(ctx, "other", "식당"); err != nil {
		t.Fatal("another member has their own limit")
	}
	at = at.Add(time.Minute + time.Second)
	if _, err := s.Search(ctx, "u", "식당"); err != nil {
		t.Fatal("a minute later the member may search again")
	}
	if len(s.calls) != 1 {
		t.Fatalf("members with nothing left in the window are forgotten: %v", s.calls)
	}
}

func TestHandlerNeedsAMember(t *testing.T) {
	f := newFake(t)
	h := NewHandler(New(Config{BaseURL: f.srv.URL, ClientID: testID, ClientSecret: testSecret}), members{"user-member": true})
	for _, c := range []struct {
		id   string
		want int
	}{{"", http.StatusUnauthorized}, {"user-outsider", http.StatusForbidden}, {"user-member", http.StatusOK}} {
		req := httptest.NewRequest(http.MethodGet, "/places?query=%EC%8B%9D%EB%8B%B9", nil)
		if c.id != "" {
			req.Header.Set(authheader.HeaderUserID, c.id)
			req.Header.Set(authheader.HeaderUserRole, "USER")
		}
		rec := httptest.NewRecorder()
		r := chi.NewRouter()
		h.Routes(r)
		authheader.Optional(r).ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Fatalf("%q = %d, want %d: %s", c.id, rec.Code, c.want, rec.Body)
		}
	}
}

type members map[string]bool

func (m members) IsMember(_ context.Context, id string) (bool, error) { return m[id], nil }
