package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/thumb"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

// generatorActor is the modifier of rows a background generation writes.
const generatorActor = "review-draft"

/*
StartDraft checks everything that would make a generation fail before any call, then starts it in
the background and returns the review with draftingYn Y. In order: the review is the actor's and
not confirmed; Claude can be called in this mode (503 LLM002); it has photos; it has a concept
that is still live (409 REVIEW023); a style guide is APPROVED; today's calls cover a whole
generation; and no generation of this review is running.
*/
func (s *Service) StartDraft(ctx context.Context, a Actor, id string) (Review, error) {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return Review{}, err
	}
	guide, err := s.ready(ctx, r)
	if err != nil {
		return Review{}, err
	}
	if err := s.store.StartDrafting(ctx, id, a.ID); err != nil {
		return Review{}, err
	}
	slog.InfoContext(ctx, "[Service] 초안 생성 시작", "reviewId", id, "styleGuideVersion", guide.Version)
	s.background(id, func(ctx context.Context, rec *llm.Recorder) (int, error) { return s.build(ctx, id, *guide, rec) })
	return s.Get(ctx, a, id)
}

/*
ready is what a generation needs before any call, after the review is the actor's and editable:
Claude can be called, the review has photos and a live concept, a style guide is approved and
today's calls cover a whole generation. It returns that guide.
*/
func (s *Service) ready(ctx context.Context, r *Review) (*Guide, error) {
	if err := s.llm.Ready(); err != nil {
		return nil, err
	}
	if r.PhotoCount == 0 {
		return nil, ErrNoPhotos
	}
	if _, err := s.concept(ctx, r); err != nil {
		return nil, err
	}
	guide, err := s.store.ApprovedGuide(ctx)
	if err != nil {
		return nil, err
	}
	if guide == nil {
		return nil, ErrNoGuide
	}
	u, err := s.llm.Usage(ctx)
	if err != nil {
		return nil, err
	}
	if u.Remaining < compose.MaxCalls {
		return nil, ErrNoCalls
	}
	return guide, nil
}

// MaxFeedback is the most characters of one owner feedback.
const MaxFeedback = 1000

// FeedbackInput is the body of POST .../drafts/{version}/revise: what the owner wants changed.
type FeedbackInput struct {
	Feedback string `json:"feedback"`
}

/*
ReviseDraft starts the next version of a DRAFT from the owner's feedback, in the background like
StartDraft and refused for the same reasons with the same codes. The feedback must be 1 to
MaxFeedback characters (COMMON400) and the version a DRAFT of the review (REVIEW011 when there is
none, REVIEW012 when it is not a DRAFT). The feedback itself is never logged: it is kept only in
the new version's editor_report.ownerFeedback.
*/
func (s *Service) ReviseDraft(ctx context.Context, a Actor, id string, version int, in FeedbackInput) (Review, error) {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return Review{}, err
	}
	feedback := strings.TrimSpace(in.Feedback)
	if n := utf8.RuneCountInString(feedback); n == 0 || n > MaxFeedback {
		return Review{}, badRequest(map[string]string{"feedback": fmt.Sprintf("의견은 1~%d자로 적어 주세요.", MaxFeedback)})
	}
	d, err := s.store.Draft(ctx, id, version)
	if err != nil {
		return Review{}, err
	}
	if d == nil {
		return Review{}, ErrDraftNotFound
	}
	if d.Status != DraftDraft {
		return Review{}, ErrConfirmed
	}
	guide, err := s.ready(ctx, r)
	if err != nil {
		return Review{}, err
	}
	if err := s.store.StartDrafting(ctx, id, a.ID); err != nil {
		return Review{}, err
	}
	slog.InfoContext(ctx, "[Service] 의견으로 초안 고치기 시작", "reviewId", id, "fromVersion", version, "feedbackChars",
		utf8.RuneCountInString(feedback), "styleGuideVersion", guide.Version)
	s.background(id, func(ctx context.Context, rec *llm.Recorder) (int, error) {
		return s.buildFeedback(ctx, id, *guide, version, feedback, rec)
	})
	return s.Get(ctx, a, id)
}

