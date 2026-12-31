// Package compose runs one draft generation: the writer writes, the server normalizes and checks
// what it can without a model, the editor reviews against the checklist, and the writer fixes
// only what was pointed out. At most MaxRounds fixes; whatever the last review still finds stays
// in the report and the draft is saved as a DRAFT for the owner. A fix that comes back cut ends
// the rounds: the last whole draft is kept and the report says which round was cut. When the
// rounds end with ordered dishes still missing, the writer gets one short last fix for those
// dishes only (see fillMenus). RunFeedback starts the same rounds from a saved draft the writer
// rewrote by the owner's feedback.
package compose

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/editor"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

// MaxRounds is how many times the writer fixes the editor's issues: 3 since T-40cu (2 before),
// once the daily call limit was lifted (T-40cp). A draft whose issues went 8, 12, 6 over two fixes
// ended with most of the 6 on the edge of the guide, one more fix short of passing.
const MaxRounds = 3

// MaxCalls is the most Claude calls one generation makes: one draft (or one feedback rewrite),
// MaxRounds fixes, a review after each of the MaxRounds+1 drafts, the last fix for missing dishes
// and the one retry of a fix whose answer could not be read (FormatRetries, T-40cw). API retries,
// CLI fallbacks and the one retry of a fix whose call broke (reviseRetryWait) come on top.
const MaxCalls = 1 + MaxRounds + (MaxRounds + 1) + 1 + FormatRetries

/*
FormatRetries is how many times one generation sends a fix again because its answer could not be
put on the draft (writer.ReasonUnreadable), saying the shape was wrong (writer.ReviseAgain). v9's
third fix answered in full and was thrown away without one.
*/
const FormatRetries = 1

// Round is one review in the report's history.
type Round struct {
	Round        int      `json:"round"`
	FailedChecks []string `json:"failedChecks"`
	Issues       []string `json:"issues"`
	// BrokenChecks are the server checks the fix before this review broke: they passed on the draft
	// it was given and fail now (brokenBy). Their issues lead Issues with BrokenByFixMark.
	BrokenChecks []string `json:"brokenChecks,omitempty"`
}

/*
BrokenByFixMark leads the issue of a server check a fix broke (T-40cw: a fix of items 3 and 4 cut a
dish under MENU_DEPTH), so the next fix reads first what it undid.
*/
const BrokenByFixMark = "[이번 고치기로 새로 깨짐] "

/*
BrokenByFix is the fix round whose draft was kept with server checks it broke: they passed on the
draft before it. Set only when the saved draft still fails them (the rounds ended there).
*/
type BrokenByFix struct {
	Round  int      `json:"round"`
	Checks []string `json:"checks"`
}

// Report is the draft's editor_report: the server checks and the editor's checklist of the last
// review, what is left, and how the rounds went.
type Report struct {
	Rounds    int              `json:"rounds"`
	Passed    bool             `json:"passed"`
	Checks    []blocks.Finding `json:"checks"`
	Checklist []editor.Item    `json:"checklist"`
	Remaining []string         `json:"remaining"`
	History   []Round          `json:"history"`
	// Chars is the body's length the last checks counted (blocks.Chars).
	Chars int `json:"chars"`
	// Concept is the name of the posting concept the draft was written in.
	Concept string `json:"concept,omitempty"`
	// Images is how many photos the writer looked at as images.
	Images ImageReport `json:"images"`
	// Web is what the web search did: the facts with their pages, or why there was none.
	Web         WebReport `json:"web"`
	WriterModel string    `json:"writerModel,omitempty"`
	EditorModel string    `json:"editorModel,omitempty"`
	Backends    []string  `json:"backends,omitempty"`
	// EditedByOwner is set once the owner saves the draft by hand. Checks are then the server's
	// checks of that edit; the checklist stays the editor's last word on the generated text.
	EditedByOwner bool `json:"editedByOwner"`
	// EditorRemainingAtGeneration is Remaining as the generation left it (the editor's issues and
	// the failed server checks), kept by the owner's first save so an edit never hides what the
	// editor said. Null until the owner saves, and on drafts first saved before it was kept.
	EditorRemainingAtGeneration []string `json:"editorRemainingAtGeneration"`
	// EditorReviewedAfterEdit is false once the owner saved by hand: Passed then means only that
	// the server checks pass on the edit, since no editor read it. Absent on a generated draft.
	EditorReviewedAfterEdit *bool `json:"editorReviewedAfterEdit,omitempty"`
	// Truncated is set when a fix stopped at its output cap (max_tokens): that round was thrown
	// away and the draft is the last whole one, with its review's issues left in Remaining.
	Truncated *Truncation `json:"truncated,omitempty"`
	// Unapplied is set instead when a fix answered in full but could not be put on the draft (no
	// whole draft, or changed blocks that do not fit it). Nothing was cut, so the screen's
	// truncation notice does not show; Remaining says what happened.
	Unapplied *Truncation `json:"unapplied,omitempty"`
	// Interrupted is set instead when a fix's call broke (dropped stream, silence, a 5xx) and
	// its one retry failed too: no answer came, so nothing was cut or thrown away for its shape.
	Interrupted *Truncation `json:"interrupted,omitempty"`
	// BrokenByFix is set when the saved draft fails server checks its last fix broke (Round.BrokenChecks).
	BrokenByFix *BrokenByFix `json:"brokenByFix,omitempty"`
	// FormatRetry is the fix round sent once more because its answer could not be read (FormatRetries).
	FormatRetry *int `json:"formatRetry,omitempty"`
	// DroppedEdits are the edits of fix answers left out because they did not fit the draft, each
	// "[n번째 고침] " and the server's reason; the rest of those fixes was applied.
	DroppedEdits []string `json:"droppedEdits,omitempty"`
	// MissingMenus are the ordered dishes the saved draft's body never names (blocks.MissingMenus),
	// empty when none, so a screen can put them first.
	MissingMenus []string `json:"missingMenus"`
	// MenuFill is the last fix for missing dishes, set only when the rounds ended with some.
	MenuFill *MenuFill `json:"menuFill,omitempty"`
	// PhotoPlan is the reading of each photo the draft was judged against (blocks.PhotoPlan): the
	// photo analysis where there is one, else the first draft writer's, never a dish other than the
	// owner's tag. Empty when there was neither; PhotoPlanNote then says so. A screen may show it.
	PhotoPlan     []blocks.PhotoNote `json:"photoPlan"`
	PhotoPlanNote string             `json:"photoPlanNote,omitempty"`
	// PhotoOrder is set when the saved draft's photos stand exactly in upload order and there are
	// at least PhotoOrderMin of them: the writer likely did not place them. It is not a failure.
	PhotoOrder *PhotoOrder `json:"photoOrder,omitempty"`
	// Usage is every Claude call that made the draft (photo analysis, writer, editor, fixes, failed calls too) with
	// its tokens and cost, and their sum. Drafts made before it was kept have none.
	Usage *llm.UsageReport `json:"usage,omitempty"`
	// OwnerFeedback is set on a version made by RunFeedback: the version it started from, the
	// owner's feedback as given, and the writer's note on what it changed.
	OwnerFeedback *OwnerFeedback `json:"ownerFeedback,omitempty"`
	// PhotoAnalysis is how the photo analysis before the writer went; nil for a draft made before it.
	PhotoAnalysis *PhotoAnalysis `json:"photoAnalysis,omitempty"`
	// ExtraRequest is whether the draft followed the review's extra request, by the editor's last
	// review, set only when the review has one. Its note says too when the writer could not search.
	ExtraRequest *ExtraRequest `json:"extraRequest,omitempty"`
	// Plan is the photo plan the draft was written in (blocks.BuildPlan): the slots in order, the
	// photos left out and why, the menu board's list, and what the server put back in the plan
	// (Fixes, each with its draft). Nil when there was none; PlanNote then says why.
	Plan     *blocks.Plan `json:"plan,omitempty"`
	PlanNote string       `json:"planNote,omitempty"`
}

