package membership

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
)

// 잘못된 글자가 든 본문을 400으로 답한다. The database here refuses every connection, so a
// request that reaches it is answered 500.
func TestAdminAnswersABodyWithABadCharacterWith400(t *testing.T) {
	pc, err := pgxpool.ParseConfig("postgres://it@127.0.0.1:1/it?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	pc.ConnConfig.DialFunc = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("no database") }
	pool, err := pgxpool.NewWithConfig(context.Background(), pc)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	g := guardWith()
	g.pool = pool
	router := chi.NewRouter()
	router.Use(authheader.Optional)
	g.Routes(router, "/members", "/admin")

	const grade, policy = `"gradeCode":"IT","gradeName":"g"`, `"pathPattern":"/it","accessLevel":"PUBLIC"`
	cases := []struct {
		name, method, path, body string
		want                     int
	}{
		{"grade", "POST", "/admin/grades", `{"gradeCode":"IT","gradeName":"a\u0000b"}`, 400},
		{"grade update", "PUT", "/admin/grades/IT", `{"gradeName":"\u0000"}`, 400},
		{"policy", "POST", "/admin/access-policies", `{` + policy + `,"description":"\u0000"}`, 400},
		{"policy update", "PUT", "/admin/access-policies/1", `{"description":"\\\u0000"}`, 400},
		{"nested unknown field", "POST", "/admin/grades", `{` + grade + `,"x":[{"y":"\u0000"}]}`, 400},
		{"unknown key", "POST", "/admin/grades", `{` + grade + `,"x":{"\u0000":1}}`, 400},
		{"broken body", "POST", "/admin/grades", `{"gradeCode":`, 400},
		{"wrong type", "POST", "/admin/grades", `{"gradeCode":1}`, 400},
		{"no body", "POST", "/admin/grades", ``, 400},
		/* Ordinary text goes on to the database. */
		{"line break and emoji", "POST", "/admin/grades", `{"gradeCode":"IT","gradeName":"첫 줄\n🎂"}`, 500},
		{"backslash before u0000", "POST", "/admin/grades", `{"gradeCode":"IT","gradeName":"\\u0000"}`, 500},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
			r.Header.Set(authheader.HeaderUserID, admin.ID)
			r.Header.Set(authheader.HeaderUserRole, admin.Role)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != c.want {
				t.Fatalf("%s answered %d %s, want %d", c.body, w.Code, w.Body, c.want)
			}
			if c.want == http.StatusBadRequest && !strings.Contains(w.Body.String(), "COMMON400") {
				t.Fatalf("answer = %s, want COMMON400", w.Body)
			}
		})
	}
}