/* background runs generate on its own, counted in Drafting until its end is recorded. */
func (s *Service) background(id string, build func(context.Context, *llm.Recorder) (int, error)) {
	s.wg.Add(1)
	s.drafting.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.drafting.Add(-1)
		s.generate(id, build)
	}()
}

/*
generate runs one generation (build saves the new version with the calls rec kept) and always ends
the review's drafting state. On failure no version is saved and the review keeps only the owner's
message (compose.Explain) and, under FailedUsageKey, the calls the failed run made; the error
itself is logged. A run that saves a version removes that file. It outlives the stop signal
(Service.drafts).
*/
func (s *Service) generate(id string, build func(context.Context, *llm.Recorder) (int, error)) {
	ctx := s.drafts
	callCtx, rec := llm.WithRecorder(ctx)
	version, err := build(callCtx, rec)
	var message *string
	if err != nil {
		m := compose.Explain(err)
		message = &m
		slog.WarnContext(ctx, "[Service] 초안 생성 실패", "reviewId", id, "err", truncate(err.Error(), 1000), "draftError", m)
	}
	s.keepFailedUsage(ctx, id, rec, err != nil)
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	finishErr := s.store.FinishDrafting(closeCtx, id, message)
	if s.dropGone(closeCtx, id) {
		return
	}
	if finishErr != nil {
		slog.ErrorContext(ctx, "[Service] 초안 생성 종료 기록 실패", "reviewId", id, "err", finishErr)
		return
	}
	if err == nil {
		slog.InfoContext(ctx, "[Service] 초안 생성 끝", "reviewId", id, "version", version)
	}
}

/*
dropGone reports whether the review was removed while its generation ran (its owner left MyWorld),
and then clears the bucket folder again: the run may have put previews and the failed run's usage
there after the folder was emptied. It runs after FinishDrafting, which waits for a removal that
holds the row, so the answer is the state after that removal. Nothing is written to the database
for a review that is gone, so no row comes back.
*/
func (s *Service) dropGone(ctx context.Context, id string) bool {
	r, err := s.store.Review(ctx, id)
	if err != nil || r != nil {
		return false
	}
	s.analyzing.Delete(id)
	if err := s.removeFiles(ctx, id); err != nil {
		slog.ErrorContext(ctx, "[Service] 지워진 리뷰의 초안 작업이 남긴 버킷 파일을 지우지 못함", "reviewId", id, "prefix", Prefix(id),
			"result", "FILES_LEFT", "err", err)
		return true
	}
	slog.InfoContext(ctx, "[Service] 리뷰가 지워져 초안 작업의 결과를 버림", "reviewId", id)
	return true
}

func (s *Service) build(ctx context.Context, id string, guide Guide, rec *llm.Recorder) (int, error) {
	b, concept, analysis, err := s.brief(ctx, id, guide)
	if err != nil {
		return 0, err
	}
	res, err := compose.Run(ctx, s.writer(), s.editor(), b)
	if err != nil {
		return 0, err
	}
	res.Report.PhotoAnalysis = &analysis
	return s.saveDraft(ctx, guide, concept, b, res, Draft{ReviewID: id}, rec)
}