/*
PhotoAnalysis is the photo analysis step of one generation. Total photos; Reused already had an
analysis; Analyzed were read now; Missing are left without one (the answer skipped them, a call
failed, or the calls ran out). MenuBoards were read for names and prices. Calls is how many calls
it made. Note says why some are missing; the draft goes on either way.
*/
type PhotoAnalysis struct {
	Model      string `json:"model"`
	Total      int    `json:"total"`
	Reused     int    `json:"reused"`
	Analyzed   int    `json:"analyzed"`
	Missing    int    `json:"missing"`
	MenuBoards int    `json:"menuBoards"`
	Calls      int    `json:"calls"`
	Note       string `json:"note,omitempty"`
}

// ExtraRequest is the editor's verdict on the owner's extra request: Applied when what could be
// followed within the rules was, and a note on what was done and what was left out and why.
type ExtraRequest struct {
	Applied bool   `json:"applied"`
	Note    string `json:"note"`
}

/*
ExtraRequestMissing, ExtraRequestNoPlace and ExtraRequestCLI are extraRequest.note lines: the
editor's answer had no verdict, the review has no location to search with, or the writer ran on
the CLI, which cannot search.
*/
const (
	ExtraRequestMissing = "편집장 답에 추가 요청 판단(extraRequest)이 없어 반영 여부를 알 수 없습니다. 초안을 읽고 확인해 주세요."
	ExtraRequestNoPlace = "위치가 없어 웹 검색 없이 썼습니다. 요청이 바깥 사실을 찾아 달라는 것이었다면 그 부분은 빠졌을 수 있습니다."
	/* ExtraRequestNoPlaces is ExtraRequestNoPlace for a vlog without places. */
	ExtraRequestNoPlaces = "간 장소가 없어 웹 검색 없이 썼습니다. 요청이 바깥 사실을 찾아 달라는 것이었다면 그 부분은 빠졌을 수 있습니다."
	ExtraRequestCLI      = "웹 검색을 쓸 수 없는 경로(CLI)로 써서 검색 없이 썼습니다. 요청이 바깥 사실을 찾아 달라는 것이었다면 그 부분은 빠졌을 수 있습니다."
)

/*
extraRequest is the report's extraRequest after one editor review: nil when the review has no
request, else the editor's verdict (not applied with ExtraRequestMissing when it gave none) and,
when the writer did not search, why.
*/
func extraRequest(b blocks.Brief, v *editor.ExtraVerdict, web WebReport) *ExtraRequest {
	if strings.TrimSpace(b.ExtraRequest) == "" {
		return nil
	}
	x := ExtraRequest{Note: ExtraRequestMissing}
	if v != nil {
		x = ExtraRequest{Applied: v.Applied, Note: v.Note}
	}
	switch {
	case !b.Searchable() && b.Vlog():
		x.Note = strings.TrimSpace(x.Note + " " + ExtraRequestNoPlaces)
	case !b.Searchable():
		x.Note = strings.TrimSpace(x.Note + " " + ExtraRequestNoPlace)
	case !web.Searched:
		x.Note = strings.TrimSpace(x.Note + " " + ExtraRequestCLI)
	}
	return &x
}

