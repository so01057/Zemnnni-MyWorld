package places

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* Made-up addresses in the shape of a real answer: the building's name stands at the end of both addresses. */
const fakeGeocode = `{"status":"OK","meta":{"totalCount":9,"page":1,"count":5},"errorMessage":"","addresses":[
{"roadAddress":"지어낸특별시 가상구 지어낸로 110 가상 &amp; 회관","jibunAddress":"지어낸특별시 가상구 지어낸동 31 가상 &amp; 회관","englishAddress":"x",
 "addressElements":[{"types":["SIDO"],"longName":"지어낸특별시","shortName":"","code":""},{"types":["BUILDING_NAME"],"longName":"가상 &amp; 회관","shortName":"","code":""}],
 "x":"127.12345678901234","y":"37.98765432109876","distance":0.0},
{"roadAddress":"지어낸시 지어낸로 2","jibunAddress":"","addressElements":[{"type":["BUILDING_NAME"],"longName":"가상빌딩"}],"x":"127.1234567","y":"37.5","distance":0.0},
{"roadAddress":"","jibunAddress":" ","addressElements":[],"x":"127.1","y":"37.1","distance":0.0},
{"roadAddress":"지어낸시\n지어낸로 3","jibunAddress":"지어낸시 지어낸동 3","addressElements":[{"types":["BUILDING_NAME"],"longName":""}],"x":"동쪽","y":"37.1","distance":0.0}]}`

func mapService(f *fakeNaver) *Service {
	return New(Config{}, Config{BaseURL: f.srv.URL + "/", ClientID: testID, ClientSecret: testSecret})
}

func answers(body string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) { _, _ = w.Write([]byte(body)) }
}

func TestSearchAddressCallsNaverAndCleansTheResults(t *testing.T) {
	f := newFake(t)
	f.reply = answers(fakeGeocode)
	got, err := mapService(f).SearchAddress(context.Background(), "user-1", " 지어낸로 110 ")
	if err != nil {
		t.Fatal(err)
	}
	r := f.got[0]
	q := r.URL.Query()
	if r.Method != http.MethodGet || r.URL.Path != "/map-geocode/v2/geocode" || q.Get("query") != "지어낸로 110" || q.Get("count") != "5" ||
		len(q) != 2 || r.Header.Get("X-NCP-APIGW-API-KEY-ID") != testID || r.Header.Get("X-NCP-APIGW-API-KEY") != testSecret ||
		r.Header.Get("Accept") != "application/json" {
		t.Fatalf("request = %s %s", r.Method, r.URL)
	}
	want := []Address{
		{Address: "지어낸특별시 가상구 지어낸동 31", RoadAddress: "지어낸특별시 가상구 지어낸로 110", Building: "가상 & 회관",
			Mapx: "127.1234567", Mapy: "37.9876543"},
		{RoadAddress: "지어낸시 지어낸로 2", Building: "가상빌딩", Mapx: "127.1234567", Mapy: "37.5"},
		{Address: "지어낸시 지어낸동 3", RoadAddress: "지어낸시 지어낸로 3"},
	}
	if len(got) != len(want) {
		t.Fatalf("addresses = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("address %d = %+v, want %+v", i, got[i], want[i])
		}
		p := blocks.Place{Name: "지어낸 식당", Address: got[i].Address, RoadAddress: got[i].RoadAddress, Mapx: got[i].Mapx, Mapy: got[i].Mapy}
		if _, bad := p.Clean(); len(bad) > 0 {
			t.Fatalf("a result must fit a place as it is: %q", bad)
		}
	}
}

func TestSearchAddressWithNoMatchIsAnEmptyList(t *testing.T) {
	f := newFake(t)
	s := mapService(f)
	for _, body := range []string{
		`{"status":"OK","meta":{"totalCount":0,"page":1,"count":0},"addresses":[],"errorMessage":""}`,
		/* The count comes from the list alone, whatever meta says. */
		`{"status":"OK","meta":{"totalCount":3,"page":1,"count":3},"addresses":[],"errorMessage":""}`,
	} {
		f.reply = answers(body)
		got, err := s.SearchAddress(context.Background(), "u", "없는로 1")
		if err != nil {
			t.Fatal(err)
		}
		if out, err := json.Marshal(got); err != nil || string(out) != "[]" {
			t.Fatalf("no match = %s, %v, want []", out, err)
		}
	}
}