/*
buildFeedback writes the next version of draft version from the owner's feedback. The draft is
read again here, so an edit the owner saved before the run started is what the writer rewrites. The
feedbacks that led to it (feedbackChain) and the newest version go with the run. The new version
keeps the draft's tags unless the feedback changes them (compose.RunFeedback), and its cover as
nextCover says.
*/
func (s *Service) buildFeedback(ctx context.Context, id string, guide Guide, version int, feedback string, rec *llm.Recorder) (int, error) {
	d, err := s.store.Draft(ctx, id, version)
	if err != nil {
		return 0, err
	}
	if d == nil {
		return 0, ErrDraftNotFound
	}
	b, concept, analysis, err := s.brief(ctx, id, guide)
	if err != nil {
		return 0, err
	}
	prev := compose.Report{}
	if d.Report != nil {
		prev = *d.Report
	}
	base := blocks.Document{ReviewID: id, Title: d.Title, Blocks: d.Blocks}
	run, err := s.feedbackRun(ctx, id, d, feedback)
	if err != nil {
		return 0, err
	}
	if run.LatestVersion > version {
		slog.InfoContext(ctx, "[Service] 최신이 아닌 버전에서 의견 반영", "reviewId", id, "fromVersion", version, "latestVersion", run.LatestVersion)
	}
	res, err := compose.RunFeedback(ctx, s.writer(), s.editor(), b, base, prev, run)
	if err != nil {
		return 0, err
	}
	res.Report.PhotoAnalysis = &analysis
	return s.saveDraft(ctx, guide, concept, b, res, *d, rec)
}

// MaxFeedbackHops is the most versions feedbackChain walks back.
const MaxFeedbackHops = 50

/*
feedbackRun is the run of feedback on d: the feedbacks of the versions that led to d, oldest first,
found by following each version's ownerFeedback.fromVersion back to a version with none, the menu
board dishes they took out of the list, the slot order d holds, and the newest version of the review. A version the owner
deleted keeps its ownerFeedback and stays in the chain (ChainDraft); one that is gone or seen
before ends it.
*/
func (s *Service) feedbackRun(ctx context.Context, id string, d *Draft, feedback string) (compose.FeedbackRun, error) {
	run := compose.FeedbackRun{FromVersion: d.Version, LatestVersion: d.Version, Feedback: feedback, Tags: d.Tags}
	all, err := s.store.Drafts(ctx, id)
	if err != nil {
		return run, err
	}
	for _, x := range all {
		run.LatestVersion = max(run.LatestVersion, x.Version)
	}
	if d.Report != nil && d.Report.OwnerFeedback != nil {
		run.SlotOrder = d.Report.OwnerFeedback.SlotOrder
	}
	var chain [][]string
	seen := map[int]bool{}
	for cur := d; cur != nil && cur.Report != nil && cur.Report.OwnerFeedback != nil && !seen[cur.Version] && len(seen) < MaxFeedbackHops; {
		seen[cur.Version] = true
		of := cur.Report.OwnerFeedback
		run.Earlier = append([]compose.FeedbackLink{{Version: cur.Version, Feedback: of.Feedback}}, run.Earlier...)
		chain = append([][]string{of.MenuBoardExclude}, chain...)
		if of.FromVersion < 1 {
			break
		}
		if cur, err = s.store.ChainDraft(ctx, id, of.FromVersion); err != nil {
			return run, err
		}
	}
	for _, names := range chain {
		run.MenuBoardExclude = append(run.MenuBoardExclude, names...)
	}
	return run, nil
}

func (s *Service) writer() *writer.Writer { return writer.New(s.llm, s.llm.Model(), s.writerTokens) }

func (s *Service) editor() *editor.Editor {
	return editor.New(s.llm, s.llm.StrongModel(), s.editorTokens)
}

/*
FailedUsageKey is where the calls of the review's last failed generation are kept (llm.UsageReport
as JSON), under the review's prefix so removing the review removes it. There is no column for it.
*/
func FailedUsageKey(reviewID string) string {
	return "reviews/" + reviewID + "/failed-generation-usage.json"
}