/*
OwnerFeedback is the owner's feedback a version was rewritten from. AppliedNote is whether it held
to the end, by the editor's last review of the saved draft (Applied), not by the writer's first
answer (WriterNote), since a fix round may have put it back (T-40cs). Chain are the feedbacks of the
versions before that this one still follows, oldest first (ChainNote says when old ones were left
out for length). MenuBoardExclude are the menu board's dishes the feedbacks took out of the list,
kept for the next versions; MenuBoardIgnored the names that matched no line. SlotOrder is the order
of the plan's slots the feedbacks asked for (blocks.Plan.WithOrder), kept for the next versions too. LatestVersion is the
newest version when the run started; Branched marks a run from an older one.
*/
type OwnerFeedback struct {
	FromVersion      int            `json:"fromVersion"`
	Feedback         string         `json:"feedback"`
	AppliedNote      string         `json:"appliedNote"`
	Applied          *bool          `json:"applied,omitempty"`
	WriterNote       string         `json:"writerNote,omitempty"`
	Chain            []FeedbackLink `json:"chain"`
	ChainNote        string         `json:"chainNote,omitempty"`
	MenuBoardExclude []string       `json:"menuBoardExclude"`
	MenuBoardIgnored []string       `json:"menuBoardIgnored,omitempty"`
	MenuBoardNote    string         `json:"menuBoardNote,omitempty"`
	SlotOrder        []string       `json:"slotOrder,omitempty"`
	LatestVersion    int            `json:"latestVersion,omitempty"`
	Branched         bool           `json:"branched,omitempty"`
	BranchNote       string         `json:"branchNote,omitempty"`
}

// FeedbackLink is one earlier feedback of a version's chain: the version it made and the feedback.
type FeedbackLink struct {
	Version  int    `json:"version"`
	Feedback string `json:"feedback"`
}

/*
FeedbackRun is one feedback run: the version it starts from and the newest version, this run's
feedback, the chain of feedbacks that led to the base version (oldest first, collected along each
version's fromVersion), the menu board dishes that chain took out of the list, the slot order it asked for and the base
version's tags, which the new version keeps unless the feedback is about them.
*/
type FeedbackRun struct {
	FromVersion      int
	LatestVersion    int
	Feedback         string
	Earlier          []FeedbackLink
	MenuBoardExclude []string
	SlotOrder        []string
	Tags             []string
}

// MaxFeedbackChain is the most characters of the feedbacks one run carries; the oldest go first.
// 50000 since T-40cv (4000 before): a chain over 4000 dropped the oldest feedbacks, and the facts
// they gave went back to generic wording in the editor and the fix, though the owner had lifted the
// draft's call and output limits (T-40cp, T-40co). Past it, a dropped feedback's facts that the draft
// still holds stay sources (writer.OwnerFeedbackFacts, editor.OwnerFeedbackRules).
const MaxFeedbackChain = 50000

// Notes on the owner's feedback of a version.
const (
	// FeedbackNoteMissing is appliedNote when the writer's answer had no feedbackNote.
	FeedbackNoteMissing = "작가 답에 고친 내용 설명(feedbackNote)이 없습니다. 바뀐 부분을 앞 버전과 견주어 읽어 봐 주세요."
	// FeedbackVerdictMissing follows the writer's note when the editor's last review gave no verdict.
	FeedbackVerdictMissing = "편집장 마지막 검수에 의견 반영 판단(ownerFeedback)이 없어 위 설명은 작가 첫 답 기준입니다. 마지막 초안에 의견이 남았는지 읽어 봐 주세요."
	FeedbackChainTrimmed   = "이전 의견이 합쳐 %d자를 넘어 오래된 의견 %d개를 빼고 작가와 편집장에게 넘겼습니다."
	MenuBoardIgnoredNote   = "의견으로 뺄 메뉴(%s)가 메뉴판 목록에 없어 무시했습니다."
	BranchedNote           = "최신 버전(%d)이 아닌 버전 %d에서 갈라진 버전입니다."
)

// PhotoOrder marks a draft whose photos kept the upload order.
type PhotoOrder struct {
	SameAsUpload bool `json:"sameAsUpload"`
}

// PhotoOrderMin is the fewest photos for which upload order in the draft is worth marking.
const PhotoOrderMin = 5

// PhotoPlanMissing is photoPlanNote when the writer's answer had no photo plan.
const PhotoPlanMissing = "작가 답에 사진 파악(photoPlan)이 없어 사진마다 무엇으로 보았는지 남기지 못했습니다."

/*
photoOrder marks doc when its image blocks are the photos of c, each once, in c's upload order,
and there are at least PhotoOrderMin photos. Nil otherwise, and always while the photo plan places
the photos: the order is then the server's.
*/
func photoOrder(doc blocks.Document, c blocks.Context) *PhotoOrder {
	if len(c.Files) < PhotoOrderMin || c.Placing() {
		return nil
	}
	var got []string
	for _, b := range doc.Blocks {
		if b.Type == blocks.TypeImage {
			got = append(got, b.File)
		}
	}
	if !slices.Equal(got, c.Files) {
		return nil
	}
	return &PhotoOrder{SameAsUpload: true}
}

// MenuFill is the short last fix that adds a paragraph per missing dish. Missing are the dishes it
// was asked for; Applied is false when its draft was kept out (Reason says why) and the draft
// before it stays.
type MenuFill struct {
	Missing []string `json:"missing"`
	Applied bool     `json:"applied"`
	Reason  string   `json:"reason,omitempty"`
}

/*
MenuFillFailed, MenuFillStillMissing and MenuFillNewFailure are menuFill.reason when the last fix
for the missing dishes is kept out and the draft it was given stays.
*/
const (
	MenuFillFailed       = "메뉴를 채우는 마지막 고치기에서 %s. 직전 초안을 두었으니 빠진 메뉴(%s)는 직접 더해 주세요."
	MenuFillStillMissing = "메뉴를 채우는 마지막 고치기에서도 시킨 메뉴(%s)가 빠졌어요. 직전 초안을 두었으니 직접 더해 주세요."
	MenuFillNewFailure   = "메뉴를 채우는 마지막 고치기에서 다른 서버 검사(%s)가 새로 걸렸어요. 직전 초안을 두었으니 빠진 메뉴(%s)는 직접 더해 주세요."
)

// MenuFillNote is the line Remaining gets when the dishes were added after the editor's last
// review: no model checked the new paragraphs, so the owner reads them.
const MenuFillNote = "[메뉴 채우기] 빠진 메뉴(%s) 문단을 마지막에 더했고 편집장 검수는 거치지 않았습니다. 더한 문단을 읽어 봐 주세요."

