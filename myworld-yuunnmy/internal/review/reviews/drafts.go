package reviews

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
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
	if err := s.llm.Ready(); err != nil {
		return Review{}, err
	}
	if r.PhotoCount == 0 {
		return Review{}, ErrNoPhotos
	}
	if _, err := s.concept(ctx, r); err != nil {
		return Review{}, err
	}
	guide, err := s.store.ApprovedGuide(ctx)
	if err != nil {
		return Review{}, err
	}
	if guide == nil {
		return Review{}, ErrNoGuide
	}
	u, err := s.llm.Usage(ctx)
	if err != nil {
		return Review{}, err
	}
	if u.Remaining < compose.MaxCalls {
		return Review{}, ErrNoCalls
	}
	if err := s.store.StartDrafting(ctx, id, a.ID); err != nil {
		return Review{}, err
	}
	slog.InfoContext(ctx, "[Service] 초안 생성 시작", "reviewId", id, "styleGuideVersion", guide.Version)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.generate(id, *guide)
	}()
	return s.Get(ctx, a, id)
}

/*
generate writes one draft and always ends the review's drafting state. On failure the review keeps
only the owner's message (compose.Explain); the error itself is logged.
*/
func (s *Service) generate(id string, guide Guide) {
	ctx := s.base
	version, err := s.build(ctx, id, guide)
	var message *string
	if err != nil {
		m := compose.Explain(err)
		message = &m
		slog.WarnContext(ctx, "[Service] 초안 생성 실패", "reviewId", id, "err", truncate(err.Error(), 1000), "draftError", m)
	}
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.store.FinishDrafting(closeCtx, id, message); err != nil {
		slog.ErrorContext(ctx, "[Service] 초안 생성 종료 기록 실패", "reviewId", id, "err", err)
		return
	}
	if err == nil {
		slog.InfoContext(ctx, "[Service] 초안 생성 끝", "reviewId", id, "version", version)
	}
}

func (s *Service) build(ctx context.Context, id string, guide Guide) (int, error) {
	r, err := s.store.Review(ctx, id)
	if err != nil {
		return 0, err
	}
	if r == nil {
		return 0, ErrReviewNotFound
	}
	concept, err := s.concept(ctx, r)
	if err != nil {
		return 0, err
	}
	photos, err := s.photos(ctx, id)
	if err != nil {
		return 0, err
	}
	sp, err := s.sponsor(ctx, r)
	if err != nil {
		return 0, err
	}
	b := blocks.Brief{GuideVersion: guide.Version, Guide: guide.Content, Concept: *concept, StoreName: r.StoreName, Points: r.Points,
		Menus: r.Menus, Place: r.Place, Sponsored: r.SponsoredYn == "Y", MinChars: s.minChars, Sponsor: draftSponsor(sp),
		SponsorCode: reviewCode(r)}
	if b.Sponsored {
		b.SponsorText = notice(r, sp)
	}
	if r.Location != nil {
		b.Location = *r.Location
	}
	if r.Category != nil {
		b.Category = *r.Category
	}
	for i, p := range photos {
		ph := briefPhoto(p)
		if i < llm.MaxImages {
			ph.JPEG = s.preview(ctx, id, p)
		}
		b.Photos = append(b.Photos, ph)
	}
	posts, err := s.similar(ctx, b.Category)
	if err != nil {
		return 0, err
	}
	for i, p := range posts {
		b.Examples = append(b.Examples, truncate(s.render(i+1, p), MaxExample))
	}
	callCtx, rec := llm.WithRecorder(ctx)
	res, err := compose.Run(callCtx, writer.New(s.llm, s.llm.Model(), s.writerTokens), editor.New(s.llm, s.llm.StrongModel(), s.editorTokens), b)
	if err != nil {
		return 0, err
	}
	usage := rec.Usage()
	res.Report.Usage = &usage
	slog.InfoContext(ctx, "[Service] 초안 호출 비용", "reviewId", id, "calls", len(usage.Calls), "apiUsd", usage.Total.APIUSD,
		"apiEquivUsd", usage.Total.APIEquivUSD, "unpricedCalls", usage.Total.UnpricedCalls)
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return s.store.SaveDraft(saveCtx, Draft{ReviewID: id, Status: DraftDraft, Title: res.Doc.Title, Blocks: res.Doc.Blocks,
		Report: &res.Report, Rounds: res.Report.Rounds, StyleGuideVersion: guide.Version, ConceptID: &concept.ID}, generatorActor)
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

// DraftInput is the PUT body: the whole draft as the owner edited it.
type DraftInput struct {
	Title  string         `json:"title"`
	Blocks []blocks.Block `json:"blocks"`
}

/*
UpdateDraft saves the owner's edit of a DRAFT through the same rules as a generated draft: the
HTML is cleaned, the sponsor notice stays first, and an image block must be one of the review's
photos. A draft that fails those answers REVIEW019 and is not saved; unused photos and removed
formatting are only reported.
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
	c, err := s.context(ctx, r)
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
	d.Title, d.Blocks, d.Report = doc.Title, doc.Blocks, &rep
	if err := s.store.UpdateDraft(ctx, *d, a.ID); err != nil {
		return Draft{}, err
	}
	slog.InfoContext(ctx, "[Service] 초안 수정", "reviewId", id, "version", version)
	return s.Draft(ctx, a, id, version)
}

/*
context is what the checks need from the review now: the sponsor top (the review's sponsor code or
the sponsor's banner, and the notice), the current photo names and menu tags, the menus and the place.
*/
func (s *Service) context(ctx context.Context, r *Review) (blocks.Context, error) {
	photos, err := s.photos(ctx, r.ReviewID)
	if err != nil {
		return blocks.Context{}, err
	}
	sp, err := s.sponsor(ctx, r)
	if err != nil {
		return blocks.Context{}, err
	}
	c := blocks.Context{Sponsored: r.SponsoredYn == "Y", MinChars: s.minChars, Menus: r.Menus, Place: r.Place, Sponsor: draftSponsor(sp),
		SponsorCode: reviewCode(r)}
	if c.Sponsored {
		c.SponsorText = notice(r, sp)
	}
	c.PhotoMenus = map[string]string{}
	for _, p := range photos {
		c.Files = append(c.Files, p.FileName)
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
	c, err := s.context(ctx, r)
	if err != nil {
		return Draft{}, err
	}
	doc := blocks.Document{ReviewID: id, Title: d.Title, Blocks: d.Blocks}
	if bad := blocks.Blocking(blocks.Check(doc, c, nil)); len(bad) > 0 {
		return Draft{}, ErrDraftCheck(bad)
	}
	if err := s.store.ConfirmDraft(ctx, id, version, a.ID); err != nil {
		if errors.Is(err, errNotDrafty) {
			return Draft{}, ErrConfirmed
		}
		return Draft{}, err
	}
	slog.InfoContext(ctx, "[Service] 초안 확정", "reviewId", id, "version", version)
	return s.Draft(ctx, a, id, version)
}
