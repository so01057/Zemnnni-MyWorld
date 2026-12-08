package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type commentView struct {
	ID         string        `json:"id"`
	AuthorName string        `json:"authorName"`
	Body       string        `json:"body"`
	Deleted    bool          `json:"deleted"`
	Mine       bool          `json:"mine"`
	Status     string        `json:"status"`
	Replies    []commentView `json:"replies"`
}

// commentFlow is part of TestIntegration: anonymous write, reply, password checks,
// signed-in ownership, admin moderation, and the per-IP rate limit.
func commentFlow(t *testing.T, base string) {
	t.Helper()
	call := func(method, path string, body any, headers map[string]string, want int) string {
		t.Helper()
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, base+path, rd)
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, b)
		}
		return string(b)
	}
	ip := func(addr string) map[string]string { return map[string]string{"X-Real-Ip": addr} }
	created := func(s string) (id, status string) {
		var r struct {
			Data struct{ ID, Status string } `json:"data"`
		}
		decode(t, s, &r)
		return r.Data.ID, r.Data.Status
	}
	list := func(headers map[string]string) (int, []commentView) {
		var r struct {
			Data struct {
				Count    int           `json:"count"`
				Comments []commentView `json:"comments"`
			} `json:"data"`
		}
		decode(t, call("GET", "/api/v1/blog/posts/first/comments", nil, headers, 200), &r)
		return r.Data.Count, r.Data.Comments
	}
	const path = "/api/v1/blog/posts/first/comments"

	top, _ := created(call("POST", path, map[string]string{"authorName": "손님", "password": "pw1234", "body": "좋은 글"}, ip("10.0.0.1"), 201))
	reply, _ := created(call("POST", path, map[string]string{"parentId": top, "authorName": "둘", "password": "pw5678", "body": "동의"}, ip("10.0.0.2"), 201))
	_, _ = created(call("POST", path, map[string]string{"parentId": reply, "authorName": "셋", "password": "pw0000", "body": "저도"}, ip("10.0.0.3"), 201))
	n, cs := list(nil)
	if n != 3 || len(cs) != 1 || len(cs[0].Replies) != 2 || cs[0].Replies[1].Body != "@둘 저도" {
		t.Fatalf("thread = %d %+v", n, cs)
	}

	call("POST", path, map[string]string{"authorName": "봇", "password": "pw1234", "body": "광고", "website": "x"}, ip("10.0.0.9"), 400)
	call("POST", path, map[string]string{"authorName": "", "password": "1", "body": ""}, ip("10.0.0.9"), 400)
	call("POST", "/api/v1/blog/posts/missing/comments", map[string]string{"authorName": "a", "password": "pw1234", "body": "b"}, nil, 404)

	if !strings.Contains(call("DELETE", "/api/v1/blog/comments/"+top, map[string]string{"password": "wrong"}, nil, 403), "BLOG001") {
		t.Fatal("wrong password must answer BLOG001")
	}
	call("PUT", "/api/v1/blog/comments/"+top, map[string]string{"password": "pw1234", "body": "고친 글"}, nil, 200)
	call("DELETE", "/api/v1/blog/comments/"+top, map[string]string{"password": "pw1234"}, nil, 200)
	n, cs = list(nil)
	if n != 2 || len(cs) != 1 || !cs[0].Deleted || cs[0].Body != "" || len(cs[0].Replies) != 2 {
		t.Fatalf("parent with replies must stay as a placeholder: %d %+v", n, cs)
	}

	member := map[string]string{"X-User-Id": "01USERAAAAAAAAAAAAAAAAAAAA", "X-User-Role": "USER", "X-Real-Ip": "10.0.0.4"}
	mine, _ := created(call("POST", path, map[string]string{"authorName": "회원", "body": "로그인 댓글"}, member, 201))
	if _, cs = list(member); !cs[1].Mine {
		t.Fatalf("member must see own comment as mine: %+v", cs[1])
	}
	call("DELETE", "/api/v1/blog/comments/"+mine, nil, map[string]string{"X-User-Id": "01OTHERAAAAAAAAAAAAAAAAAAA", "X-User-Role": "USER"}, 403)

	admin := map[string]string{"X-User-Id": "01ADMINAAAAAAAAAAAAAAAAAAA", "X-User-Role": "ADMIN"}
	call("PATCH", "/api/v1/blog/admin/comments/"+mine, map[string]string{"action": "hide"}, member, 403)
	call("PATCH", "/api/v1/blog/admin/comments/"+mine, map[string]string{"action": "hide"}, admin, 200)
	if n, _ = list(nil); n != 2 {
		t.Fatalf("hidden comment must not count: %d", n)
	}
	if _, cs = list(admin); len(cs) != 2 || cs[1].Status != "HIDDEN" {
		t.Fatalf("admin must see hidden comments with status: %+v", cs)
	}

	links := strings.Repeat("https://spam.example ", 4)
	if _, status := created(call("POST", path, map[string]string{"authorName": "링크", "password": "pw1234", "body": links}, ip("10.0.0.5"), 201)); status != "HELD" {
		t.Fatalf("many links must be held, got %s", status)
	}

	for i := 0; i < 3; i++ {
		call("POST", path, map[string]string{"authorName": "빠름", "password": "pw1234", "body": "연속"}, ip("10.0.0.6"), 201)
	}
	if !strings.Contains(call("POST", path, map[string]string{"authorName": "빠름", "password": "pw1234", "body": "넷째"}, ip("10.0.0.6"), 429), "BLOG002") {
		t.Fatal("fourth comment in a minute must answer BLOG002")
	}

	settingsFlow(t, call, admin, member, ip)
}

