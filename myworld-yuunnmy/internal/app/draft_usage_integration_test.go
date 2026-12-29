package app

import (
	"context"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

/*
TestDraftUsageIntegration saves drafts with and without editor_report.usage on a real Postgres and
reads them back: the list and one draft carry usage.total, an older draft without it carries none.
Made-up review, no Claude call.
*/
func TestDraftUsageIntegration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_usage_it")
	if _, err := Prepare(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := reviews.NewRepository(pool)
	const id = "01JTESTREVIEWUSAGE00000001"
	if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: id, OwnerUserID: "user-test", Status: reviews.StatusUploaded,
		StoreName: "지어낸 가게", SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	doc := []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 본문</p>"}}
	if _, err := repo.SaveDraft(ctx, reviews.Draft{ReviewID: id, Title: "옛 초안", Blocks: doc, Report: &compose.Report{}}, "it"); err != nil {
		t.Fatal(err)
	}
	recCtx, rec := llm.WithRecorder(ctx)
	llm.Record(recCtx, "review.draft.write", llm.BackendAPI, "claude-sonnet-5-5", llm.CallDone, llm.Result{InputTokens: 1000, OutputTokens: 100})
	llm.Record(recCtx, "review.draft.edit", llm.BackendCLI, "claude-opus-5-5", llm.CallDone, llm.Result{InputTokens: 500, OutputTokens: 100})
	usage := rec.Usage()
	if _, err := repo.SaveDraft(ctx, reviews.Draft{ReviewID: id, Title: "새 초안", Blocks: doc, Report: &compose.Report{Usage: &usage}}, "it"); err != nil {
		t.Fatal(err)
	}
	list, err := repo.Drafts(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].UsageTotal == nil || list[1].UsageTotal != nil {
		t.Fatalf("list = %+v", list)
	}
	if got := list[0].UsageTotal; got.APICalls != 1 || got.CLICalls != 1 || got.InputTokens != 1500 || got.APIUSD != 0.003 || got.APIEquivUSD != 0.007 {
		t.Fatalf("total = %+v", got)
	}
	d, err := repo.Draft(ctx, id, 2)
	if err != nil || d == nil {
		t.Fatalf("draft = %v, %v", d, err)
	}
	if d.UsageTotal == nil || d.Report.Usage == nil || len(d.Report.Usage.Calls) != 2 || d.Report.Usage.Calls[1].CostUSD != nil ||
		d.Report.Usage.PriceTableVersion != llm.PriceTableVersion {
		t.Fatalf("draft usage = %+v / %+v", d.UsageTotal, d.Report.Usage)
	}
}
