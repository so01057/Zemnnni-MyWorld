package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/*
Made-up site templates and the codes they make: sponsor.example.test is no real site. itOldTemplate is
what templates were before 00022, with a place for a code value, and itMerged a review's code from it.
*/
const (
	itTemplate         = `<a href="https://sponsor.example.test/go/x"><img src="https://sponsor.example.test/t.php?code=MADEUP&amp;v=1"></a>`
	itTemplateFiltered = `<a href="https://sponsor.example.test/go/x" target="_blank" rel="noopener noreferrer">` +
		`<img src="https://sponsor.example.test/t.php?code=MADEUP&amp;v=1"></a>`
	itOldTemplate = `<a href="https://sponsor.example.test/go/{{code}}"><img src="https://sponsor.example.test/t.php?code={{code}}&amp;v=1"></a>`
	/* itEscapedTemplate has {{code}} only once it is filtered: its braces are character references. */
	itEscapedTemplate = `<a href="https://sponsor.example.test/go/&#123;&#123;code&#125;&#125;">x</a>`
	itMerged          = `<a href="https://sponsor.example.test/go/MADEUP-IT" target="_blank" rel="noopener noreferrer">` +
		`<img src="https://sponsor.example.test/t.php?code=MADEUP-IT&amp;v=1"></a>`
)