func TestSearchAddressGivesAtMostFive(t *testing.T) {
	f := newFake(t)
	one := `{"roadAddress":"지어낸로 1","jibunAddress":"","x":"127.1","y":"37.1"}`
	f.reply = answers(`{"status":"OK","meta":{"totalCount":1},"addresses":[` + strings.Repeat(one+",", Display+1) + one + `]}`)
	got, err := mapService(f).SearchAddress(context.Background(), "u", "지어낸로 1")
	if err != nil || len(got) != Display {
		t.Fatalf("%d addresses, %v", len(got), err)
	}
}

func TestWithoutBuilding(t *testing.T) {
	for _, c := range []struct{ name, address, building, want string }{
		{"name at the end", "지어낸로 110 가상회관", "가상회관", "지어낸로 110"},
		{"name of several words", "지어낸로 110 가상 회관 별관", "가상 회관 별관", "지어낸로 110"},
		{"no building", "지어낸로 110", "", "지어낸로 110"},
		{"another end", "지어낸로 110 가상회관", "다른회관", "지어낸로 110 가상회관"},
		{"name in the middle", "가상회관 지어낸로 110", "가상회관", "가상회관 지어낸로 110"},
		{"end of a longer word", "지어낸로 110", "10", "지어낸로 110"},
		{"nothing would be left", "가상회관", "가상회관", "가상회관"},
		{"empty address", "", "가상회관", ""},
	} {
		if got := withoutBuilding(c.address, c.building); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestShortCoord(t *testing.T) {
	for in, want := range map[string]string{
		"127.12345678901234": "127.1234567", "127.1234567": "127.1234567", " 37.5 ": "37.5", "-127.12345678": "-127.1234567", "127": "127", "": "",
	} {
		if got := shortCoord(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

func TestSearchAddressRefusals(t *testing.T) {
	f := newFake(t)
	ctx := context.Background()
	s := mapService(f)
	for _, q := range []string{"", "  ", strings.Repeat("가", MaxAddressQuery+1), "a\nb"} {
		if _, err := s.SearchAddress(ctx, "u", q); code(t, err) != "COMMON400" {
			t.Fatalf("query %q must be 400", q)
		}
	}
	if len(f.got) != 0 {
		t.Fatal("a refused search must not call Naver")
	}
	for name, reply := range map[string]func(w http.ResponseWriter){
		"401 gateway":     hubFails(http.StatusUnauthorized, `{"error":{"errorCode":"200","message":"Authentication Failed","details":"x"}}`),
		"429 quota":       hubFails(http.StatusTooManyRequests, `{"error":{"errorCode":"400","message":"Quota Exceeded"}}`),
		"400 geocoding":   hubFails(http.StatusBadRequest, `{"status":"INVALID_REQUEST","errorMessage":"x"}`),
		"500 geocoding":   hubFails(http.StatusInternalServerError, `{"status":"SYSTEM_ERROR","errorMessage":"Unexpected Error"}`),
		"503 gateway":     hubFails(http.StatusServiceUnavailable, ""),
		"200 with error":  answers(`{"status":"SYSTEM_ERROR","errorMessage":"Unexpected Error"}`),
		"not JSON":        answers("<html>"),
		"cut off":         answers(`{"status":"OK","addresses":[{"roadAddress":"지어낸로`),
		"longer than 1MB": answers(`{"status":"OK","errorMessage":"` + strings.Repeat("x", maxBody) + `","addresses":[]}`),
	} {
		f.reply = reply
		if _, err := s.SearchAddress(ctx, "u", "지어낸로 1"); code(t, err) != "REVIEW049" {
			t.Fatalf("%s must answer 502 REVIEW049", name)
		}
	}
	if len(s.calls) != 0 {
		t.Fatalf("refused queries and failed calls must not count: %v", s.calls)
	}
	f.reply = func(w http.ResponseWriter) { time.Sleep(300 * time.Millisecond) }
	s.client.Timeout = 50 * time.Millisecond
	if _, err := s.SearchAddress(ctx, "u", "지어낸로 1"); code(t, err) != "REVIEW049" {
		t.Fatal("a timeout must answer 502 REVIEW049")
	}
}

func TestTheTwoKeysAreIndependent(t *testing.T) {
	f := newFake(t)
	ctx := context.Background()
	keys := Config{BaseURL: f.srv.URL, ClientID: testID, ClientSecret: testSecret}
	onlySearch := New(keys, Config{BaseURL: f.srv.URL, ClientID: testID})
	if _, err := onlySearch.SearchAddress(ctx, "u", "지어낸로 1"); code(t, err) != "REVIEW048" {
		t.Fatal("no map keys must answer 503 REVIEW048")
	}
	if len(f.got) != 0 {
		t.Fatal("a search without keys must not call Naver")
	}
	if _, err := onlySearch.Search(ctx, "u", "식당"); err != nil {
		t.Fatalf("the store search must work without the map keys: %v", err)
	}
	onlyMaps := New(Config{BaseURL: f.srv.URL}, keys)
	f.reply = answers(fakeGeocode)
	if _, err := onlyMaps.SearchAddress(ctx, "u", "지어낸로 1"); err != nil {
		t.Fatalf("the address search must work without the search keys: %v", err)
	}
	if _, err := onlyMaps.Search(ctx, "u", "식당"); code(t, err) != "REVIEW030" {
		t.Fatal("no search keys must answer 503 REVIEW030")
	}
}

func TestBothSearchesShareTheLimit(t *testing.T) {
	f := newFake(t)
	keys := Config{BaseURL: f.srv.URL, ClientID: testID, ClientSecret: testSecret}
	s := New(keys, keys)
	at := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	ctx := context.Background()
	for i := 0; i < PerMinute; i++ {
		var err error
		if i%2 == 0 {
			f.reply = answers(fakeAnswer)
			_, err = s.Search(ctx, "u", "식당")
		} else {
			f.reply = answers(fakeGeocode)
			_, err = s.SearchAddress(ctx, "u", "지어낸로 1")
		}
		if err != nil {
			t.Fatalf("search %d: %v", i+1, err)
		}
	}
	if _, err := s.SearchAddress(ctx, "u", "지어낸로 1"); code(t, err) != "REVIEW032" {
		t.Fatal("the eleventh search in a minute must answer 429 REVIEW032 by address")
	}
	if _, err := s.Search(ctx, "u", "식당"); code(t, err) != "REVIEW032" {
		t.Fatal("the eleventh search in a minute must answer 429 REVIEW032 by name")
	}
}

func TestAddressFailureLogKeepsOnlyStatusAndErrorCode(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	f := newFake(t)
	s := mapService(f)
	ctx := context.Background()
	for _, reply := range []func(w http.ResponseWriter){
		hubFails(http.StatusUnauthorized, `{"error":{"errorCode":"200","message":"Authentication Failed"}}`),
		hubFails(http.StatusBadRequest, `{"status":"INVALID_REQUEST","errorMessage":"비밀로 1"}`),
		answers(`{"status":"SYSTEM_ERROR","errorMessage":"Unexpected Error"}`),
		answers(fakeGeocode),
	} {
		f.reply = reply
		_, _ = s.SearchAddress(ctx, "u", "비밀로 1")
	}
	/* Nobody listens any more: the error of a failed connection holds the whole URL. */
	f.srv.Close()
	_, _ = s.SearchAddress(ctx, "u", "비밀로 1")
	out := logs.String()
	for _, want := range []string{"status=401 errorCode=200", "status=400 errorCode=INVALID_REQUEST", "status=200 errorCode=SYSTEM_ERROR"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log must have %q: %s", want, out)
		}
	}
	if n := strings.Count(out, "네이버 주소 검색 실패"); n != 4 {
		t.Fatalf("%d failures in the log, want 4: %s", n, out)
	}
	for _, never := range []string{testID, testSecret, "비밀로", "%EB%B9%84", "geocode", "Authentication Failed", "Unexpected", "지어낸"} {
		if strings.Contains(out, never) {
			t.Fatalf("log must not have %q: %s", never, out)
		}
	}
}

func TestAddressHandlerNeedsAMember(t *testing.T) {
	f := newFake(t)
	f.reply = answers(fakeGeocode)
	r := chi.NewRouter()
	NewHandler(mapService(f), members{"user-member": true}).Routes(r)
	for _, c := range []struct {
		id   string
		want int
	}{{"", http.StatusUnauthorized}, {"user-outsider", http.StatusForbidden}, {"user-member", http.StatusOK}} {
		req := httptest.NewRequest(http.MethodGet, "/places/address?query=x", nil)
		if c.id != "" {
			req.Header.Set(authheader.HeaderUserID, c.id)
			req.Header.Set(authheader.HeaderUserRole, "USER")
		}
		rec := httptest.NewRecorder()
		authheader.Optional(r).ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Fatalf("%q = %d, want %d: %s", c.id, rec.Code, c.want, rec.Body)
		}
		if c.want == http.StatusOK && !strings.Contains(rec.Body.String(), `"building":"가상빌딩"`) {
			t.Fatalf("body = %s", rec.Body)
		}
	}
	if len(f.got) != 1 {
		t.Fatalf("only the member's search may call Naver: %d calls", len(f.got))
	}
}