/*
keepFailedUsage stores the calls of a failed run under FailedUsageKey, so the screen can show what
the failed attempt cost, and removes them after a run that saved a version. Either way a storage
error is only logged: the run's own outcome stands.
*/
func (s *Service) keepFailedUsage(ctx context.Context, id string, rec *llm.Recorder, failed bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if !failed {
		if err := s.files.Delete(ctx, FailedUsageKey(id)); err != nil && !errors.Is(err, objectstore.ErrNotFound) {
			slog.WarnContext(ctx, "[Service] 실패한 생성의 호출 비용을 지우지 못함", "reviewId", id, "err", err)
		}
		return
	}
	usage := rec.Usage()
	raw, err := json.Marshal(usage)
	if err == nil {
		err = s.files.Put(ctx, FailedUsageKey(id), "application/json", raw)
	}
	if err != nil {
		slog.WarnContext(ctx, "[Service] 실패한 생성의 호출 비용을 남기지 못함", "reviewId", id, "err", err)
		return
	}
	slog.InfoContext(ctx, "[Service] 실패한 생성의 호출 비용", "reviewId", id, "calls", len(usage.Calls), "apiUsd", usage.Total.APIUSD,
		"apiEquivUsd", usage.Total.APIEquivUSD)
}

/*
failedUsage is the calls of the review's last failed generation, nil when there is none kept (the
last run saved a version, or it failed before this was kept).
*/
func (s *Service) failedUsage(ctx context.Context, id string) *llm.UsageReport {
	raw, err := s.files.Get(ctx, FailedUsageKey(id))
	if errors.Is(err, objectstore.ErrNotFound) {
		return nil
	}
	var u llm.UsageReport
	if err == nil {
		err = json.Unmarshal(raw, &u)
	}
	if err != nil {
		slog.WarnContext(ctx, "[Service] 실패한 생성의 호출 비용을 읽지 못함", "reviewId", id, "err", err)
		return nil
	}
	return &u
}

/*
saveDraft stores a finished generation as the review's next DRAFT version, with its tags and its
cover (nextCover). base is the version it was rewritten from, with only the review's id on a first draft.
*/
func (s *Service) saveDraft(ctx context.Context, guide Guide, concept *blocks.Concept, b blocks.Brief, res compose.Result, base Draft,
	rec *llm.Recorder) (int, error) {
	id := base.ReviewID
	usage := rec.Usage()
	res.Report.Usage = &usage
	slog.InfoContext(ctx, "[Service] 초안 호출 비용", "reviewId", id, "calls", len(usage.Calls), "apiUsd", usage.Total.APIUSD,
		"apiEquivUsd", usage.Total.APIEquivUSD, "unpricedCalls", usage.Total.UnpricedCalls)
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	photos, err := s.photos(saveCtx, id)
	if err != nil {
		return 0, err
	}
	cover := nextCover(coverPick{PhotoID: base.CoverPhotoID, By: base.CoverBy}, b.Vlog(), res.MainMenu, b.Menus, photos, res.Doc.Blocks)
	slog.InfoContext(ctx, "[Service] 초안 대표사진", "reviewId", id, "auto", cover.by(CoverAuto))
	return s.store.SaveDraft(saveCtx, Draft{ReviewID: id, Status: DraftDraft, Title: res.Doc.Title, Blocks: res.Doc.Blocks,
		Report: &res.Report, Rounds: res.Report.Rounds, StyleGuideVersion: guide.Version, ConceptID: &concept.ID, Tags: res.Tags,
		CoverPhotoID: cover.PhotoID, CoverBy: cover.By}, generatorActor)
}