// Truncation is the fix round whose answer was thrown away. Reason is max_tokens (the call
// stopped at the cap, Report.Truncated), unreadable (the answer could not be put on the draft,
// Report.Unapplied) or interrupted (the call broke twice, Report.Interrupted).
type Truncation struct {
	Round     int    `json:"round"`
	Reason    string `json:"reason"`
	MaxTokens int    `json:"maxTokens"`
}

// TruncatedNote is the line Remaining gets when a fix was cut, so the screen that lists what is
// left shows it too.
const TruncatedNote = "[작가 고침 잘림] %d번째 고침 답이 출력 한도(%d토큰)에 닿아 잘려서 그 고침을 버리고 직전 초안을 두었습니다. 위 지적은 직접 고치거나 다시 만들어 주세요."

// UnappliedNote is the line Remaining gets when a fix answered but its changes could not be put
// on the draft. It never speaks of the output cap: the answer was not cut.
const UnappliedNote = "[작가 고침 못 붙임] %d번째 고침 답의 바뀐 부분을 초안에 붙이지 못해 그 고침을 버리고 직전 초안을 두었습니다. 위 지적은 직접 고치거나 다시 만들어 주세요."

// InterruptedNote is the line Remaining gets when a fix's call broke and its retry failed too.
const InterruptedNote = "[작가 고침 끊김] %d번째 고치기 호출이 끊겨 멈춤: 한 번 더 불렀지만 또 실패해서 직전 초안을 두었습니다. 위 지적은 직접 고치거나 다시 만들어 주세요."

// ReasonInterrupted is Truncation.Reason of a fix whose call broke twice.
const ReasonInterrupted = "interrupted"

/*
reviseRetryWait is the pause before a fix whose call broke (llm.Transient) is sent once more.
Tests shorten it.
*/
var reviseRetryWait = 3 * time.Second

// What the owner reads when a generation fails (draftError), by cause. The screen puts its own
// "초안을 만들지 못했어요" before it, so none of them says that again. The daily limit and the other
// service errors keep their own detail.
const (
	// MsgTooLong is a first draft cut at its output cap: there is no whole draft to keep.
	MsgTooLong = "글이 너무 길어 답이 잘렸어요. 사진 수나 포인트를 줄여 다시 해 보세요."
	// MsgUnreadable is an answer of the writer or the editor that could not be read.
	MsgUnreadable = "답을 읽지 못했어요. 다시 만들어 보세요."
	// MsgRefused is an answer the model refused to give.
	MsgRefused = "모델이 이 요청에는 답하지 않았어요. 포인트나 사진 설명을 바꿔 다시 해 보세요."
	// MsgTimeout is a call that did not finish in time, through the API or the CLI.
	MsgTimeout = "답이 너무 오래 걸려 멈췄어요. 잠시 뒤 다시 해 보세요."
	// MsgFailed is any other failure.
	MsgFailed = "중간에 문제가 생겼어요. 잠시 뒤 다시 해 보세요."
)

// ImageReport says how many photos went to the writer as images. Note is set when some or all
// were known by name and caption only.
type ImageReport struct {
	Sent  int    `json:"sent"`
	Total int    `json:"total"`
	Note  string `json:"note,omitempty"`
}

// WebReport is the "웹에서 찾은 정보" of a draft. Facts are the ones whose page the search really
// returned; Dropped are facts the writer named without such a page, which the draft may not use.
type WebReport struct {
	Searched bool             `json:"searched"`
	Note     string           `json:"note,omitempty"`
	Searches int              `json:"searches"`
	Queries  []string         `json:"queries"`
	Facts    []blocks.WebFact `json:"facts"`
	Dropped  []blocks.WebFact `json:"dropped"`
	Sources  []llm.Source     `json:"sources"`
}

/*
Result is a finished generation. Tags are the draft's suggested tags (blocks.SuggestTags), never
nil; they are not blocks, so no check, length or fix round reads them. MainMenu is the dish the
writer called the main one, as it wrote it, empty when it named none; no fix round changes it.
*/
type Result struct {
	Doc      blocks.Document
	Report   Report
	Tags     []string
	MainMenu string `json:",omitempty"`
}

// Run writes, reviews and fixes one draft.
func Run(ctx context.Context, w *writer.Writer, e *editor.Editor, b blocks.Brief) (Result, error) {
	out, err := w.Write(ctx, b)
	var cut *writer.TruncatedError
	if errors.As(err, &cut) {
		return Result{}, fmt.Errorf("작가 첫 초안: %w", err)
	}
	if err != nil {
		return Result{}, fmt.Errorf("작가: %w", err)
	}
	rep := Report{WriterModel: out.Model, History: []Round{}, Concept: b.Concept.Name,
		Images: imageReport(b, out.Images), Web: webReport(b, out)}
	planReport(&rep, b)
	addBackend(&rep, out.Backend)
	b.WebFacts = out.WebFacts
	b.PhotoPlan = blocks.PhotoPlan(b.Photos, out.PhotoPlan)
	rep.PhotoPlan = b.PhotoPlan
	if len(b.PhotoPlan) == 0 {
		rep.PhotoPlanNote = PhotoPlanMissing
		slog.WarnContext(ctx, "[compose] 작가 답에 photoPlan이 없음", "photos", len(b.Photos))
	}
	res, err := rounds(ctx, w, e, b, out, rep)
	res.Tags = blocks.SuggestTags(out.Tags, b.TagFacts())
	res.MainMenu = out.MainMenu
	return res, err
}

