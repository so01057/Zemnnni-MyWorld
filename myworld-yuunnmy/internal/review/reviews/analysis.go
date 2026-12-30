package reviews

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/thumb"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/vision"
)

// Notes of a photo analysis that left photos without one. The draft goes on without them.
const (
	AnalysisNoCalls = "오늘 남은 Claude 호출을 초안 쓰기에 남겨 두느라 사진 %d장은 분석하지 못했어요. 작가가 사진을 직접 봅니다."
	AnalysisFailed  = "사진 분석이 실패해 사진 %[2]d장은 분석 없이 작가가 직접 봅니다. (%[1]s)"
	AnalysisSides   = "메뉴를 모르는 음식 사진 %d장은 밑반찬인지 다시 보지 못해 메뉴 모름으로 두었어요."
	AnalysisSkipped = "분석 답에서 사진 %d장이 빠져 그 사진은 작가가 직접 봅니다."
)

/* analysisCalls is how many calls reading n photos takes, before any menu board. */
func analysisCalls(n int) int { return (n + vision.BatchSize - 1) / vision.BatchSize }

/*
AnalyzePhotos forgets the review's photo analyses and reads every photo again in the background:
the photos come back without analysis and the list shows the new one as it lands. The
review must be editable (a confirmed one is 409 REVIEW012) and not drafting, Claude callable, and
today's calls must cover one read of every photo and still leave compose.MaxCalls for a draft (429
REVIEW042); the run stops reading when only those are left.
*/
func (s *Service) AnalyzePhotos(ctx context.Context, a Actor, id string) ([]Photo, error) {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if r.DraftingYn == "Y" {
		return nil, ErrDrafting
	}
	if err := s.llm.Ready(); err != nil {
		return nil, err
	}
	if r.PhotoCount == 0 {
		return nil, ErrNoPhotos
	}
	u, err := s.llm.Usage(ctx)
	if err != nil {
		return nil, err
	}
	if u.Remaining < analysisCalls(r.PhotoCount)+compose.MaxCalls {
		return nil, ErrNoAnalysisCalls
	}
	if err := s.store.ClearAnalysis(ctx, id); err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "[Service] 사진 다시 분석 시작", "reviewId", id, "photos", r.PhotoCount)
	menus, postType := r.Menus, r.PostType
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		rep := s.analyze(s.base, id, postType, menus, compose.MaxCalls)
		slog.InfoContext(s.base, "[Service] 사진 다시 분석 끝", "reviewId", id, "analyzed", rep.Analyzed, "missing", rep.Missing, "calls", rep.Calls)
	}()
	return s.photos(ctx, id)
}