/*
brief is everything the writer and the editor get from the review now: the guide, the live
concept, the store and its menus and place (a vlog's topic and places, without the category and
location it may have kept from a store review), the photos with their analysis (the photos without one
are analysed first, leaving compose.MaxCalls of today's calls), the photo plan made from it
(Brief.BuildPlan; a vlog's photos come in the order they were taken; the plan's llm.MaxImages best photos get a preview image, or the first
llm.MaxImages photos when there is no plan), the sponsor code, the owner's extra request and the
similar past posts. It returns
how the analysis went.
*/
func (s *Service) brief(ctx context.Context, id string, guide Guide) (blocks.Brief, *blocks.Concept, compose.PhotoAnalysis, error) {
	var none compose.PhotoAnalysis
	r, err := s.store.Review(ctx, id)
	if err != nil {
		return blocks.Brief{}, nil, none, err
	}
	if r == nil {
		return blocks.Brief{}, nil, none, ErrReviewNotFound
	}
	concept, err := s.concept(ctx, r)
	if err != nil {
		return blocks.Brief{}, nil, none, err
	}
	analysis := s.analyze(ctx, id, r.PostType, r.Menus, compose.MaxCalls)
	photos, err := s.photos(ctx, id)
	if err != nil {
		return blocks.Brief{}, nil, none, err
	}
	b := blocks.Brief{PostType: r.PostType, Places: r.Places, GuideVersion: guide.Version, Guide: guide.Content, Concept: *concept, StoreName: r.StoreName, Points: r.Points,
		Menus: r.Menus, Place: r.Place, MinChars: s.minChars, SponsorCode: reviewCode(r), ExtraRequest: reviewRequest(r)}
	/* A vlog's screen shows neither: both may be left from when it was a store review, and stay saved for going back to one. */
	if !b.Vlog() {
		if r.Location != nil {
			b.Location = *r.Location
		}
		if r.Category != nil {
			b.Category = *r.Category
		}
	}
	byFile := map[string]Photo{}
	for _, p := range photos {
		if p.Analysis != nil && !p.Analysis.For(r.PostType) {
			p.Analysis = nil
		}
		ph := briefPhoto(p)
		/* A side dish set while the post was a store review is just food in a vlog. */
		if b.Vlog() && ph.Seen != nil && ph.Seen.Kind == blocks.KindSide {
			ph.Seen.Kind = blocks.KindFood
		}
		b.Photos = append(b.Photos, ph)
		byFile[p.FileName] = p
	}
	/* The plan reads the photos in upload order, which is what is left when none of its photos has a time. */
	b.Plan, b.PlanNote = b.BuildPlan()
	if b.Vlog() {
		b.Photos = blocks.VlogOrder(b.Photos)
	}
	seen := map[string]bool{}
	if b.Plan != nil {
		for _, f := range b.Plan.ImageFiles(llm.MaxImages) {
			seen[f] = true
		}
	}
	for i, p := range b.Photos {
		if (b.Plan == nil && i < llm.MaxImages) || seen[p.File] {
			b.Photos[i].JPEG = s.preview(ctx, id, byFile[p.File])
		}
	}
	posts, err := s.similar(ctx, b.Category)
	if err != nil {
		return blocks.Brief{}, nil, none, err
	}
	for i, p := range posts {
		b.Examples = append(b.Examples, truncate(s.render(i+1, p), MaxExample))
	}
	return b, concept, analysis, nil
}

/*
concept is the live version of the review's concept. A review whose concept was archived, or an
old one made before the concept was required, uses the first live concept in the owner's order;
REVIEW023 only when no concept is live at all.
*/
func (s *Service) concept(ctx context.Context, r *Review) (*blocks.Concept, error) {
	if r.ConceptID != nil {
		c, err := s.store.ActiveConcept(ctx, *r.ConceptID)
		if err != nil || c != nil {
			return c, err
		}
	}
	c, err := s.store.DefaultConcept(ctx)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, ErrNoConcept
	}
	return c, nil
}

/*
preview is the photo's preview JPEG (long side 1280px) for the writer to look at, made and kept
the first time like the view endpoint does. A photo that gives none is left to its name and
caption; the report says how many were seen.
*/
func (s *Service) preview(ctx context.Context, reviewID string, p Photo) []byte {
	data, err := s.sized(ctx, reviewID, p, thumb.Preview)
	if err != nil {
		slog.WarnContext(ctx, "[Service] 작가에게 줄 사진을 만들지 못해 이름·설명만 줌", "reviewId", reviewID, "photoId", p.PhotoID, "err", err)
		return nil
	}
	return data
}