/*
RunFeedback writes the next version of base, a saved draft (the owner's edit when they saved one),
from the owner's feedback, then normalizes, checks, reviews and fixes it like Run. prev is base's
report: its verified web facts go to the writer as they are, and so does its photo plan, except that
the photo analysis and the owner's tags of the photos now win over it (blocks.PhotoPlan). The facts
the rewrite found are added to them. The feedbacks of the chain and this run's (ownerChain) go on
the brief, so the writer, every fix and every review read them; the menu board dishes the chain and
this answer took out of the list are taken out of the plan, so Arrange puts the list back without
them. A slot order the chain or this answer asked for is the plan's order the same way. The rewrite has no whole draft to fall back on, so a cut or unreadable answer fails like a
first draft does and no version is made. The new version keeps the base's tags (fb.Tags) unless the
answer gives tags, which the writer does only for a feedback about them (writer.FeedbackTags).
*/
func RunFeedback(ctx context.Context, w *writer.Writer, e *editor.Editor, b blocks.Brief, base blocks.Document, prev Report, fb FeedbackRun) (Result, error) {
	b.PhotoPlan = blocks.PhotoPlan(b.Photos, blocks.CleanPhotoPlan(prev.PhotoPlan, b.Context().Files))
	b.WebFacts = prev.Web.Facts
	b.KeepPhotos = prev.EditedByOwner
	b.Tags = fb.Tags
	of := &OwnerFeedback{FromVersion: fb.FromVersion, Feedback: fb.Feedback, LatestVersion: fb.LatestVersion, MenuBoardExclude: []string{}}
	if fb.LatestVersion > fb.FromVersion {
		of.Branched, of.BranchNote = true, fmt.Sprintf(BranchedNote, fb.LatestVersion, fb.FromVersion)
	}
	b.OwnerFeedback, of.Chain, of.ChainNote = ownerChain(fb.Earlier, fb.Feedback)
	var ignored []string
	if len(fb.MenuBoardExclude) > 0 {
		b.Plan, _, ignored = b.Plan.WithoutMenus(fb.MenuBoardExclude)
	}
	of.SlotOrder = fb.SlotOrder
	if !b.Vlog() {
		b.Plan, _ = b.Plan.WithOrder(fb.SlotOrder)
	}
	out, err := w.Feedback(ctx, b, base)
	if err != nil {
		return Result{}, fmt.Errorf("작가 의견 반영: %w", err)
	}
	var applied, unknown []string
	if len(out.MenuBoardExclude) > 0 && !b.KeepPhotos {
		b.Plan, applied, unknown = b.Plan.WithoutMenus(out.MenuBoardExclude)
	}
	if !b.KeepPhotos && !b.Vlog() {
		if p, ok := b.Plan.WithOrder(out.SlotOrder); ok {
			b.Plan, of.SlotOrder = p, p.SlotNames()
		}
	}
	of.MenuBoardExclude = keepNames(fb.MenuBoardExclude, applied)
	of.MenuBoardIgnored = keepNames(ignored, unknown)
	if len(of.MenuBoardIgnored) > 0 {
		of.MenuBoardNote = fmt.Sprintf(MenuBoardIgnoredNote, strings.Join(of.MenuBoardIgnored, ", "))
		slog.InfoContext(ctx, "[compose] 의견으로 뺄 메뉴가 메뉴판 목록에 없어 무시함", "names", len(of.MenuBoardIgnored))
	}
	of.WriterNote = cmp.Or(out.FeedbackNote, FeedbackNoteMissing)
	of.AppliedNote = of.WriterNote
	rep := Report{WriterModel: out.Model, History: []Round{}, Concept: b.Concept.Name, Images: imageReport(b, out.Images), Web: webReport(b, out),
		PhotoPlan: b.PhotoPlan, OwnerFeedback: of}
	planReport(&rep, b)
	if len(rep.PhotoPlan) == 0 {
		rep.PhotoPlanNote = cmp.Or(prev.PhotoPlanNote, PhotoPlanMissing)
	}
	rep.Web.Facts = append(append([]blocks.WebFact{}, b.WebFacts...), out.WebFacts...)
	addBackend(&rep, out.Backend)
	b.WebFacts = rep.Web.Facts
	res, err := rounds(ctx, w, e, b, out, rep)
	res.MainMenu = out.MainMenu
	res.Tags = append([]string{}, fb.Tags...)
	if len(out.Tags) > 0 {
		res.Tags = blocks.SuggestRewrittenTags(out.Tags, fb.Tags, b.TagFacts())
	}
	return res, err
}

/*
ownerChain is what a run carries of the owner's feedbacks: the earlier ones and this one, oldest
first, at most MaxFeedbackChain characters together. The oldest earlier ones go first when they are
too long, and the note says how many went; this run's feedback always stays. kept are the earlier
ones that stayed.
*/
func ownerChain(earlier []FeedbackLink, current string) (all []string, kept []FeedbackLink, note string) {
	kept = []FeedbackLink{}
	total := utf8.RuneCountInString(current)
	start := len(earlier)
	for start > 0 && total+utf8.RuneCountInString(earlier[start-1].Feedback) <= MaxFeedbackChain {
		start--
		total += utf8.RuneCountInString(earlier[start].Feedback)
	}
	for _, l := range earlier[start:] {
		if strings.TrimSpace(l.Feedback) == "" {
			continue
		}
		kept = append(kept, l)
		all = append(all, l.Feedback)
	}
	if start > 0 {
		note = fmt.Sprintf(FeedbackChainTrimmed, MaxFeedbackChain, start)
	}
	return append(all, current), kept, note
}

/* keepNames are the names of a then b, each once (spaces and case do not count), never nil. */
func keepNames(a, b []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, n := range append(slices.Clone(a), b...) {
		k := strings.ToLower(strings.Join(strings.Fields(n), ""))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, n)
	}
	return out
}

/*
feedbackVerdict puts the editor's verdict on the owner's feedbacks in the report: the note of the
review of the draft that is kept, so appliedNote says whether the feedback held through the fixes.
With no verdict it keeps the writer's note and says the editor gave none.
*/
func feedbackVerdict(of *OwnerFeedback, v *editor.ExtraVerdict) {
	if of == nil {
		return
	}
	if v == nil {
		of.Applied = nil
		of.AppliedNote = of.WriterNote + " " + FeedbackVerdictMissing
		return
	}
	of.Applied = new(v.Applied)
	of.AppliedNote = cmp.Or(v.Note, of.WriterNote)
}

