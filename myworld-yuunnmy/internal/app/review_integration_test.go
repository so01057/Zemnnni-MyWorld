package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
)

/*
draftAnswer is the made-up writer and editor behind both fakes. The first draft leaves out the
sponsor code (the server adds it) and invents a waiting time no point had; the editor
flags any draft with that invention; a revision drops it. Nothing here is a real review.
*/
func draftAnswer(prompt string) (string, bool) {
	switch {
	case strings.Contains(prompt, "검수하는 편집장"):
		item2 := `{"item":2,"pass":true,"issues":[]}`
		_, draft, _ := strings.Cut(prompt, "# 검수할 초안")
		if strings.Contains(draft, "웨이팅 30분") {
			item2 = `{"item":2,"pass":false,"issues":["3번 블록: 포인트에 없는 '웨이팅 30분'"]}`
		}
		return `{"items":[{"item":1,"pass":true,"issues":[]},` + item2 + `,{"item":3,"pass":true,"issues":[]},` +
			`{"item":4,"pass":true,"issues":[]},{"item":5,"pass":true,"issues":[]}]}`, true
	case strings.Contains(prompt, "리뷰 초안을 쓰는 작가"):
		text := "<p><i>웨이팅 30분이었어요</i></p>"
		if strings.Contains(prompt, "# 편집장 지적") {
			text = "<p>담백했어요</p>"
		}
		if strings.Contains(prompt, "위치: 지어낸동") {
			return `{"title":"지어낸 위치 가게","blocks":[{"type":"image","file":"01_shop.jpg"},{"type":"text","html":"<p>가상 국수, 열 시에 열어요. 그릇이 넓고 하얬어요</p>"},` + itDeep + `],` +
				`"webFacts":[{"fact":"지어낸 영업시간 오전 10시","url":"` + itWebPage + `"},{"fact":"지어낸 주차","url":"https://example.com/never-returned"}]}`, true
		}
		return `{"title":"지어낸 식당 후기","blocks":[{"type":"image","file":"01_c.webp"},` +
			`{"type":"text","html":"` + text + `"},{"type":"image","file":"02_a.jpg"},{"type":"text","html":"<p>가상 국수 그릇 두 개가 나란히 놓여 있었어요</p>"},{"type":"image","file":"03_b.png"},` + itDeep + `]}`, true
	}
	return "", false
}

/* itDeep is a long made-up block about the made-up dish, so each fake draft gives it two blocks and blocks.MenuDepthChars characters (MENU_DEPTH, T-40cq). */
const itDeep = `{"type":"text","html":"<p>가상 국수는 넓은 하얀 그릇에 담겨 나왔고 위에 올린 고명이 색을 나눠 가지런히 놓여 있어서 사진으로 봐도 정갈했어요. 한 상에 같이 놓으니 담음새가 깔끔해서 처음 받았을 때 기분이 좋았어요. 둘이 나눠 먹기에도 모자라지 않아 보였고 천천히 하나씩 맛보며 끝까지 비웠어요. 다음에 오면 꼭 다시 시키고 싶은 메뉴였어요.</p>"}`

/* itWebPage is the one page the fake web search returns. */
const itWebPage = "https://example.com/made-up-shop"

/* Made-up image headers: enough for the type check, nothing real. */
var (
	itJPEG = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{1}, 64)...)
	itPNG  = append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}, bytes.Repeat([]byte{2}, 64)...)
	itWEBP = append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), bytes.Repeat([]byte{3}, 64)...)
)

type itFile struct {
	name string
	data []byte
}

/* userCaller calls the review API as a given user id and role. */
func userCaller(t *testing.T, base string) userCall {
	return func(user, role, method, path string, body any, want int) string {
		t.Helper()
		var rd io.Reader
		ct := "application/json"
		switch b := body.(type) {
		case nil:
		case []itFile:
			var buf bytes.Buffer
			mw := multipart.NewWriter(&buf)
			_ = mw.WriteField("note", "ignored")
			for _, f := range b {
				fw, _ := mw.CreateFormFile("files", f.name)
				_, _ = fw.Write(f.data)
			}
			_ = mw.Close()
			rd, ct = &buf, mw.FormDataContentType()
		default:
			j, _ := json.Marshal(b)
			rd = bytes.NewReader(j)
		}
		req, _ := http.NewRequest(method, base+BasePath+path, rd)
		req.Header.Set("Content-Type", ct)
		if user != "" {
			req.Header.Set(authheader.HeaderUserID, user)
			req.Header.Set(authheader.HeaderUserRole, role)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s as %s = %d, want %d: %s", method, path, user, resp.StatusCode, want, out)
		}
		return string(out)
	}
}

