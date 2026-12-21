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

/*
Every review route that takes text refuses a control character the database cannot store, in one
place (readJSON), with COMMON400 naming the field; tab, line feed and carriage return stay allowed.
*/
func TestTextWithAControlCharacterIs400(t *testing.T) {
	e := newEnv(t)
	r := drafted(t, e)
	ps, _ := e.svc.Photos(context.Background(), owner, r.ReviewID)
	router := chi.NewRouter()
	(&Handler{svc: e.svc, members: memberSet{owner.ID: true}}).Routes(router)
	srv := authheader.Optional(router)
	send := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set(authheader.HeaderUserID, owner.ID)
		req.Header.Set(authheader.HeaderUserRole, "USER")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	base := "/reviews/" + r.ReviewID
	for _, tc := range []struct {
		name, method, path, body, field string
	}{
		{"store name", http.MethodPost, "/reviews", `{"storeName":"지어낸\u0000식당"}`, "storeName"},
		{"point", http.MethodPatch, base, `{"points":["가상 국수","담백\u0000함"]}`, "points[1]"},
		{"menu name", http.MethodPatch, base, `{"menus":[{"name":"가상\u0001국수"}]}`, "menus[0].name"},
		{"extra request", http.MethodPatch, base, `{"extraRequest":"짧게\u0000"}`, "extraRequest"},
		{"location", http.MethodPatch, base, `{"location":"지어낸동\u001f"}`, "location"},
		{"caption", http.MethodPatch, base + "/photos/" + ps[0].PhotoID, `{"caption":"앞\u0000모습"}`, "caption"},
		{"draft title", http.MethodPut, base + "/drafts/1", `{"title":"t\u0000","blocks":[]}`, "title"},
		{"draft block", http.MethodPut, base + "/drafts/1", `{"title":"t","blocks":[{"type":"text","html":"<p>가\u000b</p>"}]}`, "blocks[0].html"},
		{"feedback", http.MethodPost, base + "/drafts/1/revise", `{"feedback":"국물\u0000"}`, "feedback"},
		{"a key", http.MethodPatch, base, `{"store\u0000":"x"}`, "body"},
	} {
		rec := send(tc.method, tc.path, tc.body)
		var out struct {
			Code   string            `json:"code"`
			Fields map[string]string `json:"errors"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if rec.Code != http.StatusBadRequest || out.Code != "COMMON400" || out.Fields[tc.field] != ControlCharMessage {
			t.Errorf("%s: %d %s", tc.name, rec.Code, rec.Body.String())
		}
	}
	if got, _ := e.svc.Get(context.Background(), owner, r.ReviewID); got.StoreName != "지어낸 식당" || got.DraftingYn != "N" {
		t.Fatalf("nothing refused may reach the service: %+v", got)
	}
	if rec := send(http.MethodPatch, base, `{"points":["줄\n바꿈과\t탭\r은 됩니다"]}`); rec.Code != http.StatusOK {
		t.Fatalf("tab and line breaks = %d %s", rec.Code, rec.Body.String())
	}
	if rec := send(http.MethodPatch, base, `{"points":`); rec.Code != http.StatusBadRequest {
		t.Fatalf("a broken body = %d", rec.Code)
	}
}
