package app

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
)

type itExport struct {
	Status         string  `json:"status"`
	SponsoredYn    string  `json:"sponsoredYn"`
	SponsorText    *string `json:"sponsorText"`
	SponsorInDraft bool    `json:"sponsorInDraft"`
	Menus          []struct {
		Name string `json:"name"`
	} `json:"menus"`
	Place *struct {
		Name string `json:"name"`
		Mapx string `json:"mapx"`
	} `json:"place"`
	Draft struct {
		Version int       `json:"version"`
		Title   string    `json:"title"`
		Blocks  []itBlock `json:"blocks"`
	} `json:"draft"`
	Photos []struct {
		PhotoID     string `json:"photoId"`
		FileName    string `json:"fileName"`
		ContentType string `json:"contentType"`
		ByteSize    int64  `json:"byteSize"`
		SHA256      string `json:"sha256"`
		URL         string `json:"url"`
	} `json:"photos"`
}

/*
desktopFlow is the desktop app's side on the review reviewFlow confirmed (sponsored, photos
01_a.jpg and 02_b.png, draft 1): the status filter, export, the original downloads against the
exported sums, and save reports through FAILED, SAVED and a stale version. One photo's sum is
cleared first, as for a photo uploaded before 00006, so export computes and keeps it.
*/
func desktopFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, base string, call userCall, r, id, owner, stranger, adminID string) {
	t.Helper()
	var kept int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_review_photo WHERE review_id = $1 AND sha256 IS NOT NULL`, id).Scan(&kept); err != nil || kept != 2 {
		t.Fatalf("sums kept at upload = %d %v", kept, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE yu_review_photo SET sha256 = NULL WHERE review_id = $1 AND sort_order = 2`, id); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(call(owner, "USER", http.MethodGet, "/review/reviews?status=CONFIRMED,SAVED", nil, http.StatusOK), id) {
		t.Fatal("the confirmed review must be listed under CONFIRMED,SAVED")
	}
	if strings.Contains(call(owner, "USER", http.MethodGet, "/review/reviews?status=UPLOADED,DRAFTED", nil, http.StatusOK), id) {
		t.Fatal("the confirmed review must not be listed under UPLOADED,DRAFTED")
	}
	call(owner, "USER", http.MethodGet, "/review/reviews?status=DONE", nil, http.StatusBadRequest)
	call(stranger, "USER", http.MethodGet, r+"/export", nil, http.StatusNotFound)

	var x struct {
		Data itExport `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodGet, r+"/export", nil, http.StatusOK), &x)
	if x.Data.Status != "CONFIRMED" || x.Data.Draft.Version != 1 || x.Data.SponsoredYn != "Y" || !x.Data.SponsorInDraft ||
		x.Data.SponsorText != nil || len(x.Data.Photos) != 2 || x.Data.Photos[0].FileName != "01_a.jpg" || x.Data.Photos[1].FileName != "02_b.png" ||
		len(x.Data.Menus) != 1 || x.Data.Menus[0].Name != "가상 국수" || x.Data.Place == nil || x.Data.Place.Mapx != "1270000000" {
		t.Fatalf("export = %+v", x.Data)
	}
	for _, p := range x.Data.Photos {
		req, _ := http.NewRequest(http.MethodGet, base+p.URL, nil)
		req.Header.Set(authheader.HeaderUserID, owner)
		req.Header.Set(authheader.HeaderUserRole, "USER")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		sum := sha256.Sum256(body)
		if resp.StatusCode != http.StatusOK || hex.EncodeToString(sum[:]) != p.SHA256 || int64(len(body)) != p.ByteSize ||
			resp.Header.Get("Content-Type") != p.ContentType ||
			resp.Header.Get("Content-Disposition") != "attachment; filename*=UTF-8''"+p.FileName {
			t.Fatalf("download %s = %d %v", p.FileName, resp.StatusCode, resp.Header)
		}
	}
	call(stranger, "USER", http.MethodGet, r+"/photos.zip", nil, http.StatusNotFound)
	zipBody := call(owner, "USER", http.MethodGet, r+"/photos.zip", nil, http.StatusOK)
	zr, err := zip.NewReader(strings.NewReader(zipBody), int64(len(zipBody)))
	/* The review is sponsored (it has a code), so 00_협찬코드.html comes first and the originals follow. */
	if err != nil || len(zr.File) != len(x.Data.Photos)+1 || zr.File[0].Name != "00_협찬코드.html" {
		t.Fatalf("photos.zip = %v %d entries", err, len(zr.File))
	}
	sums := map[string]bool{}
	for _, p := range x.Data.Photos {
		sums[p.SHA256] = true
	}
	for i, f := range zr.File[1:] {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(rc)
		_ = rc.Close()
		sum := sha256.Sum256(body)
		if !strings.HasPrefix(f.Name, fmt.Sprintf("%02d_", i+1)) || !sums[hex.EncodeToString(sum[:])] {
			t.Fatalf("photos.zip entry %d %s does not hold an original", i, f.Name)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_review_photo WHERE review_id = $1 AND sha256 IS NOT NULL`, id).Scan(&kept); err != nil || kept != 2 {
		t.Fatalf("the sum made at export must be kept: %d %v", kept, err)
	}

	save := func(user, role string, body map[string]any, want int) string {
		return call(user, role, http.MethodPost, r+"/save-results", body, want)
	}
	ok := map[string]any{"draftVersion": 1, "result": "SAVED", "appVersion": "0.1.0"}
	save(stranger, "USER", ok, http.StatusNotFound)
	save(owner, "USER", map[string]any{"draftVersion": 1, "result": "DONE", "appVersion": "0.1.0"}, http.StatusBadRequest)
	if !strings.Contains(save(owner, "USER", map[string]any{"draftVersion": 2, "result": "SAVED", "appVersion": "0.1.0"}, http.StatusConflict), "REVIEW029") {
		t.Fatal("a version that is not the confirmed one must answer REVIEW029")
	}
	if !strings.Contains(save(owner, "USER", map[string]any{"draftVersion": 1, "result": "FAILED", "appVersion": "0.1.0",
		"error": "붙여넣기 실패 https://blog.example.test/made-up"}, http.StatusOK), `"reviewStatus":"CONFIRMED"`) {
		t.Fatal("FAILED must keep CONFIRMED")
	}
	for i := 0; i < 2; i++ {
		if !strings.Contains(save(owner, "USER", ok, http.StatusOK), `"reviewStatus":"SAVED"`) {
			t.Fatalf("save %d must leave the review SAVED", i)
		}
	}
	if !strings.Contains(call(owner, "USER", http.MethodGet, "/review/reviews?status=SAVED", nil, http.StatusOK), id) {
		t.Fatal("the saved review must be listed under SAVED")
	}
	decode(t, call(adminID, "ADMIN", http.MethodGet, r+"/export", nil, http.StatusOK), &x)
	if x.Data.Status != "SAVED" {
		t.Fatalf("export after save = %+v", x.Data)
	}
	if !strings.Contains(call(owner, "USER", http.MethodPatch, r, map[string]any{"points": []string{"x"}}, http.StatusConflict), "REVIEW012") {
		t.Fatal("a SAVED review must not change")
	}

	var rows, saved, failed int
	var reason string
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE result = 'SAVED'), count(*) FILTER (WHERE result = 'FAILED'),
			coalesce(max(error_message), '') FROM yu_review_save_result WHERE review_id = $1`, id).Scan(&rows, &saved, &failed, &reason); err != nil {
		t.Fatal(err)
	}
	if rows != 3 || saved != 2 || failed != 1 || reason != "붙여넣기 실패 [주소]" {
		t.Fatalf("save results = %d %d %d %q", rows, saved, failed, reason)
	}
}
