package reviews

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* confirmed makes a made-up review with two photos and confirms its first generated draft. */
func confirmed(t *testing.T, e env, sponsored string) Review {
	t.Helper()
	ctx := context.Background()
	r := create(t, e, sponsored)
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes), part("noodle.png", pngBytes))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); err != nil {
		t.Fatal(err)
	}
	return r
}

func hexSum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func TestParseStatuses(t *testing.T) {
	for raw, want := range map[string]string{"": "", "CONFIRMED,SAVED": "CONFIRMED|SAVED", " SAVED , SAVED,": "SAVED"} {
		got, err := ParseStatuses(raw)
		if err != nil || strings.Join(got, "|") != want {
			t.Errorf("%q = %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"confirmed", "CONFIRMED,DONE", "SAVED;CONFIRMED", "DRAFT"} {
		var re *response.Error
		if _, err := ParseStatuses(raw); !errors.As(err, &re) || re.Status != http.StatusBadRequest || re.Fields["status"] == "" {
			t.Errorf("%q = %v, want 400 on status", raw, err)
		}
	}
}

func TestListFiltersByStatus(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	done := confirmed(t, e, "N")
	open := create(t, e, "N")
	other := confirmed(t, e, "N")
	e.store.reviews[other.ReviewID].OwnerUserID = stranger.ID

	ids := func(a Actor, statuses ...string) string {
		list, err := e.svc.List(ctx, a, statuses)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range list {
			out = append(out, r.ReviewID)
		}
		return strings.Join(out, ",")
	}
	if got := ids(owner, StatusConfirmed, StatusSaved); got != done.ReviewID {
		t.Fatalf("owner CONFIRMED,SAVED = %s", got)
	}
	if got := ids(owner, StatusUploaded); got != open.ReviewID {
		t.Fatalf("owner UPLOADED = %s", got)
	}
	if got := ids(owner); !strings.Contains(got, done.ReviewID) || !strings.Contains(got, open.ReviewID) || strings.Contains(got, other.ReviewID) {
		t.Fatalf("owner unfiltered = %s", got)
	}
	if got := ids(admin, StatusConfirmed); !strings.Contains(got, done.ReviewID) || !strings.Contains(got, other.ReviewID) || strings.Contains(got, open.ReviewID) {
		t.Fatalf("admin CONFIRMED = %s", got)
	}
}

func TestExportGivesTheConfirmedDraftAndPhotoSums(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := create(t, e, "Y")
	if _, err := e.svc.Export(ctx, owner, r.ReviewID); code(t, err) != "REVIEW028" {
		t.Fatal("an unconfirmed review must answer REVIEW028")
	}
	r = confirmed(t, e, "Y")
	if _, err := e.svc.Export(ctx, stranger, r.ReviewID); code(t, err) != "REVIEW009" {
		t.Fatal("someone else's review must not be found")
	}
	/* A photo uploaded before sums were kept gets one at its first export. */
	e.store.photos[r.ReviewID][1].SHA256 = nil

	x, err := e.svc.Export(ctx, owner, r.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	if x.Status != StatusConfirmed || x.Draft.Version != 1 || x.Draft.Title != "지어낸 후기" || x.SponsoredYn != "Y" ||
		x.SponsorText != nil || x.Sponsor != nil || !x.SponsorInDraft || x.SponsorCode == nil ||
		x.Draft.Blocks[0].Code != madeUpClean || len(x.Menus) != 1 || x.Menus[0].Name != "가상 국수" ||
		x.Place != nil {
		t.Fatalf("export = %+v", x)
	}
	want := []struct {
		name, ct string
		data     []byte
	}{{"01_front.jpg", "image/jpeg", jpegBytes}, {"02_noodle.png", "image/png", pngBytes}}
	if len(x.Photos) != len(want) {
		t.Fatalf("photos = %+v", x.Photos)
	}
	for i, w := range want {
		p := x.Photos[i]
		stored, err := e.files.Get(ctx, "reviews/"+r.ReviewID+"/"+p.PhotoID)
		if err != nil {
			t.Fatal(err)
		}
		if p.FileName != w.name || p.ContentType != w.ct || p.ByteSize != int64(len(w.data)) || p.SortOrder != i+1 ||
			p.SHA256 != hexSum(w.data) || p.SHA256 != hexSum(stored) ||
			p.URL != "/api/v1/yuunnmy/review/reviews/"+r.ReviewID+"/photos/"+p.PhotoID {
			t.Fatalf("photo %d = %+v", i, p)
		}
	}
	if kept := e.store.photos[r.ReviewID][1].SHA256; kept == nil || *kept != hexSum(pngBytes) {
		t.Fatal("the sum made at export must be kept")
	}

	plain := confirmed(t, e, "N")
	if x, err := e.svc.Export(ctx, admin, plain.ReviewID); err != nil || x.SponsoredYn != "N" || x.SponsorText != nil || x.SponsorInDraft || x.SponsorCode != nil {
		t.Fatalf("unsponsored export as admin = %+v, %v", x, err)
	}
}

func TestSaveResultsMoveToSavedAndKeepFailures(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	open := create(t, e, "N")
	report := func(id string, in SaveResultInput) (SaveResult, error) { return e.svc.ReportSave(ctx, owner, id, in) }
	saved := SaveResultInput{DraftVersion: 1, Result: ResultSaved, AppVersion: "0.1.0"}

	for name, c := range map[string]struct {
		in    SaveResultInput
		field string
	}{
		"no version":        {SaveResultInput{Result: ResultSaved, AppVersion: "0.1.0"}, "draftVersion"},
		"unknown result":    {SaveResultInput{DraftVersion: 1, Result: "saved", AppVersion: "0.1.0"}, "result"},
		"error on SAVED":    {SaveResultInput{DraftVersion: 1, Result: ResultSaved, Error: str("x"), AppVersion: "0.1.0"}, "error"},
		"long error":        {SaveResultInput{DraftVersion: 1, Result: ResultFailed, Error: str(strings.Repeat("가", MaxSaveError+1)), AppVersion: "1"}, "error"},
		"no app version":    {SaveResultInput{DraftVersion: 1, Result: ResultFailed}, "appVersion"},
		"spaced app":        {SaveResultInput{DraftVersion: 1, Result: ResultFailed, AppVersion: "0.1 beta"}, "appVersion"},
		"long app version":  {SaveResultInput{DraftVersion: 1, Result: ResultFailed, AppVersion: strings.Repeat("1", MaxAppVersion+1)}, "appVersion"},
		"leading separator": {SaveResultInput{DraftVersion: 1, Result: ResultFailed, AppVersion: "-1"}, "appVersion"},
	} {
		var re *response.Error
		if _, err := report(open.ReviewID, c.in); !errors.As(err, &re) || re.Status != http.StatusBadRequest || re.Fields[c.field] == "" {
			t.Errorf("%s = %v, want 400 on %s", name, err, c.field)
		}
	}
	if _, err := report(open.ReviewID, saved); code(t, err) != "REVIEW028" {
		t.Fatal("an unconfirmed review must answer REVIEW028")
	}

	r := confirmed(t, e, "N")
	if _, err := e.svc.ReportSave(ctx, stranger, r.ReviewID, saved); code(t, err) != "REVIEW009" {
		t.Fatal("someone else's review must not be found")
	}
	if _, err := report(r.ReviewID, SaveResultInput{DraftVersion: 2, Result: ResultSaved, AppVersion: "0.1.0"}); code(t, err) != "REVIEW029" {
		t.Fatal("another version must answer REVIEW029")
	}
	failed, err := report(r.ReviewID, SaveResultInput{DraftVersion: 1, Result: ResultFailed, AppVersion: "0.1.0",
		Error: str("편집기 오류\n https://blog.example.test/made-up/123 열기 실패, 문의 made.up@example.test\t")})
	if err != nil {
		t.Fatal(err)
	}
	if failed.ReviewStatus != StatusConfirmed || failed.Error == nil || *failed.Error != "편집기 오류 [주소] 열기 실패, 문의 [이메일]" {
		t.Fatalf("failed = %+v %q", failed, *failed.Error)
	}
	if got, _ := e.svc.Get(ctx, owner, r.ReviewID); got.Status != StatusConfirmed {
		t.Fatalf("FAILED must keep the status: %s", got.Status)
	}

	for i := 0; i < 2; i++ {
		res, err := report(r.ReviewID, saved)
		if err != nil || res.ReviewStatus != StatusSaved || res.Error != nil || res.ResultID == "" {
			t.Fatalf("save %d = %+v, %v", i, res, err)
		}
	}
	if res, err := report(r.ReviewID, SaveResultInput{DraftVersion: 1, Result: ResultFailed, AppVersion: "0.1.0"}); err != nil ||
		res.ReviewStatus != StatusSaved {
		t.Fatalf("a later failure keeps SAVED: %+v, %v", res, err)
	}
	if len(e.store.results) != 4 {
		t.Fatalf("every report is kept: %d", len(e.store.results))
	}
	if x, err := e.svc.Export(ctx, owner, r.ReviewID); err != nil || x.Status != StatusSaved {
		t.Fatalf("a SAVED review still exports: %+v, %v", x, err)
	}
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{Points: &[]string{"x"}}); code(t, err) != "REVIEW012" {
		t.Fatal("a SAVED review must not change")
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("a.jpg", jpegBytes))); code(t, err) != "REVIEW012" {
		t.Fatal("a SAVED review takes no photo")
	}
	if _, err := e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: "x"}); code(t, err) != "REVIEW012" {
		t.Fatal("a SAVED review's draft must not change")
	}
}

func TestCleanSaveErrorHidesAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"열기 실패 blog.example.test/made-up/123":         "열기 실패 [주소]",
		"m.blog.example.test/made-up 응답 없음":           "[주소] 응답 없음",
		"오류(blog.example.test/made-up/9)":             "오류([주소]",
		"https://blog.example.test/made-up 실패":        "[주소] 실패",
		"www.example.test 실패":                         "[주소] 실패",
		"문의 made.up@example.test":                     "문의 [이메일]",
		"계정 someone@blog.example.test/x 확인":           "계정 [이메일] 확인",
		"app.v1.2 붙여넣기 실패":                            "app.v1.2 붙여넣기 실패",
		"Playwright 1.49.0 timeout 30000ms exceeded.": "Playwright 1.49.0 timeout 30000ms exceeded.",
		"selector div.se-main-container not found":    "selector div.se-main-container not found",
	} {
		if got := CleanSaveError(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

func TestContentDispositionEncodesTheName(t *testing.T) {
	for name, want := range map[string]string{
		"01_front.jpg":   "attachment; filename*=UTF-8''01_front.jpg",
		"01_외관.jpg":      "attachment; filename*=UTF-8''01_%EC%99%B8%EA%B4%80.jpg",
		"02_a b(1)'.png": "attachment; filename*=UTF-8''02_a%20b%281%29%27.png",
	} {
		if got := ContentDisposition("attachment", name); got != want {
			t.Errorf("%q = %q, want %q", name, got, want)
		}
	}
}

func TestDesktopEndpoints(t *testing.T) {
	e := newEnv(t)
	r := confirmed(t, e, "N")
	router := chi.NewRouter()
	(&Handler{svc: e.svc, members: memberSet{owner.ID: true, stranger.ID: true}}).Routes(router)
	srv := authheader.Optional(router)
	do := func(user, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set(authheader.HeaderUserID, user)
		req.Header.Set(authheader.HeaderUserRole, "USER")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	base := "/reviews/" + r.ReviewID
	if rec := do(owner.ID, http.MethodGet, "/reviews?status=CONFIRMED,NOPE", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad filter = %d %s", rec.Code, rec.Body)
	}
	if rec := do(owner.ID, http.MethodGet, "/reviews?status=CONFIRMED,SAVED", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), r.ReviewID) {
		t.Fatalf("filter = %d %s", rec.Code, rec.Body)
	}
	if rec := do(stranger.ID, http.MethodGet, base+"/export", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("stranger export = %d", rec.Code)
	}
	rec := do(owner.ID, http.MethodGet, base+"/export", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sha256":"`+hexSum(jpegBytes)+`"`) {
		t.Fatalf("export = %d %s", rec.Code, rec.Body)
	}
	photos := e.store.photos[r.ReviewID]
	orig := do(owner.ID, http.MethodGet, base+"/photos/"+photos[0].PhotoID, "")
	if orig.Code != http.StatusOK || orig.Header().Get("Content-Disposition") != "attachment; filename*=UTF-8''01_front.jpg" ||
		!bytes.Equal(orig.Body.Bytes(), jpegBytes) || hexSum(orig.Body.Bytes()) != *photos[0].SHA256 {
		t.Fatalf("original = %d %v", orig.Code, orig.Header())
	}
	if rec := do(stranger.ID, http.MethodGet, base+"/photos/"+photos[0].PhotoID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("stranger original = %d", rec.Code)
	}
	if rec := do(owner.ID, http.MethodPost, base+"/save-results", `{"draftVersion":1,"result":"SAVED","appVersion":"0.1.0"}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"reviewStatus":"SAVED"`) {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}
	if rec := do(owner.ID, http.MethodPost, base+"/save-results", `{"draftVersion":3,"result":"SAVED","appVersion":"0.1.0"}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "REVIEW029") {
		t.Fatalf("mismatch = %d %s", rec.Code, rec.Body)
	}
	if rec := do(owner.ID, http.MethodPost, base+"/save-results", `not json`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad body = %d", rec.Code)
	}
}

/*
TestAPlaceGoesLastInTheDraftAndOutInTheExport: a review with a place gets it as the last block of
its generated draft; the owner may move it; the export carries the review's menus and place and
leaves the draft's place block as it is.
*/
func TestAPlaceGoesLastInTheDraftAndOutInTheExport(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	r := create(t, e, "Y")
	p := blocks.Place{Name: "지어낸 식당", Category: "한식", RoadAddress: "지어낸시 지어낸로 2", Mapx: "1270000000", Mapy: "375000000"}
	raw := []byte(`{"name":"지어낸 식당","category":"한식","roadAddress":"지어낸시 지어낸로 2","mapx":"1270000000","mapy":"375000000"}`)
	if _, err := e.svc.Update(ctx, owner, r.ReviewID, Input{Place: raw}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", jpegBytes))); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	d, err := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if last := d.Blocks[len(d.Blocks)-1]; !reflect.DeepEqual(last, p.Block()) || !strings.Contains(e.gen.reqs[0].Prompt, "지도에서 고른 장소 지어낸 식당, 지어낸시 지어낸로 2") ||
		e.gen.reqs[0].WebSearch == 0 {
		t.Fatalf("draft = %+v", d.Blocks)
	}
	moved := []blocks.Block{d.Blocks[1], {Type: blocks.TypePlace, Name: "바꾼 이름"}, d.Blocks[2]}
	d, err = e.svc.UpdateDraft(ctx, owner, r.ReviewID, 1, DraftInput{Title: d.Title, Blocks: moved})
	if err != nil || len(d.Blocks) != 4 || !reflect.DeepEqual(d.Blocks[2], p.Block()) {
		t.Fatalf("the owner moves the place, the server fills it: %+v, %v", d.Blocks, err)
	}
	if _, err := e.svc.Confirm(ctx, owner, r.ReviewID, 1); err != nil {
		t.Fatal(err)
	}
	x, err := e.svc.Export(ctx, owner, r.ReviewID)
	if err != nil || x.Place == nil || *x.Place != p || len(x.Menus) != 1 || !reflect.DeepEqual(x.Draft.Blocks[2], p.Block()) {
		t.Fatalf("export = %+v, %v", x, err)
	}
}