/*
similar picks the past posts the writer reads for tone: the same category first, and when it has
fewer than two, the best of the rest. The store orders them ORIGINAL first, then PIPELINE posts
the owner edited a lot, then UNKNOWN, with lightly edited PIPELINE and GEMINI posts last, so
the writer does not drift toward machine-written text.
*/
func (s *Service) similar(ctx context.Context, category string) ([]post.Post, error) {
	posts, err := s.store.SimilarPosts(ctx, category, examples)
	if err != nil || category == "" || len(posts) >= 2 {
		return posts, err
	}
	more, err := s.store.SimilarPosts(ctx, "", examples)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, p := range posts {
		seen[p.LogNo] = true
	}
	for _, p := range more {
		if len(posts) >= examples {
			break
		}
		if !seen[p.LogNo] {
			posts = append(posts, p)
		}
	}
	return posts, nil
}

// Drafts lists a review's drafts without blocks, newest first.
func (s *Service) Drafts(ctx context.Context, a Actor, id string) ([]Draft, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return nil, err
	}
	return s.store.Drafts(ctx, id)
}

// Draft is one version with its blocks and editor report.
func (s *Service) Draft(ctx context.Context, a Actor, id string, version int) (Draft, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return Draft{}, err
	}
	d, err := s.store.Draft(ctx, id, version)
	if err != nil {
		return Draft{}, err
	}
	if d == nil {
		return Draft{}, ErrDraftNotFound
	}
	return *d, nil
}

/*
DraftInput is the PUT body: the whole draft as the owner edited it. Tags and CoverPhotoID are raw
so no key (keep it, as an older screen sends) differs from null (clear it); see ownerTags and ownerCover.
*/
type DraftInput struct {
	Title        string          `json:"title"`
	Blocks       []blocks.Block  `json:"blocks"`
	Tags         json.RawMessage `json:"tags"`
	CoverPhotoID json.RawMessage `json:"coverPhotoId"`
}

/*
UpdateDraft saves the owner's edit of a DRAFT through the same rules as a generated draft: the
HTML is cleaned, the sponsor code stays first, and an image block must be one of the review's
photos. A draft that fails those answers REVIEW019 and is not saved; unused photos and removed
formatting are only reported. Tags and the cover change only when the body has their key: tags
that are not 0 to blocks.MaxTags clean ones answer 400 errors.tags, and a cover that is not one of
the review's photos the edited blocks use 400 errors.coverPhotoId. editedCover says what the cover
and who decided it become.
*/
func (s *Service) UpdateDraft(ctx context.Context, a Actor, id string, version int, in DraftInput) (Draft, error) {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return Draft{}, err
	}
	d, err := s.store.Draft(ctx, id, version)
	if err != nil {
		return Draft{}, err
	}
	if d == nil {
		return Draft{}, ErrDraftNotFound
	}
	tags, setTags, err := ownerTags(in.Tags)
	if err != nil {
		return Draft{}, err
	}
	cover, setCover, err := ownerCover(in.CoverPhotoID)
	if err != nil {
		return Draft{}, err
	}
	c, err := s.context(ctx, r, d.Report)
	if err != nil {
		return Draft{}, err
	}
	c.Edited = true
	doc, notes := blocks.Normalize(blocks.Document{ReviewID: id, Title: in.Title, Blocks: in.Blocks}, c)
	prev := compose.Report{}
	if d.Report != nil {
		prev = *d.Report
	}
	rep := compose.Recheck(prev, doc, c, notes)
	if bad := blocks.Blocking(rep.Checks); len(bad) > 0 {
		return Draft{}, ErrDraftCheck(bad)
	}
	photos, err := s.photos(ctx, id)
	if err != nil {
		return Draft{}, err
	}
	if setCover && !coverIn(cover, photos, doc.Blocks) {
		return Draft{}, errCover
	}
	if setTags {
		d.Tags = tags
	}
	next := editedCover(coverPick{PhotoID: d.CoverPhotoID, By: d.CoverBy}, cover, setCover, photos, doc.Blocks)
	d.CoverPhotoID, d.CoverBy = next.PhotoID, next.By
	d.Title, d.Blocks, d.Report = doc.Title, doc.Blocks, &rep
	if err := s.store.UpdateDraft(ctx, *d, a.ID); err != nil {
		return Draft{}, err
	}
	slog.InfoContext(ctx, "[Service] 초안 수정", "reviewId", id, "version", version)
	return s.Draft(ctx, a, id, version)
}