type itPhoto struct {
	PhotoID  string `json:"photoId"`
	FileName string `json:"fileName"`
	URL      string `json:"url"`
	Caption  string `json:"caption"`
}

type itReview struct {
	ReviewID    string    `json:"reviewId"`
	Status      string    `json:"status"`
	DraftingYn  string    `json:"draftingYn"`
	DraftError  *string   `json:"draftError"`
	PhotoCount  int       `json:"photoCount"`
	LatestDraft *int      `json:"latestDraftVersion"`
	Photos      []itPhoto `json:"photos"`
	Points      []string  `json:"points"`
	ConceptID   *string   `json:"conceptId"`
	Menus       []struct {
		Name  string  `json:"name"`
		Price *string `json:"price"`
	} `json:"menus"`
	Place *struct {
		Name        string `json:"name"`
		RoadAddress string `json:"roadAddress"`
	} `json:"place"`
}

/* itPlace is a made-up store as the Naver local search would give it. */
var itPlace = map[string]string{"name": "지어낸 식당 본점", "category": "한식", "address": "지어낸시 지어낸동 1",
	"roadAddress": "지어낸시 지어낸로 2", "mapx": "1270000000", "mapy": "375000000", "link": ""}

/*
placesFlow: the store and address searches are for members, and with no keys (the test config has
none) they answer 503 REVIEW030 and REVIEW048 while the rest of the review works.
*/
func placesFlow(t *testing.T, call userCall, owner string) {
	t.Helper()
	call("", "", http.MethodGet, "/review/places?query=x", nil, http.StatusUnauthorized)
	call("01JITNOTMEMBER000000000000", "USER", http.MethodGet, "/review/places?query=x", nil, http.StatusForbidden)
	call(owner, "USER", http.MethodGet, "/review/places?query=", nil, http.StatusBadRequest)
	if !strings.Contains(call(owner, "USER", http.MethodGet, "/review/places?query=%EC%8B%9D%EB%8B%B9", nil, http.StatusServiceUnavailable),
		"REVIEW030") {
		t.Fatal("the search without keys must answer 503 REVIEW030")
	}
	call("", "", http.MethodGet, "/review/places/address?query=x", nil, http.StatusUnauthorized)
	call("01JITNOTMEMBER000000000000", "USER", http.MethodGet, "/review/places/address?query=x", nil, http.StatusForbidden)
	call(owner, "USER", http.MethodGet, "/review/places/address?query=", nil, http.StatusBadRequest)
	if !strings.Contains(call(owner, "USER", http.MethodGet, "/review/places/address?query=x", nil, http.StatusServiceUnavailable), "REVIEW048") {
		t.Fatal("the address search without keys must answer 503 REVIEW048")
	}
}

type itBlock struct {
	Type    string `json:"type"`
	Code    string `json:"code,omitempty"`
	HTML    string `json:"html,omitempty"`
	File    string `json:"file,omitempty"`
	Name    string `json:"name,omitempty"`
	Address string `json:"address,omitempty"`
}

/* itMenus is the made-up dish every test review ordered; the fake writer names it. */
var itMenus = []map[string]string{{"name": "가상 국수", "price": "9,000원"}}