/*
rounds normalizes the writer's first answer out, then checks, reviews and fixes it up to
MaxRounds times, fills dishes still missing, and finishes rep.
*/
func rounds(ctx context.Context, w *writer.Writer, e *editor.Editor, b blocks.Brief, out writer.Output, rep Report) (Result, error) {
	c := b.Context()
	var cut *writer.TruncatedError
	doc, notes := blocks.Normalize(out.Doc, c)
	doc = arrange(doc, c, 1, &rep)
	var checks, before []blocks.Finding
	var others, asked []string
	formatRetries := FormatRetries
	for round := 0; ; round++ {
		checks = blocks.Check(doc, c, notes)
		review, err := e.Check(ctx, b, doc, checks, asked)
		if err != nil {
			return Result{}, fmt.Errorf("편집장 %d번째 검수: %w", round+1, err)
		}
		rep.EditorModel = review.Model
		rep.ExtraRequest = extraRequest(b, review.ExtraRequest, rep.Web)
		feedbackVerdict(rep.OwnerFeedback, review.OwnerFeedback)
		addBackend(&rep, review.Backend)
		others = review.Issues()
		if round == 0 {
			for _, f := range out.Dropped {
				others = append(others, fmt.Sprintf("[웹 출처] 검색 결과에서 출처를 찾지 못한 사실이라 쓰면 안 됨: %s", f.Fact))
			}
		}
		broken := brokenBy(before, checks)
		rep.BrokenByFix = nil
		if len(broken) > 0 {
			rep.BrokenByFix = &BrokenByFix{Round: round, Checks: broken}
			slog.WarnContext(ctx, "[compose] 작가 고치기가 통과하던 서버 검사를 새로 깨뜨림", "round", round, "checks", broken)
		}
		issues := append(serverIssues(checks, broken), others...)
		rep.History = append(rep.History, Round{Round: round + 1, FailedChecks: failedCodes(checks), Issues: issues, BrokenChecks: broken})
		rep.Rounds, rep.Checks, rep.Checklist = round, checks, review.Items
		rep.Chars = blocks.Chars(doc, c)
		rep.Remaining = issues
		rep.Passed = len(issues) == 0
		if rep.Passed || round == MaxRounds {
			break
		}
		asked = issues
		fixed, retried, err := revise(ctx, w, b, doc, issues, round+1)
		if errors.As(err, &cut) && cut.Reason == writer.ReasonUnreadable && formatRetries > 0 && ctx.Err() == nil {
			formatRetries--
			rep.FormatRetry = new(round + 1)
			slog.WarnContext(ctx, "[compose] 작가 고침 답을 읽지 못해 형식이 틀렸다고 알리고 한 번 더 부름", "round", round+1, "err", cut.Err)
			again, err2 := w.ReviseAgain(ctx, b, doc, issues, cut.Err.Error())
			switch {
			case err2 == nil:
				fixed, err = again, nil
			case errors.As(err2, new(*writer.TruncatedError)):
				err = err2
			default:
				slog.WarnContext(ctx, "[compose] 형식을 알린 고치기 호출도 실패함", "round", round+1, "err", err2)
			}
		}
		if errors.As(err, &cut) {
			slog.WarnContext(ctx, "[compose] 작가 고침 답을 쓰지 못해 직전 초안을 둠", "round", round+1, "reason", cut.Reason,
				"maxTokens", cut.MaxTokens, "err", cut.Err)
			t := &Truncation{Round: round + 1, Reason: cut.Reason, MaxTokens: cut.MaxTokens}
			if cut.Reason == writer.ReasonMaxTokens {
				rep.Truncated = t
			} else {
				rep.Unapplied = t
			}
			rep.Remaining = append(append([]string{}, issues...), thrownFixNotes(&rep)...)
			rep.Passed = false
			break
		}
		if err != nil && retried && ctx.Err() == nil {
			slog.WarnContext(ctx, "[compose] 작가 고치기 호출이 다시 불러도 실패해 직전 초안을 둠", "round", round+1, "err", err)
			rep.Interrupted = &Truncation{Round: round + 1, Reason: ReasonInterrupted, MaxTokens: w.MaxTokens()}
			rep.Remaining = append(append([]string{}, issues...), thrownFixNotes(&rep)...)
			rep.Passed = false
			break
		}
		if err != nil {
			return Result{}, fmt.Errorf("작가 %d번째 고침: %w", round+1, err)
		}
		if len(fixed.DroppedEdits) > 0 {
			slog.WarnContext(ctx, "[compose] 작가 고침 중 초안에 맞지 않는 것만 빼고 붙임", "round", round+1, "dropped", fixed.DroppedEdits)
			for _, d := range fixed.DroppedEdits {
				rep.DroppedEdits = append(rep.DroppedEdits, fmt.Sprintf("[%d번째 고침] %s", round+1, d))
			}
		}
		addBackend(&rep, fixed.Backend)
		before = checks
		doc, notes = blocks.Normalize(fixed.Doc, c)
		doc = arrange(doc, c, round+2, &rep)
	}
	rep.MissingMenus = blocks.MissingMenus(doc, c)
	/* A vlog only has to say its dishes; no paragraphs are added for them. */
	if len(rep.MissingMenus) > 0 && !b.Vlog() {
		doc = fillMenus(ctx, w, b, doc, checks, others, &rep)
	}
	if rep.Remaining == nil {
		rep.Remaining = []string{}
	}
	rep.PhotoOrder = photoOrder(doc, c)
	return Result{Doc: doc, Report: rep}, nil
}

/*
planReport puts the brief's photo plan in the report, with no fixes yet, or why there is none. A
rewrite of a draft the owner placed by hand keeps their photos (KeepPhotos): the plan then only
says which photos count as used.
*/
func planReport(rep *Report, b blocks.Brief) {
	if b.Plan == nil {
		rep.PlanNote = b.PlanNote
		return
	}
	p := *b.Plan
	p.Fixes = []string{}
	rep.Plan = &p
	if b.KeepPhotos {
		rep.PlanNote = PlanKept
	}
}