/*
context is what the checks need from the review now: the sponsor code on top, the current photo
names and menu tags, the menus, the place and the owner's own words, which the feedbacks in rep,
the draft's report (nil when it has none), are part of.
*/
func (s *Service) context(ctx context.Context, r *Review, rep *compose.Report) (blocks.Context, error) {
	photos, err := s.photos(ctx, r.ReviewID)
	if err != nil {
		return blocks.Context{}, err
	}
	c := blocks.Context{PostType: r.PostType, Places: r.Places, MinChars: s.minChars, Menus: r.Menus, Place: r.Place, SponsorCode: reviewCode(r)}
	c.OwnerTexts = append([]string{r.StoreName, reviewRequest(r)}, r.Points...)
	if rep != nil && rep.OwnerFeedback != nil {
		c.OwnerTexts = append(c.OwnerTexts, rep.OwnerFeedback.Feedback)
		for _, l := range rep.OwnerFeedback.Chain {
			c.OwnerTexts = append(c.OwnerTexts, l.Feedback)
		}
	}
	c.PhotoMenus = map[string]string{}
	for _, p := range photos {
		c.Files = append(c.Files, p.FileName)
		if p.Caption != nil {
			c.OwnerTexts = append(c.OwnerTexts, *p.Caption)
		}
		if p.Menu != nil {
			c.PhotoMenus[p.FileName] = *p.Menu
		}
	}
	return c, nil
}

/*
Confirm makes one DRAFT the review's draft: the draft and the review become CONFIRMED, and from
then on neither the input, the photos nor any draft changes. The draft is checked against the
current photos first, since they may have changed since it was written.
*/
func (s *Service) Confirm(ctx context.Context, a Actor, id string, version int) (Draft, error) {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return Draft{}, err
	}
	if r.DraftingYn == "Y" {
		return Draft{}, ErrDrafting
	}
	d, err := s.store.Draft(ctx, id, version)
	if err != nil {
		return Draft{}, err
	}
	if d == nil {
		return Draft{}, ErrDraftNotFound
	}
	c, err := s.context(ctx, r, d.Report)
	if err != nil {
		return Draft{}, err
	}
	doc := blocks.Document{ReviewID: id, Title: d.Title, Blocks: d.Blocks}
	if bad := blocks.Blocking(blocks.Check(doc, c, nil)); len(bad) > 0 {
		return Draft{}, ErrDraftCheck(bad)
	}
	if err := s.store.ConfirmDraft(ctx, id, version, a.ID); err != nil {
		return Draft{}, err
	}
	slog.InfoContext(ctx, "[Service] 초안 확정", "reviewId", id, "version", version)
	return s.Draft(ctx, a, id, version)
}

/*
DeleteDraft deletes one DRAFT version of the actor's review and answers with the review after it.
Someone else's review is REVIEW009, a version that is not there or already deleted REVIEW011, a
CONFIRMED version or a confirmed review REVIEW012, and a review whose draft is being made REVIEW017.
The version is gone from every read; its number is not used again and a later version rewritten
from it keeps its feedback chain. A review left with no version is UPLOADED again, so a new first
draft can be made.
*/
func (s *Service) DeleteDraft(ctx context.Context, a Actor, id string, version int) (Review, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return Review{}, err
	}
	if err := s.store.DeleteDraft(ctx, id, version, a.ID); err != nil {
		return Review{}, err
	}
	slog.InfoContext(ctx, "[Service] 초안 버전 지움", "reviewId", id, "version", version)
	return s.Get(ctx, a, id)
}