type itDraft struct {
	ReviewID  string    `json:"reviewId"`
	Version   int       `json:"version"`
	Status    string    `json:"status"`
	Title     string    `json:"title"`
	Blocks    []itBlock `json:"blocks"`
	Rounds    int       `json:"rounds"`
	ConceptID *string   `json:"conceptId"`
	Report    struct {
		Concept       string `json:"concept"`
		PhotoAnalysis *struct {
			Analyzed int `json:"analyzed"`
			Calls    int `json:"calls"`
		} `json:"photoAnalysis"`
		Images struct {
			Sent  int `json:"sent"`
			Total int `json:"total"`
		} `json:"images"`
		Web struct {
			Searched bool `json:"searched"`
			Searches int  `json:"searches"`
			Facts    []struct {
				Fact string `json:"fact"`
				URL  string `json:"url"`
			} `json:"facts"`
			Dropped []struct {
				Fact string `json:"fact"`
			} `json:"dropped"`
			Queries []string `json:"queries"`
		} `json:"web"`
		Rounds        int      `json:"rounds"`
		Chars         int      `json:"chars"`
		Passed        bool     `json:"passed"`
		Remaining     []string `json:"remaining"`
		EditedByOwner bool     `json:"editedByOwner"`
		History       []struct {
			Issues []string `json:"issues"`
		} `json:"history"`
		Backends []string `json:"backends"`
	} `json:"editorReport"`
}