// PlanKept is planNote of a rewrite of a draft the owner placed by hand: the server did not move its photos.
const PlanKept = "주인이 직접 고친 초안을 다시 쓴 버전이라 사진 자리는 그대로 두었습니다(배치 계획으로 바로잡지 않음)."

/*
arrange puts the photos of draft n (1 is the writer's first answer) back in the photo plan
(blocks.Arrange) and keeps what it fixed in the report's plan.
*/
func arrange(doc blocks.Document, c blocks.Context, n int, rep *Report) blocks.Document {
	doc, fixes := blocks.Arrange(doc, c, n == 1)
	for _, f := range fixes {
		rep.Plan.Fixes = append(rep.Plan.Fixes, fmt.Sprintf("[%d번째 초안] %s", n, f))
	}
	return doc
}

/*
thrownFixNotes is the Remaining line of a fix round that was thrown away: TruncatedNote only when
it stopped at max_tokens, UnappliedNote when its answer could not be put on the draft.
*/
func thrownFixNotes(rep *Report) []string {
	switch {
	case rep.Truncated != nil:
		return []string{fmt.Sprintf(TruncatedNote, rep.Truncated.Round, rep.Truncated.MaxTokens)}
	case rep.Unapplied != nil:
		return []string{fmt.Sprintf(UnappliedNote, rep.Unapplied.Round)}
	case rep.Interrupted != nil:
		return []string{fmt.Sprintf(InterruptedNote, rep.Interrupted.Round)}
	}
	return nil
}

/*
revise runs fix round n. A call that broke (llm.Transient) is sent once more after reviseRetryWait;
retried says so, and the second try's error, whatever it is, is the one returned. A caller that
gave up is never retried.
*/
func revise(ctx context.Context, w *writer.Writer, b blocks.Brief, doc blocks.Document, issues []string, n int) (writer.Output, bool, error) {
	fixed, err := w.Revise(ctx, b, doc, issues)
	if !llm.Transient(err) || ctx.Err() != nil {
		return fixed, false, err
	}
	slog.WarnContext(ctx, "[compose] 작가 고치기 호출이 끊겨 한 번 더 부름", "round", n, "wait", reviseRetryWait.String(), "err", err)
	t := time.NewTimer(reviseRetryWait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return writer.Output{}, false, err
	case <-t.C:
	}
	fixed, err = w.Revise(ctx, b, doc, issues)
	return fixed, true, err
}

/*
Explain is the draftError of a failed generation: one of the messages above, the Korean detail of
a service error (the daily limit, a missing concept). The error itself, with backend, status and the CLI's English, goes only to the log
and to yu_llm_call.
*/
func Explain(err error) string {
	if cut, ok := errors.AsType[*writer.TruncatedError](err); ok && cut.Reason == writer.ReasonMaxTokens {
		return MsgTooLong
	}
	if ce, ok := errors.AsType[*llm.CallError](err); ok {
		switch ce.Type {
		case llm.StopMaxTokens:
			return MsgTooLong
		case llm.TypeRefusal:
			return MsgRefused
		case llm.TypeTimeout:
			return MsgTimeout
		}
		return MsgFailed
	}
	if errors.Is(err, llm.ErrUnreadable) {
		return MsgUnreadable
	}
	if re, ok := errors.AsType[*response.Error](err); ok {
		return re.Detail
	}
	return MsgFailed
}

/*
fillMenus runs the writer's last fix for the dishes the rounds left out and keeps its draft only
when fewer dishes are missing and no other server check fails that did not before. The new draft
gets the server checks again but no editor review, so Remaining says so and the report does not
pass. A fix that fails or comes back cut keeps the draft it was given, and the report says why.
*/
func fillMenus(ctx context.Context, w *writer.Writer, b blocks.Brief, doc blocks.Document, checks []blocks.Finding, others []string,
	rep *Report) blocks.Document {
	c := b.Context()
	fill := &MenuFill{Missing: rep.MissingMenus}
	rep.MenuFill = fill
	fixed, err := w.FillMenus(ctx, b, doc, rep.MissingMenus)
	if err != nil {
		slog.WarnContext(ctx, "[compose] 빠진 메뉴 채우기가 실패해 직전 초안을 둠", "missing", rep.MissingMenus, "err", err)
		fill.Reason = fillFailed(err, rep.MissingMenus)
		return doc
	}
	addBackend(rep, fixed.Backend)
	next, notes := blocks.Normalize(fixed.Doc, c)
	next, fixes := blocks.Arrange(next, c, false)
	nextChecks := blocks.Check(next, c, notes)
	left := blocks.MissingMenus(next, c)
	if len(left) >= len(rep.MissingMenus) {
		fill.Reason = fmt.Sprintf(MenuFillStillMissing, strings.Join(left, ", "))
		return doc
	}
	if !failsNoMore(checks, nextChecks) {
		fill.Reason = fmt.Sprintf(MenuFillNewFailure, strings.Join(newFailures(checks, nextChecks), ", "), strings.Join(rep.MissingMenus, ", "))
		return doc
	}
	fill.Applied = true
	for _, f := range fixes {
		rep.Plan.Fixes = append(rep.Plan.Fixes, "[메뉴 채우기] "+f)
	}
	rep.Checks, rep.Chars, rep.MissingMenus = nextChecks, blocks.Chars(next, c), left
	rep.Remaining = append(append(failedIssues(nextChecks), others...), fmt.Sprintf(MenuFillNote, strings.Join(fill.Missing, ", ")))
	rep.Remaining = append(rep.Remaining, thrownFixNotes(rep)...)
	rep.Passed = false
	return next
}

