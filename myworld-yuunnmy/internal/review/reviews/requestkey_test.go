package reviews

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
)

/* keyedBody is a made-up review body for the store name, with requestKey as raw JSON when it is not empty. */
func keyedBody(store, key string) string {
	b := `{"storeName":"` + store + `","points":["가상 국수"],"menus":[{"name":"가상 국수"}],"conceptId":"concept-v2"`
	if key != "" {
		b += `,"requestKey":` + key
	}
	return b + "}"
}

type posted struct {
	status int
	body   string
	id     string
	store  string
	fields map[string]string
}

/* poster posts review bodies to the real routes as the given user. */
func poster(e env) func(a Actor, body string) posted {
	mux := chi.NewRouter()
	NewHandler(e.svc, memberSet{owner.ID: true, stranger.ID: true}).Routes(mux)
	srv := authheader.Optional(mux)
	return func(a Actor, body string) posted {
		req := httptest.NewRequest(http.MethodPost, "/reviews", strings.NewReader(body))
		req.Header.Set(authheader.HeaderUserID, a.ID)
		req.Header.Set(authheader.HeaderUserRole, "USER")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		var got struct {
			Data   Review            `json:"data"`
			Errors map[string]string `json:"errors"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		return posted{rec.Code, rec.Body.String(), got.Data.ReviewID, got.Data.StoreName, got.Errors}
	}
}

func (m *memStore) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.reviews)
}

func TestCreateWithoutAKeyMakesOneEachTime(t *testing.T) {
	e := newEnv(t)
	post := poster(e)
	for _, key := range []string{"", "null"} {
		a, b := post(owner, keyedBody("지어낸 식당", key)), post(owner, keyedBody("지어낸 식당", key))
		if a.status != http.StatusCreated || b.status != http.StatusCreated || a.id == b.id {
			t.Fatalf("key %q: %+v %+v", key, a, b)
		}
	}
	if n := e.store.count(); n != 4 {
		t.Fatalf("reviews = %d, want 4", n)
	}
}

func TestTheSameKeyMakesOneReview(t *testing.T) {
	e := newEnv(t)
	post := poster(e)
	key := `"` + strings.Repeat("aZ0_-", 4) + `"`
	first := post(owner, keyedBody("지어낸 식당", key))
	if first.status != http.StatusCreated || first.id == "" {
		t.Fatalf("first = %+v", first)
	}
	/* Another body, even one a new review could not have, still answers the review as it is. */
	for _, body := range []string{keyedBody("지어낸 식당", key), keyedBody("다른 이름", key), `{"requestKey":` + key + `}`} {
		again := post(owner, body)
		if again.status != http.StatusOK || again.id != first.id || again.store != "지어낸 식당" {
			t.Fatalf("again = %+v, want 200 with %s", again, first.id)
		}
		if strings.Contains(again.body, "requestKey") || strings.Contains(first.body, "requestKey") {
			t.Fatalf("the answer must not carry the key: %s", again.body)
		}
	}

	other := post(stranger, keyedBody("남의 식당", key))
	if other.status != http.StatusCreated || other.id == first.id || other.store != "남의 식당" {
		t.Fatalf("another owner's same key = %+v", other)
	}
	if n := e.store.count(); n != 2 {
		t.Fatalf("reviews = %d, want 2", n)
	}

	if _, err := e.svc.DeleteReview(context.Background(), owner, first.id); err != nil {
		t.Fatal(err)
	}
	if anew := post(owner, keyedBody("지어낸 식당", key)); anew.status != http.StatusCreated || anew.id == first.id {
		t.Fatalf("after the delete = %+v, want a new review", anew)
	}
}

func TestABadKeyIsRefused(t *testing.T) {
	e := newEnv(t)
	post := poster(e)
	ok := strings.Repeat("k", 16)
	for _, key := range []string{`""`, `"` + ok[1:] + `"`, `"` + strings.Repeat("k", 65) + `"`, `"` + ok + ` "`, `"` + ok + `\n"`, `"` + ok + `."`,
		`"` + ok + `가"`, `1234567890123456`, `["` + ok + `"]`, `{}`} {
		if got := post(owner, keyedBody("지어낸 식당", key)); got.status != http.StatusBadRequest || got.fields["requestKey"] == "" ||
			!strings.Contains(got.body, "COMMON400") {
			t.Errorf("key %s = %+v", key, got)
		}
	}
	if n := e.store.count(); n != 0 {
		t.Fatalf("a refused key made %d reviews", n)
	}
	for _, key := range []string{ok, strings.Repeat("k", 64)} {
		if got := post(owner, keyedBody("지어낸 식당", `"`+key+`"`)); got.status != http.StatusCreated {
			t.Errorf("a key of %d characters = %+v", len(key), got)
		}
	}
}

/* lateStore does not see the key at the first look, like a request that comes while the first one is still being saved. */
type lateStore struct{ *memStore }

func (lateStore) ReviewIDByKey(context.Context, string, string) (string, error) { return "", nil }

func TestTheLoserOfARaceGetsTheWinnersReview(t *testing.T) {
	e := newEnv(t)
	e.svc.store = lateStore{e.store}
	post := poster(e)
	key := `"` + strings.Repeat("r", 20) + `"`
	first, second := post(owner, keyedBody("먼저", key)), post(owner, keyedBody("나중", key))
	if first.status != http.StatusCreated || second.status != http.StatusOK || second.id != first.id || second.store != "먼저" {
		t.Fatalf("first = %+v, second = %+v", first, second)
	}
}