/*
reviewFlow runs the owner's side against Postgres and the fakes: membership, a sponsored review,
three made-up photos (type check, order, view), two draft generations through the rate-limit and
spend-cap rules, an owner edit, a photo delete, confirm, and the leak checks. The approved style
guide is version 2 from styleGuideFlow.
*/
func reviewFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, api *fakeClaudeAPI, naverURL string) {
	logs := captureLogs(t)
	api.status.Store(http.StatusOK)
	cfg := platform.Config{NaverBaseURL: naverURL, Storage: platform.StorageConfig{LocalDir: t.TempDir()},
		LLM: platform.LLMConfig{Mode: "api-then-cli", APIKey: itKey, APIBaseURL: api.URL, Model: "model-small",
			ModelStrong: "model-strong", CLIPath: os.Args[0], CLIToken: itToken, DailyLimit: 100},
		Notify: platform.NotifyConfig{Enabled: true}}
	svc := New(ctx, pool, cfg)
	srv := httptest.NewServer(svc.Handler)
	defer srv.Close()
	call := userCaller(t, srv.URL)
	const owner, stranger = "01JITOWNER0000000000000000", "01JITSTRANGER0000000000000"

	/* Only signed-in members: not signed in 401, signed in but not a member 403, then join. */
	call("", "", http.MethodGet, "/review/reviews", nil, http.StatusUnauthorized)
	if !strings.Contains(call(owner, "USER", http.MethodPost, "/review/reviews", map[string]string{"storeName": "x"}, http.StatusForbidden), "COMMON109") {
		t.Fatal("a non-member must get COMMON109")
	}
	/* Joining by hand is closed until an admin approves; approval makes the member. */
	if !strings.Contains(call(owner, "USER", http.MethodPost, "/membership/join", nil, http.StatusForbidden), "ACCESS003") {
		t.Fatal("join before approval must answer ACCESS003")
	}
	const adminID = "01JITADMIN0000000000000000"
	admit(t, call, adminID, owner, "USER")
	admit(t, call, adminID, stranger, "USER")

	var one struct {
		Data itReview `json:"data"`
	}
	/* The old body's memo is refused whatever its value, and a review needs a concept. */
	for _, memo := range []any{map[string]string{"menu": "가상 국수"}, nil} {
		body := map[string]any{"storeName": "지어낸 식당", "points": []string{"가상 국수"}, "conceptId": itSeedConcept, "memo": memo}
		if !strings.Contains(call(owner, "USER", http.MethodPost, "/review/reviews", body, http.StatusBadRequest), `"code":"REVIEW024"`) {
			t.Fatalf("memo %v must answer REVIEW024", memo)
		}
	}
	if !strings.Contains(call(owner, "USER", http.MethodPost, "/review/reviews", map[string]any{"storeName": "지어낸 식당",
		"points": []string{"가상 국수"}, "menus": itMenus}, http.StatusBadRequest), `"conceptId"`) {
		t.Fatal("a review without a concept must be 400 on conceptId")
	}
	for _, menus := range []any{nil, []any{}} {
		body := map[string]any{"storeName": "지어낸 식당", "points": []string{"가상 국수"}, "conceptId": itSeedConcept}
		if menus != nil {
			body["menus"] = menus
		}
		if !strings.Contains(call(owner, "USER", http.MethodPost, "/review/reviews", body, http.StatusBadRequest), `"menus"`) {
			t.Fatalf("a review without menus (%v) must be 400 on menus", menus)
		}
	}
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", map[string]any{"storeName": "지어낸 식당",
		"points": []string{"가상 국수", "담백함"}, "menus": itMenus, "sponsorCode": itSponsorCode, "category": "3", "conceptId": itSeedConcept},
		http.StatusCreated), &one)
	id := one.Data.ReviewID
	if one.Data.Status != "UPLOADED" || id == "" || one.Data.ConceptID == nil || *one.Data.ConceptID != itSeedConcept ||
		len(one.Data.Menus) != 1 || one.Data.Menus[0].Name != "가상 국수" || one.Data.Place != nil {
		t.Fatalf("create = %+v", one.Data)
	}
	r := "/review/reviews/" + id
	if !strings.Contains(call(owner, "USER", http.MethodPatch, r, map[string]any{"menus": []any{}}, http.StatusBadRequest), `"menus"`) {
		t.Fatal("menus must not be emptied")
	}
	if !strings.Contains(call(owner, "USER", http.MethodPatch, r, map[string]any{"place": map[string]string{"name": "x", "link": "javascript:x"}},
		http.StatusBadRequest), `"place"`) {
		t.Fatal("a place with a script link must be 400 on place")
	}
	decode(t, call(owner, "USER", http.MethodPatch, r, map[string]any{"place": itPlace}, http.StatusOK), &one)
	if one.Data.Place == nil || one.Data.Place.Name != "지어낸 식당 본점" || len(one.Data.Menus) != 1 {
		t.Fatalf("place = %+v", one.Data)
	}
	placesFlow(t, call, owner)
	reviewDeleteFlow(t, call, owner, stranger)
	photoMenuFlow(t, ctx, pool, call, owner)
	releaseFlow(t, call, srv.URL, cfg.Storage.LocalDir, owner, adminID)
	if !strings.Contains(call(owner, "USER", http.MethodPatch, r, map[string]any{"points": []string{"바뀜"}, "memo": map[string]string{"menu": "x"}},
		http.StatusBadRequest), `"memo"`) {
		t.Fatal("PATCH with memo must be 400 on memo")
	}
	if !strings.Contains(call(owner, "USER", http.MethodPatch, r, map[string]any{"conceptId": ""}, http.StatusBadRequest), `"conceptId"`) {
		t.Fatal("the concept must not be cleared")
	}
	call(stranger, "USER", http.MethodGet, r, nil, http.StatusNotFound)
	if list := call(stranger, "USER", http.MethodGet, "/review/reviews", nil, http.StatusOK); strings.Contains(list, id) {
		t.Fatalf("a stranger lists someone else's review: %s", list)
	}
	/* An admin passes the member check like everyone else (the guard's rule), then sees every review. */
	call(adminID, "ADMIN", http.MethodGet, "/review/reviews", nil, http.StatusForbidden)
	call(adminID, "ADMIN", http.MethodPost, "/membership/join", nil, http.StatusForbidden)
	admit(t, call, adminID, adminID, "ADMIN")
	if list := call(adminID, "ADMIN", http.MethodGet, "/review/reviews", nil, http.StatusOK); !strings.Contains(list, id) {
		t.Fatalf("an admin sees every review: %s", list)
	}

	/* Photos: a wrong file rejects the whole request; three good ones, then the order and a caption. */
	if !strings.Contains(call(owner, "USER", http.MethodPost, r+"/photos", []itFile{{"a.jpg", itJPEG}, {"note.gif", []byte("GIF89a not allowed")}},
		http.StatusBadRequest), "REVIEW013") {
		t.Fatal("a GIF must answer REVIEW013")
	}
	var photos struct {
		Data []itPhoto `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodPost, r+"/photos", []itFile{{"a.jpg", itJPEG}, {"b.png", itPNG}, {"c.webp", itWEBP}}, http.StatusCreated), &photos)
	if len(photos.Data) != 3 || photos.Data[0].FileName != "01_a.jpg" || photos.Data[2].FileName != "03_c.webp" {
		t.Fatalf("upload = %+v", photos.Data)
	}
	a, b, c := photos.Data[0], photos.Data[1], photos.Data[2]
	call(stranger, "USER", http.MethodPost, r+"/photos", []itFile{{"x.jpg", itJPEG}}, http.StatusNotFound)
	if !strings.Contains(call(owner, "USER", http.MethodPatch, r+"/photos/order", map[string][]string{"photoIds": {a.PhotoID, b.PhotoID}},
		http.StatusBadRequest), "REVIEW020") {
		t.Fatal("an order missing a photo must answer REVIEW020")
	}
	decode(t, call(owner, "USER", http.MethodPatch, r+"/photos/order", map[string][]string{"photoIds": {c.PhotoID, a.PhotoID, b.PhotoID}},
		http.StatusOK), &photos)
	if photos.Data[0].FileName != "01_c.webp" || photos.Data[1].FileName != "02_a.jpg" || photos.Data[2].FileName != "03_b.png" {
		t.Fatalf("reorder = %+v", photos.Data)
	}
	call(owner, "USER", http.MethodPatch, r+"/photos/"+a.PhotoID, map[string]string{"caption": "가게 앞"}, http.StatusOK)

	req, _ := http.NewRequest(http.MethodGet, srv.URL+c.URL, nil)
	req.Header.Set(authheader.HeaderUserID, owner)
	req.Header.Set(authheader.HeaderUserRole, "USER")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(got, itWEBP) || resp.Header.Get("Content-Type") != "image/webp" ||
		resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("view = %d %s %d bytes", resp.StatusCode, resp.Header, len(got))
	}
	call(stranger, "USER", http.MethodGet, strings.TrimPrefix(c.URL, BasePath), nil, http.StatusNotFound)
	thumbFlow(t, call, cfg.Storage.LocalDir, owner, stranger, c)

	/* Refusals at request time: no approved guide, a mode that cannot call Claude. None starts a run. */
	if _, err := pool.Exec(ctx, `UPDATE yu_review_style_guide SET status = 'SUPERSEDED' WHERE status = 'APPROVED'`); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(call(owner, "USER", http.MethodPost, r+"/drafts", nil, http.StatusConflict), "REVIEW016") {
		t.Fatal("no approved guide must answer REVIEW016")
	}
	if _, err := pool.Exec(ctx, `UPDATE yu_review_style_guide SET status = 'APPROVED' WHERE version = 2`); err != nil {
		t.Fatal(err)
	}
	noKey := cfg
	noKey.LLM.Mode, noKey.LLM.APIKey = "api", ""
	off := httptest.NewServer(New(ctx, pool, noKey).Handler)
	defer off.Close()
	if !strings.Contains(userCaller(t, off.URL)(owner, "USER", http.MethodPost, r+"/drafts", nil, http.StatusServiceUnavailable), "LLM002") {
		t.Fatal("api mode without a key must answer 503 LLM002")
	}
	decode(t, call(owner, "USER", http.MethodGet, r, nil, http.StatusOK), &one)
	if one.Data.DraftingYn != "N" || one.Data.LatestDraft != nil {
		t.Fatalf("a refused start must leave nothing: %+v", one.Data)
	}

	/* Draft 1: a per-minute 429 waits once and the API answers the retry. */
	api.queue(rateLimited)
	decode(t, call(owner, "USER", http.MethodPost, r+"/drafts", nil, http.StatusCreated), &one)
	if one.Data.DraftingYn != "Y" {
		t.Fatalf("start = %+v", one.Data)
	}
	svc.Wait()
	decode(t, call(owner, "USER", http.MethodGet, r, nil, http.StatusOK), &one)
	if one.Data.Status != "DRAFTED" || one.Data.DraftingYn != "N" || one.Data.DraftError != nil || one.Data.LatestDraft == nil || *one.Data.LatestDraft != 1 {
		t.Fatalf("after draft 1 = %+v", one.Data)
	}
	/* The finished draft told the owner once, with the store name and the draft's screen path. */
	var storeName string
	if err := pool.QueryRow(ctx, `SELECT store_name FROM yu_review WHERE review_id = $1`, one.Data.ReviewID).Scan(&storeName); err != nil {
		t.Fatal(err)
	}
	if got := outboxRows(t, ctx, pool); len(got) != 1 || got[0] != (outboxRow{UserID: owner, Service: "yuunnmy", Type: "review.draft.done",
		Title: "초안이 완성됐어요", Body: storeName, Path: "/reviews/" + one.Data.ReviewID + "/drafts/1", Level: "info",
		DedupeKey: "review.draft.done:" + one.Data.ReviewID + ":1", Creator: "yuunnmy"}) {
		t.Fatalf("outbox after draft 1 = %+v", got)
	}
	if got := callTrail(t, ctx, pool); got != "review.draft.write:API:FAILED,review.draft.write:API:DONE,review.draft.edit:API:DONE,"+
		"review.draft.revise:API:DONE,review.draft.edit:API:DONE" {
		t.Fatalf("draft 1 calls = %s", got)
	}
	var d struct {
		Data itDraft `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodGet, r+"/drafts/1", nil, http.StatusOK), &d)
	if d.Data.Blocks[0].Type != "sponsorBanner" || d.Data.Blocks[0].Code != itSponsorClean || d.Data.Blocks[1].Type == "sponsorBanner" ||
		d.Data.Blocks[2].HTML != "<p>담백했어요</p>" || d.Data.Rounds != 1 || d.Data.Report.Chars != 208 || !d.Data.Report.Passed || len(d.Data.Report.History) != 2 ||
		!strings.Contains(strings.Join(d.Data.Report.History[0].Issues, " "), "웨이팅 30분") || d.Data.Status != "DRAFT" ||
		d.Data.ConceptID == nil || *d.Data.ConceptID != itSeedConcept || d.Data.Report.Concept != "털털한" || !d.Data.Report.Web.Searched {
		t.Fatalf("draft 1 = %+v", d.Data)
	}
	if last := d.Data.Blocks[len(d.Data.Blocks)-1]; last.Type != "place" || last.Name != "지어낸 식당 본점" || last.Address != "지어낸시 지어낸로 2" {
		t.Fatalf("the review's place goes last: %+v", d.Data.Blocks)
	}
	call(stranger, "USER", http.MethodGet, r+"/drafts/1", nil, http.StatusNotFound)

	/* Draft 2: two per-minute 429s go to the CLI; the spend cap goes to the CLI at once. */
	if _, err := pool.Exec(ctx, `DELETE FROM yu_llm_call`); err != nil {
		t.Fatal(err)
	}
	api.queue(rateLimited, rateLimited, spendCapped)
	call(owner, "USER", http.MethodPost, r+"/drafts", nil, http.StatusCreated)
	svc.Wait()
	if got := callTrail(t, ctx, pool); got != "review.draft.write:API:FAILED,review.draft.write:API:FAILED,review.draft.write:CLI:DONE,"+
		"review.draft.edit:API:FAILED,review.draft.edit:CLI:DONE,review.draft.revise:API:DONE,review.draft.edit:API:DONE" {
		t.Fatalf("draft 2 calls = %s", got)
	}
	var list struct {
		Data []itDraft `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodGet, r+"/drafts", nil, http.StatusOK), &list)
	if len(list.Data) != 2 || list.Data[0].Version != 2 || list.Data[0].Blocks != nil {
		t.Fatalf("drafts = %+v", list.Data)
	}

	/* The owner's edit goes through the same checks. */
	if !strings.Contains(call(owner, "USER", http.MethodPut, r+"/drafts/1", map[string]any{"title": "t",
		"blocks": []itBlock{{Type: "image", File: "07_none.jpg"}}}, http.StatusBadRequest), "REVIEW019") {
		t.Fatal("an image that is not the review's must answer REVIEW019")
	}
	decode(t, call(owner, "USER", http.MethodPut, r+"/drafts/1", map[string]any{"title": "고친 제목", "blocks": []itBlock{
		{Type: "image", File: "01_c.webp"}, {Type: "text", HTML: `<p onclick="x" style="text-align:center">직접 고침<img src=x></p>`},
		{Type: "image", File: "02_a.jpg"}, {Type: "image", File: "03_b.png"}}}, http.StatusOK), &d)
	if d.Data.Title != "고친 제목" || len(d.Data.Blocks) != 5 || d.Data.Blocks[2].HTML != `<p style="text-align:center">직접 고침</p>` ||
		!d.Data.Report.EditedByOwner {
		t.Fatalf("edit = %+v", d.Data)
	}

	/* Deleting a photo renumbers the rest and renames them in the DRAFT drafts; the deleted one is a broken reference. */
	call(owner, "USER", http.MethodDelete, r+"/photos/"+c.PhotoID, nil, http.StatusOK)
	decode(t, call(owner, "USER", http.MethodGet, r+"/drafts/1", nil, http.StatusOK), &d)
	if d.Data.Blocks[1].File != "01_c.webp" || d.Data.Blocks[3].File != "01_a.jpg" || d.Data.Blocks[4].File != "02_b.png" {
		t.Fatalf("renamed = %+v", d.Data.Blocks)
	}
	if !strings.Contains(call(owner, "USER", http.MethodPost, r+"/drafts/1/confirm", nil, http.StatusBadRequest), "REVIEW019") {
		t.Fatal("a draft showing a deleted photo must not be confirmed")
	}
	call(owner, "USER", http.MethodPut, r+"/drafts/1", map[string]any{"title": "고친 제목", "blocks": []itBlock{
		{Type: "text", HTML: "<p>직접 고침</p>"}, {Type: "image", File: "01_a.jpg"}, {Type: "image", File: "02_b.png"}}}, http.StatusOK)
	call(stranger, "USER", http.MethodPost, r+"/drafts/1/confirm", nil, http.StatusNotFound)
	decode(t, call(owner, "USER", http.MethodPost, r+"/drafts/1/confirm", nil, http.StatusOK), &d)
	if d.Data.Status != "CONFIRMED" {
		t.Fatalf("confirm = %+v", d.Data)
	}
	decode(t, call(owner, "USER", http.MethodGet, r, nil, http.StatusOK), &one)
	if one.Data.Status != "CONFIRMED" || len(one.Data.Photos) != 2 {
		t.Fatalf("confirmed review = %+v", one.Data)
	}
	for _, x := range []struct{ method, path string }{{http.MethodPatch, r}, {http.MethodPost, r + "/drafts"},
		{http.MethodPost, r + "/drafts/2/confirm"}, {http.MethodDelete, r + "/photos/" + a.PhotoID}} {
		if !strings.Contains(call(owner, "USER", x.method, x.path, map[string]any{}, http.StatusConflict), "REVIEW012") {
			t.Fatalf("%s %s after confirm must answer REVIEW012", x.method, x.path)
		}
	}

	desktopFlow(t, ctx, pool, srv.URL, call, r, id, owner, stranger, adminID)
	conceptFlow(t, ctx, pool, api, svc, call, owner, adminID)
	sponsorFlow(t, ctx, pool, svc, call, owner, adminID)
	sponsorTemplateFlow(t, ctx, pool, call, owner, adminID)

	/* No secret anywhere, and a generation a stopped process left running is closed at the next start. */
	all := call(owner, "USER", http.MethodGet, r+"/drafts/2", nil, http.StatusOK) + call(owner, "USER", http.MethodGet, r, nil, http.StatusOK)
	mustNotLeak(t, "responses", all, itKey, itToken)
	mustNotLeak(t, "logs", logs(), itKey, itToken)
	for _, table := range []string{"yu_review", "yu_review_photo", "yu_review_draft", "yu_llm_call"} {
		mustNotLeak(t, table, tableText(t, ctx, pool, table), itKey, itToken)
	}
	if _, err := pool.Exec(ctx, `UPDATE yu_review SET drafting_yn = 'Y' WHERE review_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := CloseInterrupted(ctx, pool, false, afterNow()); err != nil {
		t.Fatal(err)
	}
	var drafting, reason string
	if err := pool.QueryRow(ctx, `SELECT drafting_yn, draft_error FROM yu_review WHERE review_id = $1`, id).Scan(&drafting, &reason); err != nil ||
		drafting != "N" || reason == "" {
		t.Fatalf("interrupted generation = %q %q %v", drafting, reason, err)
	}
}