// settingsFlow checks the admin settings contract and that comments follow the new values
// without a restart.
func settingsFlow(t *testing.T, call func(string, string, any, map[string]string, int) string, admin, member map[string]string, ip func(string) map[string]string) {
	t.Helper()
	const path = "/api/v1/blog/posts/first/comments"
	const settings = "/api/v1/blog/admin/settings"
	call("GET", settings, nil, member, 403)
	var r struct {
		Data []struct {
			Key, Value, ValueType string
			MaxValue              *int
		} `json:"data"`
	}
	decode(t, call("GET", settings, nil, admin, 200), &r)
	if len(r.Data) != 5 || r.Data[1].Key != "comment.rate.per_minute" || r.Data[1].Value != "3" || r.Data[1].MaxValue == nil || *r.Data[1].MaxValue != 60 {
		t.Fatalf("settings = %+v", r.Data)
	}
	call("PUT", settings+"/comment.rate.per_minute", map[string]string{"value": "61"}, admin, 400)
	call("PUT", settings+"/nope", map[string]string{"value": "1"}, admin, 404)
	call("PUT", settings+"/comment.rate.per_minute", map[string]string{"value": "1"}, member, 403)
	if !strings.Contains(call("PUT", settings+"/comment.rate.per_minute", map[string]string{"value": "4"}, admin, 200), `"modifyText"`) {
		t.Fatal("update must answer the changed setting with modifyText")
	}
	call("POST", path, map[string]string{"authorName": "빠름", "password": "pw1234", "body": "넷째"}, ip("10.0.0.6"), 201)

	call("PUT", settings+"/comment.enabled", map[string]string{"value": "N"}, admin, 200)
	if !strings.Contains(call("GET", path, nil, nil, 200), `"open":false`) {
		t.Fatal("list must say comments are closed")
	}
	if !strings.Contains(call("POST", path, map[string]string{"authorName": "닫힘", "password": "pw1234", "body": "x"}, ip("10.0.0.7"), 403), "BLOG005") {
		t.Fatal("closed comments must answer BLOG005")
	}
	call("PUT", settings+"/comment.enabled", map[string]string{"value": "Y"}, admin, 200)
	call("PUT", settings+"/comment.rate.per_minute", map[string]string{"value": "3"}, admin, 200)
}