/*
fillFailed is menuFill.reason for a last fix that did not answer. The draft is already saved by
then, so unlike Explain it never asks to make the draft again: it says what happened to that fix
and which dishes to add by hand.
*/
func fillFailed(err error, missing []string) string {
	what := "중간에 문제가 생겼어요"
	if cut, ok := errors.AsType[*writer.TruncatedError](err); ok {
		what = "답을 읽지 못했어요"
		if cut.Reason == writer.ReasonMaxTokens {
			what = "답이 출력 한도에 닿아 잘렸어요"
		}
	} else if ce, ok := errors.AsType[*llm.CallError](err); ok {
		switch ce.Type {
		case llm.StopMaxTokens:
			what = "답이 출력 한도에 닿아 잘렸어요"
		case llm.TypeRefusal:
			what = "모델이 답하지 않았어요"
		case llm.TypeTimeout:
			what = "답이 너무 오래 걸려 멈췄어요"
		}
	} else if errors.Is(err, llm.ErrUnreadable) {
		what = "답을 읽지 못했어요"
	} else if re, ok := errors.AsType[*response.Error](err); ok {
		what = "작가를 부르지 못했어요(" + strings.TrimSuffix(re.Detail, ".") + ")"
	}
	return fmt.Sprintf(MenuFillFailed, what, strings.Join(missing, ", "))
}

/* newFailures are the codes that fail in after, other than the dishes, and did not fail in before. */
func newFailures(before, after []blocks.Finding) []string {
	failed := map[string]bool{}
	for _, code := range failedCodes(before) {
		failed[code] = true
	}
	out := []string{}
	for _, code := range failedCodes(after) {
		if code != blocks.CheckMenus && !failed[code] {
			out = append(out, code)
		}
	}
	return out
}

/* failsNoMore reports whether every check that fails in after, other than the dishes, failed in before too. */
func failsNoMore(before, after []blocks.Finding) bool {
	return len(newFailures(before, after)) == 0
}

/*
Recheck is the report after the owner edits a draft by hand: the server checks run again on the
edit and say what is left. The editor's checklist and the history stay as they were, as a record
of the generated text, and the first save keeps the generation's Remaining in
EditorRemainingAtGeneration; the owner's edit is not sent to a model, so EditorReviewedAfterEdit
is false.
*/
func Recheck(prev Report, doc blocks.Document, c blocks.Context, notes []string) Report {
	r := prev
	if !prev.EditedByOwner && r.EditorRemainingAtGeneration == nil {
		r.EditorRemainingAtGeneration = append([]string{}, prev.Remaining...)
	}
	r.EditorReviewedAfterEdit = new(false)
	c.Plan = prev.Plan
	r.Checks = blocks.Check(doc, c, notes)
	r.Chars = blocks.Chars(doc, c)
	r.EditedByOwner = true
	r.Remaining = failedIssues(r.Checks)
	r.Passed = len(r.Remaining) == 0
	r.MissingMenus = blocks.MissingMenus(doc, c)
	if r.History == nil {
		r.History = []Round{}
	}
	if r.PhotoPlan == nil {
		r.PhotoPlan = []blocks.PhotoNote{}
	}
	r.PhotoOrder = photoOrder(doc, c)
	return r
}

func imageReport(b blocks.Brief, sent int) ImageReport {
	r := ImageReport{Sent: sent, Total: len(b.Photos)}
	if b.Plan != nil {
		r.Total = len(b.Plan.Files())
	}
	switch {
	case sent == 0:
		r.Note = "사진 없이 씀(사진 이름·설명만 보고 씀)"
	case sent < r.Total:
		r.Note = fmt.Sprintf("%d장은 이미지 없이 이름·설명만 보고 씀", r.Total-sent)
	}
	return r
}

func webReport(b blocks.Brief, out writer.Output) WebReport {
	w := WebReport{Searched: out.Searched, Searches: out.Searches, Queries: out.Queries, Facts: out.WebFacts, Dropped: out.Dropped,
		Sources: out.Sources}
	switch {
	case !b.Searchable() && b.Vlog():
		w.Note = "간 장소가 없어 웹 검색 안 함"
	case !b.Searchable():
		w.Note = "위치가 없어 웹 검색 안 함"
	case !out.Searched:
		w.Note = "웹 검색 없음(CLI로 씀)"
	}
	if w.Queries == nil {
		w.Queries = []string{}
	}
	if w.Facts == nil {
		w.Facts = []blocks.WebFact{}
	}
	if w.Dropped == nil {
		w.Dropped = []blocks.WebFact{}
	}
	if w.Sources == nil {
		w.Sources = []llm.Source{}
	}
	return w
}

/*
brokenBy are the codes of the checks that pass in before and fail in after: what the fix between
them broke. None when there is no before (the first draft).
*/
func brokenBy(before, after []blocks.Finding) []string {
	passed := map[string]bool{}
	for _, f := range before {
		if f.Pass {
			passed[f.Code] = true
		}
	}
	var out []string
	for _, f := range after {
		if !f.Pass && passed[f.Code] {
			out = append(out, f.Code)
		}
	}
	return out
}

/*
serverIssues are the failed checks' issues as failedIssues writes them, the broken ones first with
BrokenByFixMark, so the next fix reads them before anything else.
*/
func serverIssues(fs []blocks.Finding, broken []string) []string {
	var first, rest []blocks.Finding
	for _, f := range fs {
		if slices.Contains(broken, f.Code) {
			first = append(first, f)
		} else {
			rest = append(rest, f)
		}
	}
	out := []string{}
	for _, x := range failedIssues(first) {
		out = append(out, BrokenByFixMark+x)
	}
	return append(out, failedIssues(rest)...)
}

func failedIssues(fs []blocks.Finding) []string {
	out := []string{}
	for _, f := range fs {
		for _, x := range f.Issues {
			if !f.Pass {
				out = append(out, fmt.Sprintf("[서버 검사: %s] %s", f.Name, x))
			}
		}
	}
	return out
}

func failedCodes(fs []blocks.Finding) []string {
	out := []string{}
	for _, f := range fs {
		if !f.Pass {
			out = append(out, f.Code)
		}
	}
	return out
}

func addBackend(r *Report, b string) {
	if b == "" {
		return
	}
	for _, x := range r.Backends {
		if x == b {
			return
		}
	}
	r.Backends = append(r.Backends, b)
}