/* callTrail is the review.draft calls in order as feature:backend:status. */
func callTrail(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(feature || ':' || backend || ':' || status, ',' ORDER BY created_at, call_id), '')
		FROM yu_llm_call WHERE feature LIKE 'review.draft.%'`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

/*
thumbFlow checks ?size=thumb and ?size=preview on its own review, so the draft flow keeps its
three photos: a made-up JPEG gives a 640px thumb and a 1280px preview kept next to the original,
the second view serves the kept one, and deleting the photo removes all three files. A photo whose bytes do not decode answers 422.
*/
func thumbFlow(t *testing.T, call userCall, dir, owner, stranger string, broken itPhoto) {
	t.Helper()
	view := strings.TrimPrefix(broken.URL, BasePath)
	if !strings.Contains(call(owner, "USER", http.MethodGet, view+"?size=thumb", nil, http.StatusUnprocessableEntity), "REVIEW022") {
		t.Fatal("a photo that does not decode must answer REVIEW022")
	}
	call(owner, "USER", http.MethodGet, view+"?size=big", nil, http.StatusBadRequest)
	call(stranger, "USER", http.MethodGet, view+"?size=thumb", nil, http.StatusNotFound)

	var one struct {
		Data itReview `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", map[string]any{"storeName": "지어낸 사진 가게", "points": []string{"지어낸 포인트"},
		"menus": itMenus, "conceptId": itSeedConcept}, http.StatusCreated), &one)
	r := "/review/reviews/" + one.Data.ReviewID
	var photos struct {
		Data []itPhoto `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodPost, r+"/photos", []itFile{{"big.jpg", itRealJPEG(2560, 1600)}}, http.StatusCreated), &photos)
	p := photos.Data[0]
	original := filepath.Join(dir, "reviews", one.Data.ReviewID, p.PhotoID)
	thumb := original + ".thumb.jpg"
	preview := original + ".preview.jpg"
	body := call(owner, "USER", http.MethodGet, strings.TrimPrefix(p.URL, BasePath)+"?size=thumb", nil, http.StatusOK)
	cfg, format, err := image.DecodeConfig(strings.NewReader(body))
	if err != nil || format != "jpeg" || cfg.Width != 640 || cfg.Height != 400 {
		t.Fatalf("thumb = %s %dx%d %v", format, cfg.Width, cfg.Height, err)
	}
	kept, err := os.ReadFile(thumb)
	if err != nil || string(kept) != body {
		t.Fatalf("the thumbnail must be kept in storage: %v", err)
	}
	/* The second view serves the kept file: replace it and see the replacement come back. */
	if err := os.WriteFile(thumb, itRealJPEG(10, 10), 0o600); err != nil {
		t.Fatal(err)
	}
	if again := call(owner, "USER", http.MethodGet, strings.TrimPrefix(p.URL, BasePath)+"?size=thumb", nil, http.StatusOK); again == body {
		t.Fatal("the second view must not make the thumbnail again")
	}
	call(stranger, "USER", http.MethodGet, strings.TrimPrefix(p.URL, BasePath)+"?size=thumb", nil, http.StatusNotFound)
	big := call(owner, "USER", http.MethodGet, strings.TrimPrefix(p.URL, BasePath)+"?size=preview", nil, http.StatusOK)
	if cfg, format, err := image.DecodeConfig(strings.NewReader(big)); err != nil || format != "jpeg" || cfg.Width != 1280 || cfg.Height != 800 {
		t.Fatalf("preview = %s %dx%d %v", format, cfg.Width, cfg.Height, err)
	}
	if kept, err := os.ReadFile(preview); err != nil || string(kept) != big {
		t.Fatalf("the preview must be kept in storage: %v", err)
	}
	call(owner, "USER", http.MethodDelete, r+"/photos/"+p.PhotoID, nil, http.StatusOK)
	for _, f := range []string{original, thumb, preview} {
		if _, err := os.Stat(f); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s must be gone with the photo: %v", filepath.Base(f), err)
		}
	}
}

/* itRealJPEG is a flat made-up picture that decodes, unlike the header-only itJPEG. */
func itRealJPEG(w, h int) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		panic(err)
	}
	return b.Bytes()
}