/* lockAnalysis holds the review's analysis lock, so two runs never read the same photo twice. */
func (s *Service) lockAnalysis(id string) func() {
	m, _ := s.analyzing.LoadOrStore(id, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

/*
analyze reads the review's photos that have no analysis made for its post type, BatchSize to a call,
keeping each answer as it lands, then (but for a vlog, which lists no menu) looks once more at old food
photos of no known dish (readSides) and reads the menu boards among the analysed photos whose names and prices are not
read yet. reserve is how many of today's calls must stay for what comes after (the draft): a call
is made only while more than reserve remain. A failed call ends the run; the photos it did not
reach stay without analysis and the report says so. It never fails: the draft goes on regardless.
A run on a review deleted meanwhile (it runs without drafting_yn, so the delete does not wait for
it) stops quietly before its next call; the smaller photos it made go with the photo (sized).
*/
func (s *Service) analyze(ctx context.Context, id, postType string, menus []blocks.Menu, reserve int) compose.PhotoAnalysis {
	defer s.lockAnalysis(id)()
	rep := compose.PhotoAnalysis{Model: s.vision.Model()}
	photos, err := s.photos(ctx, id)
	if err != nil {
		rep.Note = fmt.Sprintf(AnalysisFailed, "사진 목록을 읽지 못함", 0)
		slog.WarnContext(ctx, "[Service] 사진 분석 전 사진 목록을 읽지 못함", "reviewId", id, "err", err)
		return rep
	}
	rep.Total = len(photos)
	var pending, sides []Photo
	for _, p := range photos {
		if p.AnalysisAt != nil && p.Analysis != nil && p.Analysis.For(postType) {
			rep.Reused++
			if sideUnchecked(p) {
				sides = append(sides, p)
			}
		} else {
			pending = append(pending, p)
		}
	}
	stopped := false
	for start := 0; start < len(pending) && !stopped; start += vision.BatchSize {
		batch := pending[start:min(start+vision.BatchSize, len(pending))]
		if s.gone(ctx, id) {
			return rep
		}
		if !s.callsLeft(ctx, reserve) {
			rep.Note = fmt.Sprintf(AnalysisNoCalls, len(pending)-start)
			break
		}
		in := s.inputs(ctx, id, batch, thumb.Thumb)
		if len(in) == 0 {
			continue
		}
		rep.Calls++
		got, err := s.vision.AnalyzeFor(ctx, postType, in, menus)
		if err != nil {
			rep.Note = fmt.Sprintf(AnalysisFailed, compose.Explain(err), len(pending)-start)
			slog.WarnContext(ctx, "[Service] 사진 분석 실패, 분석 없이 진행", "reviewId", id, "err", truncate(err.Error(), 500))
			stopped = true
			break
		}
		for _, p := range batch {
			x, ok := got[p.PhotoID]
			if !ok {
				continue
			}
			if err := s.store.SaveAnalysis(ctx, id, p.PhotoID, x); err != nil {
				slog.WarnContext(ctx, "[Service] 사진 분석을 저장하지 못함", "reviewId", id, "photoId", p.PhotoID, "err", err)
				continue
			}
			rep.Analyzed++
		}
	}
	goOn := !stopped && rep.Note == "" && postType != blocks.PostVlog
	rep.Missing = rep.Total - rep.Reused - rep.Analyzed
	if rep.Missing > 0 && rep.Note == "" {
		rep.Note = fmt.Sprintf(AnalysisSkipped, rep.Missing)
	}
	if goOn {
		s.readSides(ctx, id, postType, sides, menus, reserve, &rep)
		s.readMenus(ctx, id, reserve, &rep)
	}
	return rep
}

/*
sideUnchecked reports whether p is a photo the analysis called food of no known dish before it could
say side dish (T-40dp). A kind or a dish the owner set is never read again.
*/
func sideUnchecked(p Photo) bool {
	e := p.Effective
	return !p.Analysis.SideChecked && e.Kind != nil && *e.Kind == vision.KindFood && e.KindBy == vision.ByAnalysis && e.Menu == nil
}

/*
readSides reads sides, the photos sideUnchecked found, once more, since they may be side dishes. An
answer replaces the old analysis and marks it checked, so it happens once. A photo without an answer
(no calls left, a failed call, left out) keeps the analysis it had, and the note says so.
*/
func (s *Service) readSides(ctx context.Context, id, postType string, sides []Photo, menus []blocks.Menu, reserve int, rep *compose.PhotoAnalysis) {
	left := len(sides)
	for start := 0; start < len(sides); start += vision.BatchSize {
		batch := sides[start:min(start+vision.BatchSize, len(sides))]
		if s.gone(ctx, id) || !s.callsLeft(ctx, reserve) {
			break
		}
		in := s.inputs(ctx, id, batch, thumb.Thumb)
		if len(in) == 0 {
			continue
		}
		rep.Calls++
		got, err := s.vision.AnalyzeFor(ctx, postType, in, menus)
		if err != nil {
			slog.WarnContext(ctx, "[Service] 밑반찬인지 다시 보기 실패, 메뉴 모름으로 둠", "reviewId", id, "err", truncate(err.Error(), 500))
			break
		}
		for _, p := range batch {
			x, ok := got[p.PhotoID]
			if !ok {
				continue
			}
			if err := s.store.SaveAnalysis(ctx, id, p.PhotoID, x); err != nil {
				slog.WarnContext(ctx, "[Service] 사진 분석을 저장하지 못함", "reviewId", id, "photoId", p.PhotoID, "err", err)
				continue
			}
			rep.Reused--
			rep.Analyzed++
			left--
		}
	}
	if left > 0 && rep.Note == "" {
		rep.Note = fmt.Sprintf(AnalysisSides, left)
	}
}

/*
readMenus reads the names and prices of the analysed photos whose final kind is a menu board and
whose board is not read yet, at the preview size. A failure only leaves those boards unread.
*/
func (s *Service) readMenus(ctx context.Context, id string, reserve int, rep *compose.PhotoAnalysis) {
	photos, err := s.photos(ctx, id)
	if err != nil {
		return
	}
	var boards []Photo
	for _, p := range photos {
		if p.Analysis != nil && !p.Analysis.MenuRead && p.Effective.Kind != nil && *p.Effective.Kind == vision.KindMenuboard {
			boards = append(boards, p)
		}
	}
	for start := 0; start < len(boards); start += vision.BatchSize {
		batch := boards[start:min(start+vision.BatchSize, len(boards))]
		if s.gone(ctx, id) || !s.callsLeft(ctx, reserve) {
			return
		}
		in := s.inputs(ctx, id, batch, thumb.Preview)
		if len(in) == 0 {
			continue
		}
		rep.Calls++
		got, err := s.vision.ReadMenus(ctx, in)
		if err != nil {
			slog.WarnContext(ctx, "[Service] 메뉴판 읽기 실패", "reviewId", id, "err", truncate(err.Error(), 500))
			return
		}
		for _, p := range batch {
			m, ok := got[p.PhotoID]
			if !ok {
				continue
			}
			x := *p.Analysis
			x.MenuRead, x.MenuItems, x.MenuUnreadable = true, m.Items, m.Unreadable
			if err := s.store.SaveAnalysis(ctx, id, p.PhotoID, x); err != nil {
				slog.WarnContext(ctx, "[Service] 메뉴판 읽은 것을 저장하지 못함", "reviewId", id, "photoId", p.PhotoID, "err", err)
				continue
			}
			rep.MenuBoards++
		}
	}
}

/* gone reports whether the review was deleted; when it cannot tell, no, and the run goes on. */
func (s *Service) gone(ctx context.Context, id string) bool {
	r, err := s.store.Review(ctx, id)
	if err == nil && r == nil {
		slog.InfoContext(ctx, "[Service] 지운 리뷰라 사진 분석을 멈춤", "reviewId", id)
		return true
	}
	return false
}

/* callsLeft reports whether today's calls hold more than reserve; when it cannot tell, no. */
func (s *Service) callsLeft(ctx context.Context, reserve int) bool {
	u, err := s.llm.Usage(ctx)
	if err != nil {
		slog.WarnContext(ctx, "[Service] 남은 호출 수를 읽지 못해 사진 분석을 멈춤", "err", err)
		return false
	}
	return u.Remaining > reserve
}

/* inputs are the batch's photos in the given size, with the owner's word; a photo with no image is left out. */
func (s *Service) inputs(ctx context.Context, id string, batch []Photo, size string) []vision.Input {
	var out []vision.Input
	for _, p := range batch {
		data, err := s.sized(ctx, id, p, size)
		if err != nil {
			slog.WarnContext(ctx, "[Service] 분석할 작은 사진을 만들지 못함", "reviewId", id, "photoId", p.PhotoID, "err", err)
			continue
		}
		in := vision.Input{ID: p.PhotoID, JPEG: data}
		if p.Caption != nil {
			in.Caption = *p.Caption
		}
		if p.Menu != nil {
			in.Menu = *p.Menu
		}
		if p.Kind != nil {
			in.Kind = *p.Kind
		}
		out = append(out, in)
	}
	return out
}
