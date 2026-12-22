package app

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/* A made-up site template and the code it makes: sponsor.example.test is no real site. */
const (
	itTemplate = `<a href="https://sponsor.example.test/go/{{code}}"><img src="https://sponsor.example.test/t.php?code={{code}}&amp;v=1"></a>`
	itMerged   = `<a href="https://sponsor.example.test/go/MADEUP-IT" target="_blank" rel="noopener noreferrer">` +
		`<img src="https://sponsor.example.test/t.php?code=MADEUP-IT&amp;v=1"></a>`
)

/*
sponsorTemplateFlow is the sponsor templates against Postgres: only an admin registers, edits and
turns them off, only members list the live ones, a review merges a template with a code value or
takes a paste (never both), and editing or turning off the template keeps the review's code.
*/
func sponsorTemplateFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, call userCall, owner, adminID string) {
	t.Helper()
	const outsider = "01JITNOTMEMBER000000000000"
	tmpl := map[string]any{"name": "지어낸 사이트", "html": itTemplate, "codeHint": "캠페인 화면의 코드"}
	call(owner, "USER", http.MethodPost, "/review/admin/sponsor-templates", tmpl, http.StatusForbidden)
	call(owner, "USER", http.MethodGet, "/review/admin/sponsor-templates", nil, http.StatusForbidden)
	call(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsor-templates",
		map[string]any{"name": "지어낸 사이트", "html": `<a href="https://{{code}}.example.test/">x</a>`}, http.StatusBadRequest)
	var made struct {
		Data struct {
			TemplateID string `json:"templateId"`
		} `json:"data"`
	}
	decode(t, call(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsor-templates", tmpl, http.StatusCreated), &made)
	id := made.Data.TemplateID
	call(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsor-templates", tmpl, http.StatusConflict)

	call("", "", http.MethodGet, "/review/sponsor-templates", nil, http.StatusUnauthorized)
	call(outsider, "USER", http.MethodGet, "/review/sponsor-templates", nil, http.StatusForbidden)
	var list struct {
		Data []map[string]any `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodGet, "/review/sponsor-templates", nil, http.StatusOK), &list)
	if len(list.Data) != 1 || list.Data[0]["templateId"] != id || list.Data[0]["html"] != nil {
		t.Fatalf("members list the live template without its HTML: %+v", list.Data)
	}

	type itReview struct {
		ReviewID            string  `json:"reviewId"`
		SponsoredYn         string  `json:"sponsoredYn"`
		SponsorCode         *string `json:"sponsorCode"`
		SponsorTemplateID   *string `json:"sponsorTemplateId"`
		SponsorCodeValue    *string `json:"sponsorCodeValue"`
		SponsorTemplateName *string `json:"sponsorTemplateName"`
	}
	var r struct {
		Data itReview `json:"data"`
	}
	review := func(extra map[string]any) map[string]any {
		b := map[string]any{"storeName": "지어낸 국수", "points": []string{"가상 국수"}, "menus": itMenus, "conceptId": itSeedConcept}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	for _, bad := range []map[string]any{
		{"sponsorTemplateId": id, "sponsorCodeValue": "MADEUP-IT", "sponsorCode": itSponsorCode},
		{"sponsorTemplateId": id},
		{"sponsorTemplateId": id, "sponsorCodeValue": `a"b`},
		{"sponsorTemplateId": id, "sponsorCodeValue": "a<b"},
		{"sponsorTemplateId": id, "sponsorCodeValue": "a&v=2"},
		{"sponsorTemplateId": id, "sponsorCodeValue": "javascript:x"},
	} {
		call(owner, "USER", http.MethodPost, "/review/reviews", review(bad), http.StatusBadRequest)
	}
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", review(map[string]any{"sponsorTemplateId": id, "sponsorCodeValue": "MADEUP-IT"}),
		http.StatusCreated), &r)
	if r.Data.SponsorCode == nil || *r.Data.SponsorCode != itMerged || r.Data.SponsoredYn != "Y" || r.Data.SponsorCodeValue == nil ||
		r.Data.SponsorTemplateName == nil || *r.Data.SponsorTemplateName != "지어낸 사이트" {
		t.Fatalf("merged review = %+v", r.Data)
	}
	path := "/review/reviews/" + r.Data.ReviewID

	/* The template is edited, then turned off: the review's code stays. */
	edited := map[string]any{"name": "지어낸 사이트", "html": `<a href="https://sponsor.example.test/new/{{code}}">x</a>`}
	call(adminID, "ADMIN", http.MethodPut, "/review/admin/sponsor-templates/"+id, edited, http.StatusOK)
	call(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsor-templates/"+id+"/disable", nil, http.StatusOK)
	decode(t, call(owner, "USER", http.MethodGet, path, nil, http.StatusOK), &r)
	if r.Data.SponsorCode == nil || *r.Data.SponsorCode != itMerged {
		t.Fatalf("a template change must not touch the review's code: %+v", r.Data)
	}
	decode(t, call(owner, "USER", http.MethodGet, "/review/sponsor-templates", nil, http.StatusOK), &list)
	if len(list.Data) != 0 {
		t.Fatalf("a turned-off template is not listed: %+v", list.Data)
	}
	call(owner, "USER", http.MethodPatch, path, map[string]any{"sponsorTemplateId": id, "sponsorCodeValue": "MADEUP-2"}, http.StatusBadRequest)

	/* A paste replaces the template fields; clearing clears the one code. */
	decode(t, call(owner, "USER", http.MethodPatch, path, map[string]any{"sponsorCode": itSponsorCode}, http.StatusOK), &r)
	if r.Data.SponsorCode == nil || *r.Data.SponsorCode != itSponsorClean || r.Data.SponsorTemplateID != nil || r.Data.SponsorCodeValue != nil {
		t.Fatalf("paste = %+v", r.Data)
	}
	var tid, val *string
	if err := pool.QueryRow(ctx, `SELECT sponsor_template_id, sponsor_code_value FROM yu_review WHERE review_id = $1`, r.Data.ReviewID).
		Scan(&tid, &val); err != nil || tid != nil || val != nil {
		t.Fatalf("a paste empties the template columns: %v %v %v", tid, val, err)
	}
	decode(t, call(owner, "USER", http.MethodPatch, path, map[string]any{"sponsorCode": nil}, http.StatusOK), &r)
	if r.Data.SponsorCode != nil || r.Data.SponsoredYn != "N" {
		t.Fatalf("cleared = %+v", r.Data)
	}
}

/*
TestIntegrationSponsorTemplateMigration migrates to 00018 with a review in it, checks that 00019
adds yu_review_sponsor_template (live names unique, a placeholder required), the review's two
columns with their foreign key and pair CHECK, and the members' policy row, that down removes them
all, and that up runs again.
*/
func TestIntegrationSponsorTemplateMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_sponsor_template")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 18); err != nil {
		t.Fatal(err)
	}
	const review = "01JITSPONSORTEMPLATE000001"
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ($1, 'u', '지어낸')`, review); err != nil {
		t.Fatal(err)
	}
	count := func(q string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const (
		tables   = `SELECT count(*) FROM information_schema.tables WHERE table_name = 'yu_review_sponsor_template'`
		columns  = `SELECT count(*) FROM information_schema.columns WHERE table_name = 'yu_review' AND column_name IN ('sponsor_template_id', 'sponsor_code_value')`
		policies = `SELECT count(*) FROM yu_access_policy WHERE policy_id = '01jyuunnmypolicysptmpl0000'
			AND path_pattern = '/api/v1/yuunnmy/review/sponsor-templates/**' AND access_level = 'SERVICE_MEMBER'`
	)
	insert := func(id, name, html, use string) error {
		_, err := pool.Exec(ctx, `INSERT INTO yu_review_sponsor_template (template_id, name, html, use_yn) VALUES ($1, $2, $3, $4)`, id, name, html, use)
		return err
	}
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 19); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if count(tables) != 1 || count(columns) != 2 || count(policies) != 1 {
			t.Fatalf("up %d: table %d columns %d policy %d", round, count(tables), count(columns), count(policies))
		}
		if err := insert("01JITTEMPLATE0000000000001", "지어낸 사이트", itTemplate, "Y"); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if insert("01JITTEMPLATE0000000000002", "지어낸 사이트", itTemplate, "Y") == nil {
			t.Fatalf("up %d: two live templates cannot share a name", round)
		}
		if err := insert("01JITTEMPLATE0000000000003", "지어낸 사이트", itTemplate, "N"); err != nil {
			t.Fatalf("up %d: a turned-off one may share it: %v", round, err)
		}
		if insert("01JITTEMPLATE0000000000004", "다른 사이트", `<a href="https://sponsor.example.test/">x</a>`, "Y") == nil {
			t.Fatalf("up %d: a template needs {{code}}", round)
		}
		set := func(tid, val, code any) error {
			_, err := pool.Exec(ctx, `UPDATE yu_review SET sponsor_template_id = $2, sponsor_code_value = $3, sponsor_code_html = $4 WHERE review_id = $1`,
				review, tid, val, code)
			return err
		}
		if err := set("01JITTEMPLATE0000000000001", "MADEUP-IT", itMerged); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		for _, bad := range [][3]any{{"01JITTEMPLATE0000000000001", nil, itMerged}, {nil, "MADEUP-IT", itMerged},
			{"01JITTEMPLATE0000000000001", "MADEUP-IT", nil}, {"01JITNOTEMPLATE00000000000", "MADEUP-IT", itMerged}} {
			if set(bad[0], bad[1], bad[2]) == nil {
				t.Fatalf("up %d: %v must be refused", round, bad)
			}
		}
		if _, err := p.DownTo(ctx, 18); err != nil {
			t.Fatalf("00019 must go down cleanly: %v", err)
		}
		if count(tables) != 0 || count(columns) != 0 || count(policies) != 0 {
			t.Fatalf("down %d: something is left", round)
		}
		var code *string
		if err := pool.QueryRow(ctx, `SELECT sponsor_code_html FROM yu_review WHERE review_id = $1`, review).Scan(&code); err != nil ||
			code == nil || *code != itMerged {
			t.Fatalf("down %d: the review keeps its code: %v %v", round, code, err)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review SET sponsor_code_html = NULL WHERE review_id = $1`, review); err != nil {
			t.Fatal(err)
		}
	}
}