/*
sponsorTemplateFlow is the sponsor templates against Postgres: only an admin registers, edits and
turns them off, only members list the live ones, a review takes a template's HTML or a paste (never
both), editing or turning off the template keeps the review's code, and HTML that holds {{code}},
written as character references too, is refused in a template and in a live one left from before.
*/
func sponsorTemplateFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, call userCall, owner, adminID string) {
	t.Helper()
	const outsider = "01JITNOTMEMBER000000000000"
	tmpl := map[string]any{"name": "지어낸 사이트", "html": itTemplate}
	call(owner, "USER", http.MethodPost, "/review/admin/sponsor-templates", tmpl, http.StatusForbidden)
	call(owner, "USER", http.MethodGet, "/review/admin/sponsor-templates", nil, http.StatusForbidden)
	/* refused calls path and checks that the 400 is on field. */
	refused := func(user, role, method, path string, body any, field string) {
		t.Helper()
		var bad struct {
			Errors map[string]string `json:"errors"`
		}
		decode(t, call(user, role, method, path, body, http.StatusBadRequest), &bad)
		if !strings.Contains(bad.Errors[field], "{{code}}") {
			t.Fatalf("%s %s = %+v, want {{code}} in errors.%s", method, path, bad.Errors, field)
		}
	}
	for _, html := range []string{itOldTemplate, itEscapedTemplate} {
		refused(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsor-templates", map[string]any{"name": "지어낸 사이트", "html": html}, "html")
	}
	var made struct {
		Data struct {
			TemplateID string `json:"templateId"`
		} `json:"data"`
	}
	decode(t, call(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsor-templates", tmpl, http.StatusCreated), &made)
	id := made.Data.TemplateID
	call(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsor-templates", tmpl, http.StatusConflict)
	for _, html := range []string{itOldTemplate, itEscapedTemplate} {
		refused(adminID, "ADMIN", http.MethodPut, "/review/admin/sponsor-templates/"+id, map[string]any{"name": "지어낸 사이트", "html": html}, "html")
	}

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
		{"sponsorTemplateId": id, "sponsorCode": itSponsorCode},
		{"sponsorCodeValue": "MADEUP-IT"},
		{"sponsorTemplateId": "01JITNOTEMPLATE00000000000"},
	} {
		call(owner, "USER", http.MethodPost, "/review/reviews", review(bad), http.StatusBadRequest)
	}
	/* fromTemplate checks a review made from the template, in the response and in its row. */
	fromTemplate := func(what string) {
		t.Helper()
		if r.Data.SponsorCode == nil || *r.Data.SponsorCode != itTemplateFiltered || r.Data.SponsoredYn != "Y" || r.Data.SponsorCodeValue != nil ||
			r.Data.SponsorTemplateID == nil || *r.Data.SponsorTemplateID != id ||
			r.Data.SponsorTemplateName == nil || *r.Data.SponsorTemplateName != "지어낸 사이트" {
			t.Fatalf("%s = %+v", what, r.Data)
		}
		var tid, val, code *string
		if err := pool.QueryRow(ctx, `SELECT sponsor_template_id, sponsor_code_value, sponsor_code_html FROM yu_review WHERE review_id = $1`, r.Data.ReviewID).
			Scan(&tid, &val, &code); err != nil || tid == nil || *tid != id || val != nil || code == nil || *code != itTemplateFiltered {
			t.Fatalf("%s: the row = %v %v %v %v", what, tid, val, code, err)
		}
	}
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", review(map[string]any{"sponsorTemplateId": id}), http.StatusCreated), &r)
	fromTemplate("a review from the template alone")
	path := "/review/reviews/" + r.Data.ReviewID

	/* A paste replaces the template, a PATCH with the template alone replaces the paste. */
	r.Data = itReview{}
	decode(t, call(owner, "USER", http.MethodPatch, path, map[string]any{"sponsorCode": itSponsorCode}, http.StatusOK), &r)
	if r.Data.SponsorCode == nil || *r.Data.SponsorCode != itSponsorClean || r.Data.SponsorTemplateID != nil {
		t.Fatalf("paste over a template = %+v", r.Data)
	}
	r.Data = itReview{}
	decode(t, call(owner, "USER", http.MethodPatch, path, map[string]any{"sponsorTemplateId": id}, http.StatusOK), &r)
	fromTemplate("a PATCH with the template alone")
	/* The old screens send a code value too: it is ignored, even one the old rules refused. */
	r.Data = itReview{}
	decode(t, call(owner, "USER", http.MethodPatch, path, map[string]any{"sponsorTemplateId": id, "sponsorCodeValue": "a<b"}, http.StatusOK), &r)
	fromTemplate("a PATCH with the old code value")

	/* The template is edited, then turned off: the review's code stays. */
	edited := map[string]any{"name": "지어낸 사이트", "html": `<a href="https://sponsor.example.test/new">x</a>`}
	call(adminID, "ADMIN", http.MethodPut, "/review/admin/sponsor-templates/"+id, edited, http.StatusOK)
	call(adminID, "ADMIN", http.MethodPost, "/review/admin/sponsor-templates/"+id+"/disable", nil, http.StatusOK)
	decode(t, call(owner, "USER", http.MethodGet, path, nil, http.StatusOK), &r)
	if r.Data.SponsorCode == nil || *r.Data.SponsorCode != itTemplateFiltered {
		t.Fatalf("a template change must not touch the review's code: %+v", r.Data)
	}
	decode(t, call(owner, "USER", http.MethodGet, "/review/sponsor-templates", nil, http.StatusOK), &list)
	if len(list.Data) != 0 {
		t.Fatalf("a turned-off template is not listed: %+v", list.Data)
	}
	call(owner, "USER", http.MethodPatch, path, map[string]any{"sponsorTemplateId": id}, http.StatusBadRequest)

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

	/* A server from before T-139a can leave a live template with {{code}} after 00022: picking it is 400. */
	const leftID = "01JITTEMPLATE0000000000021"
	for _, html := range []string{itOldTemplate, itEscapedTemplate} {
		if _, err := pool.Exec(ctx, `INSERT INTO yu_review_sponsor_template (template_id, name, html, use_yn) VALUES ($1, '옛 사이트', $2, 'Y')`, leftID, html); err != nil {
			t.Fatal(err)
		}
		refused(owner, "USER", http.MethodPost, "/review/reviews", review(map[string]any{"sponsorTemplateId": leftID}), "sponsorTemplateId")
		refused(owner, "USER", http.MethodPatch, path, map[string]any{"sponsorTemplateId": leftID}, "sponsorTemplateId")
		if _, err := pool.Exec(ctx, `DELETE FROM yu_review_sponsor_template WHERE template_id = $1`, leftID); err != nil {
			t.Fatal(err)
		}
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
		if err := insert("01JITTEMPLATE0000000000001", "지어낸 사이트", itOldTemplate, "Y"); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if insert("01JITTEMPLATE0000000000002", "지어낸 사이트", itOldTemplate, "Y") == nil {
			t.Fatalf("up %d: two live templates cannot share a name", round)
		}
		if err := insert("01JITTEMPLATE0000000000003", "지어낸 사이트", itOldTemplate, "N"); err != nil {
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

/*
TestIntegrationSponsorTemplateFixedHTMLMigration migrates to 00021 with templates and a review from
before T-139a, checks that 00022 turns off the live template with {{code}} and leaves the review's
code, value and template name, takes a template without {{code}} and a review without a code value,
still refuses a value without a template, goes down without deleting or changing any of it (new rows
follow the 00019 rules again), and that up runs again.
*/
func TestIntegrationSponsorTemplateFixedHTMLMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_sponsor_template_fixed")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 21); err != nil {
		t.Fatal(err)
	}
	const (
		oldTmpl, offTmpl, newTmpl = "01JITTEMPLATE0000000000011", "01JITTEMPLATE0000000000012", "01JITTEMPLATE0000000000013"
		oldReview, newReview      = "01JITSPONSORTEMPLATE000011", "01JITSPONSORTEMPLATE000012"
	)
	insert := func(id, name, html, use string) error {
		_, err := pool.Exec(ctx, `INSERT INTO yu_review_sponsor_template (template_id, name, html, use_yn, modifier) VALUES ($1, $2, $3, $4, 'admin')`,
			id, name, html, use)
		return err
	}
	add := func(id string, tid, val, code any) error {
		_, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name, sponsor_template_id, sponsor_code_value, sponsor_code_html)
			VALUES ($1, 'u', '지어낸', $2, $3, $4)`, id, tid, val, code)
		return err
	}
	for _, err := range []error{
		insert(oldTmpl, "지어낸 사이트", itOldTemplate, "Y"),
		insert(offTmpl, "끈 사이트", itOldTemplate, "N"),
		add(oldReview, oldTmpl, "MADEUP-IT", itMerged),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	/* template checks one template's row. */
	template := func(when, id, html, use, modifier string) {
		t.Helper()
		var h, u, m string
		if err := pool.QueryRow(ctx, `SELECT html, use_yn, modifier FROM yu_review_sponsor_template WHERE template_id = $1`, id).Scan(&h, &u, &m); err != nil ||
			h != html || u != use || m != modifier {
			t.Fatalf("%s: template %s = %q %s %s, %v", when, id, h, u, m, err)
		}
	}
	/* oldKept checks that the review from before keeps its code, value and template name. */
	oldKept := func(when string) {
		t.Helper()
		var code, val, name string
		if err := pool.QueryRow(ctx, `SELECT r.sponsor_code_html, r.sponsor_code_value, t.name FROM yu_review r
			JOIN yu_review_sponsor_template t ON t.template_id = r.sponsor_template_id WHERE r.review_id = $1`, oldReview).Scan(&code, &val, &name); err != nil ||
			code != itMerged || val != "MADEUP-IT" || name != "지어낸 사이트" {
			t.Fatalf("%s: the old review = %q %q %q, %v", when, code, val, name, err)
		}
	}
	/* newKept checks that the review made from the template alone keeps its code and has no value. */
	newKept := func(when string) {
		t.Helper()
		var tid, code string
		var val *string
		if err := pool.QueryRow(ctx, `SELECT sponsor_template_id, sponsor_code_html, sponsor_code_value FROM yu_review WHERE review_id = $1`, newReview).
			Scan(&tid, &code, &val); err != nil || tid != newTmpl || code != itTemplateFiltered || val != nil {
			t.Fatalf("%s: the new review = %q %q %v, %v", when, tid, code, val, err)
		}
	}
	for round := 1; round <= 2; round++ {
		up := fmt.Sprintf("up %d", round)
		if _, err := p.UpTo(ctx, 22); err != nil {
			t.Fatalf("%s: %v", up, err)
		}
		template(up, oldTmpl, itOldTemplate, "N", "system-migration")
		template(up, offTmpl, itOldTemplate, "N", "admin")
		oldKept(up)
		if round == 1 {
			/* The turned-off template frees its name for the site's HTML as it is. */
			if err := insert(newTmpl, "지어낸 사이트", itTemplate, "Y"); err != nil {
				t.Fatalf("%s: a template without {{code}}: %v", up, err)
			}
			if err := add(newReview, newTmpl, nil, itTemplateFiltered); err != nil {
				t.Fatalf("%s: a review without a code value: %v", up, err)
			}
		}
		template(up, newTmpl, itTemplate, "Y", "admin")
		newKept(up)
		for _, html := range []string{"", "  ", strings.Repeat("a", 8001)} {
			if insert("01JITTEMPLATE0000000000019", "다른 사이트", html, "Y") == nil {
				t.Fatalf("%s: HTML of %d characters must be refused", up, len(html))
			}
		}
		for _, bad := range [][3]any{{nil, "MADEUP-IT", itMerged}, {newTmpl, nil, nil}, {newTmpl, "MADEUP-IT", nil}} {
			if add("01JITSPONSORTEMPLATE000019", bad[0], bad[1], bad[2]) == nil {
				t.Fatalf("%s: %v must be refused", up, bad)
			}
		}

		down := fmt.Sprintf("down %d", round)
		if _, err := p.DownTo(ctx, 21); err != nil {
			t.Fatalf("00022 must go down with rows the old checks refuse: %v", err)
		}
		template(down, oldTmpl, itOldTemplate, "N", "system-migration")
		template(down, newTmpl, itTemplate, "Y", "admin")
		oldKept(down)
		newKept(down)
		if insert("01JITTEMPLATE0000000000019", "다른 사이트", itTemplate, "Y") == nil {
			t.Fatalf("%s: a new template needs {{code}} again", down)
		}
		if add("01JITSPONSORTEMPLATE000019", oldTmpl, nil, itMerged) == nil {
			t.Fatalf("%s: a new review needs a code value again", down)
		}
	}
	if _, err := p.UpTo(ctx, 22); err != nil {
		t.Fatalf("up after two downs: %v", err)
	}
	oldKept("last up")
	newKept("last up")
}
