package reviews

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
)

// Results the desktop app reports after it tried to save, schedule or publish a draft in the blog
// editor. Apps up to 0.1.15 know the first two only.
const (
	ResultSaved     = "SAVED"
	ResultFailed    = "FAILED"
	ResultScheduled = "SCHEDULED"
	ResultPublished = "PUBLISHED"
)

// Bounds of a save report.
const (
	MaxSaveError  = 500
	MaxAppVersion = 30
	/* maxScheduleAhead only keeps a nonsense time out; how far ahead a post may go is Naver's rule. */
	maxScheduleAhead = 2 * 365 * 24 * time.Hour
)

// Errors of the desktop app's API, after REVIEW027 (REVIEW024 is the memo refusal).
var (
	ErrNotExportable = &response.Error{Status: http.StatusConflict, Code: "REVIEW028",
		Detail: "확정한 리뷰만 내보내거나 임시저장 결과를 알릴 수 있습니다."}
	ErrDraftVersion = &response.Error{Status: http.StatusConflict, Code: "REVIEW029",
		Detail: "확정한 초안 버전과 다릅니다. 내보내기를 다시 받아 주세요."}
)

/*
exportable is nil for the statuses whose confirmed draft the desktop app may fetch and put on Naver.
A scheduled or published one is refused, so the same post does not go out twice.
*/
func exportable(status string) error {
	switch status {
	case StatusConfirmed, StatusSaved:
		return nil
	case StatusScheduled, StatusPublished:
		return ErrPublished
	}
	return ErrNotExportable
}

/* statuses are every review status, the only values the list filter takes. */
var statuses = []string{StatusUploaded, StatusDrafted, StatusConfirmed, StatusSaved, StatusScheduled, StatusPublished}

/*
ParseStatuses reads the list filter: comma-separated review statuses, spaces around them ignored,
each kept once. Empty means no filter. A value that is not a review status answers 400.
*/
func ParseStatuses(raw string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, s := range strings.Split(raw, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		known := false
		for _, k := range statuses {
			known = known || k == s
		}
		if !known {
			return nil, badRequest(map[string]string{"status": "status는 " + strings.Join(statuses, ", ") + " 중에서 쉼표로 넣어 주세요."})
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out, nil
}

/*
ExportDraft is the confirmed draft as the desktop app pastes it, in the block format. Tags are the
draft's tags ([] for none) and CoverFile the file name of its cover photo as Photos and the image
blocks name it, null when the blog picks it. CoverZipFile is the same photo's name inside photos.zip
of this draft (zipOrder), which numbers photos in the order the draft shows them and so may differ;
a screen telling the owner which zip file is the cover uses only it. With tags, Blocks ends with one more text block of them as centred hashtags (blocks.TagsBlock):
the blog editor takes a hashtag in the body as a tag, so an app that knows nothing of Tags still
puts them in. The saved draft has no such block.
*/
type ExportDraft struct {
	Version      int            `json:"version"`
	Title        string         `json:"title"`
	Blocks       []blocks.Block `json:"blocks"`
	Tags         []string       `json:"tags"`
	CoverFile    *string        `json:"coverFile"`
	CoverZipFile *string        `json:"coverZipFile"`
}

// ExportPhoto is one original photo: the name the draft's image blocks point at, its size and
// SHA-256 to check the download against, the path to download it from, and the owner's menu tag.
type ExportPhoto struct {
	PhotoID     string `json:"photoId,omitempty"`
	SortOrder   int    `json:"sortOrder"`
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	ByteSize    int64  `json:"byteSize"`
	SHA256      string `json:"sha256"`
	URL         string `json:"url"`
	/* Menu is the photo's menu tag (a dish of the review's menus or "__none__"), null when none. */
	Menu *string `json:"menu"`
}

// ExportFile is a file the export carries whole: the sponsor code as 00_협찬코드.html, the
// cleaned HTML in UTF-8, with its size and SHA-256 like a photo's.
type ExportFile struct {
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	ByteSize    int64  `json:"byteSize"`
	SHA256      string `json:"sha256"`
	Content     string `json:"content"`
}

/*
Export is what the desktop app needs to save a review in the blog editor. A review with a sponsor
code is sponsored (SponsoredYn Y) and its draft opens with the code (the server put it there, see
blocks.Normalize), so SponsorInDraft tells the app not to add it again. SponsorCode is that code as
a file (null when none). SponsorText and Sponsor are always null since T-40bg (the notice is in the
code's image and there are no sponsors to pick); the keys stay so older apps still read the body.
Menus and Place are the review's as the owner left them; a place block in the draft stays as it is.
A vlog (PostType VLOG) may have no Menus, its Place is null and Places are the ones visited, in
order; a store review's Places is empty.
*/
type Export struct {
	ReviewID       string         `json:"reviewId"`
	Status         string         `json:"status"`
	PostType       string         `json:"postType"`
	StoreName      string         `json:"storeName"`
	SponsoredYn    string         `json:"sponsoredYn"`
	SponsorText    *string        `json:"sponsorText"`
	SponsorInDraft bool           `json:"sponsorInDraft"`
	Sponsor        *struct{}      `json:"sponsor"`
	SponsorCode    *ExportFile    `json:"sponsorCode"`
	Menus          []blocks.Menu  `json:"menus"`
	Place          *blocks.Place  `json:"place"`
	Places         []blocks.Place `json:"places"`
	Draft          ExportDraft    `json:"draft"`
	Photos         []ExportPhoto  `json:"photos"`
}

/*
Export is a CONFIRMED or SAVED review's confirmed draft and its photos. Before that, and once it is
scheduled or published, it answers REVIEW028. A photo uploaded before SHA-256 was kept gets it now, from the stored bytes, and keeps
it: a confirmed review's photos never change.
*/
func (s *Service) Export(ctx context.Context, a Actor, id string) (Export, error) {
	r, err := s.own(ctx, a, id)
	if err != nil {
		return Export{}, err
	}
	if err := exportable(r.Status); err != nil {
		return Export{}, err
	}
	d, err := s.store.ConfirmedDraft(ctx, id)
	if err != nil {
		return Export{}, err
	}
	if d == nil {
		return Export{}, ErrNotExportable
	}
	photos, err := s.photos(ctx, id)
	if err != nil {
		return Export{}, err
	}
	out := Export{ReviewID: id, Status: r.Status, PostType: r.PostType, StoreName: r.StoreName, SponsoredYn: r.SponsoredYn, Menus: r.Menus, Place: r.Place, Places: r.Places,
		Draft: ExportDraft{Version: d.Version, Title: d.Title, Blocks: d.Blocks}, Photos: []ExportPhoto{}}
	if out.Draft.Blocks == nil {
		out.Draft.Blocks = []blocks.Block{}
	}
	out.Draft.Tags = d.Tags
	if out.Draft.Tags == nil {
		out.Draft.Tags = []string{}
	}
	if tb := blocks.TagsBlock(d.Tags); tb != nil {
		out.Draft.Blocks = append(slices.Clone(out.Draft.Blocks), *tb)
	}
	out.Draft.CoverFile = coverFile(d.CoverPhotoID, photos)
	out.Draft.CoverZipFile = coverZipFile(d, photos)
	if c := reviewCode(r); c != "" {
		out.SponsorInDraft = blocks.TopCount(blocks.Document{Blocks: d.Blocks}, blocks.Context{SponsorCode: c}) > 0
		out.SponsorCode = &ExportFile{FileName: blocks.SponsorCodeFile, ContentType: blocks.SponsorCodeType, ByteSize: int64(len(c)),
			SHA256: sha256Hex([]byte(c)), Content: c}
	}
	for _, p := range photos {
		sum, err := s.photoSHA256(ctx, id, p)
		if err != nil {
			return Export{}, err
		}
		out.Photos = append(out.Photos, ExportPhoto{PhotoID: p.PhotoID, SortOrder: p.SortOrder, FileName: p.FileName,
			ContentType: p.ContentType, ByteSize: p.Size, SHA256: sum, URL: p.URL, Menu: p.Menu})
	}
	return out, nil
}

/* photoSHA256 is the photo's kept SHA-256, or one computed from its stored bytes and kept. */
func (s *Service) photoSHA256(ctx context.Context, reviewID string, p Photo) (string, error) {
	if p.SHA256 != nil {
		return *p.SHA256, nil
	}
	data, err := s.files.Get(ctx, p.ObjectKey)
	if errors.Is(err, objectstore.ErrNotFound) {
		return "", ErrPhotoNotFound
	}
	if err != nil {
		return "", err
	}
	sum := sha256Hex(data)
	if err := s.store.SetPhotoSHA256(ctx, reviewID, p.PhotoID, sum); err != nil {
		return "", err
	}
	return sum, nil
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// SaveResultInput is the desktop app's report. It carries no post address, account or text.
type SaveResultInput struct {
	DraftVersion int     `json:"draftVersion"`
	Result       string  `json:"result"`
	Error        *string `json:"error"`
	AppVersion   string  `json:"appVersion"`
	/* ScheduledAt goes with SCHEDULED alone: when Naver will publish, RFC 3339 with its offset. */
	ScheduledAt *string `json:"scheduledAt"`
	/* ClaimID is the publish claim the report is about: required on SCHEDULED and PUBLISHED. */
	ClaimID *string `json:"claimId"`
}

// SaveResult is one report as it was kept, with the review's status after it.
type SaveResult struct {
	ResultID     string    `json:"resultId"`
	ReviewID     string    `json:"reviewId"`
	DraftVersion int       `json:"draftVersion"`
	Result       string    `json:"result"`
	Error        *string   `json:"error"`
	AppVersion   string    `json:"appVersion"`
	ReviewStatus string    `json:"reviewStatus"`
	CreatedAt    time.Time `json:"createdAt"`
	/* ScheduledAt is the time of a SCHEDULED report, nil for every other. */
	ScheduledAt *time.Time `json:"scheduledAt"`
	/* ClaimID is not in the answer: the app that took the claim has it, and nobody else needs it. */
	ClaimID *string `json:"-"`
}

var appVersionPattern = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]*$`)

// ValidAppVersion reports whether v is a desktop app version: it starts with a letter or digit,
// then letters, digits and .+_- up to MaxAppVersion. Save reports and desktop releases share it.
func ValidAppVersion(v string) bool {
	return utf8.RuneCountInString(v) <= MaxAppVersion && appVersionPattern.MatchString(v)
}

/*
urlPattern and emailPattern find what a failure reason must not keep: an editor error can carry
the blog's address (and with it the account) or an e-mail. Both are replaced before saving.
Addresses without a scheme count only with a path (host.tld/...), which is where an account
sits, so version strings such as app.v1.2 stay. An e-mail takes the path after it too.
*/
var (
	urlPattern   = regexp.MustCompile(`(?i)(?:\b(?:https?://|www\.)\S+|\b(?:[a-z0-9-]+\.)+[a-z]{2,}/\S*)`)
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}(?:/\S*)?`)
)

/*
CleanSaveError keeps a failure reason to one line without addresses: control characters become
spaces, runs of spaces one, and URLs and e-mail addresses are replaced, so a reason the app
copied from the editor cannot store the blog's address or the owner's account. E-mails go first,
so someone@host.tld/path is hidden whole as [이메일] instead of leaving "someone@" before [주소].
*/
func CleanSaveError(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = emailPattern.ReplaceAllString(s, "[이메일]")
	s = urlPattern.ReplaceAllString(s, "[주소]")
	return strings.Join(strings.Fields(s), " ")
}

/*
check validates a report: a draft version, one of the four results, a reason only on FAILED and
bounded, an app version, a claim on SCHEDULED and PUBLISHED, and a time on SCHEDULED alone. The time
may have passed: a report can come late.
*/
func (in SaveResultInput) check() (*string, *time.Time, error) {
	fields := map[string]string{}
	if in.DraftVersion < 1 {
		fields["draftVersion"] = "확정한 초안 버전을 넣어 주세요."
	}
	switch in.Result {
	case ResultSaved, ResultFailed, ResultScheduled, ResultPublished:
	default:
		fields["result"] = "SAVED, FAILED, SCHEDULED, PUBLISHED 중 하나를 넣어 주세요."
	}
	at, msg := in.scheduleTime()
	if msg != "" {
		fields["scheduledAt"] = msg
	}
	if in.ClaimID == nil && (in.Result == ResultScheduled || in.Result == ResultPublished) {
		fields["claimId"] = "SCHEDULED와 PUBLISHED에는 publish-claims가 준 claimId를 넣어 주세요."
	}
	var reason *string
	if in.Error != nil {
		if c := CleanSaveError(*in.Error); c != "" {
			reason = &c
		}
	}
	switch {
	case in.Result != ResultFailed && reason != nil:
		fields["error"] = "FAILED에만 error를 넣습니다."
	case reason != nil && utf8.RuneCountInString(*reason) > MaxSaveError:
		fields["error"] = fmt.Sprintf("%d자까지 넣을 수 있습니다.", MaxSaveError)
	}
	if !ValidAppVersion(in.AppVersion) {
		fields["appVersion"] = fmt.Sprintf("영문·숫자·.+_-로 %d자까지 넣어 주세요.", MaxAppVersion)
	}
	if len(fields) > 0 {
		return nil, nil, badRequest(fields)
	}
	return reason, at, nil
}

/* scheduleTime is the report's time to the second in Korea's zone, nil unless SCHEDULED, or what is wrong with it. */
func (in SaveResultInput) scheduleTime() (*time.Time, string) {
	if in.Result != ResultScheduled {
		if in.ScheduledAt != nil {
			return nil, "SCHEDULED에만 scheduledAt을 넣습니다."
		}
		return nil, ""
	}
	const bad = "예약 시각을 2027-01-02T09:00:00+09:00 모양으로 넣어 주세요."
	if in.ScheduledAt == nil {
		return nil, bad
	}
	t, err := time.Parse(time.RFC3339, *in.ScheduledAt)
	if err != nil || t.After(now().Add(maxScheduleAhead)) {
		return nil, bad
	}
	t = t.In(post.KST).Truncate(time.Second)
	return &t, ""
}

/*
ReportSave keeps the desktop app's report on a confirmed review. SAVED moves the review to SAVED
(again is fine: the owner may save it once more), SCHEDULED and PUBLISHED to those; FAILED leaves
the status as it is. A report with a claim's id settles that claim, late or not; an id that is not
this review's answers 400, and SAVED or a FAILED without a claim answers REVIEW028 once the post is
out (publication.report). The version must be the confirmed draft's, or REVIEW029, so a report about a draft the app fetched
before cannot pass for this one. The store checks status and version again under the row lock.
*/
func (s *Service) ReportSave(ctx context.Context, a Actor, id string, in SaveResultInput) (SaveResult, error) {
	reason, scheduledAt, err := in.check()
	if err != nil {
		return SaveResult{}, err
	}
	if _, err := s.own(ctx, a, id); err != nil {
		return SaveResult{}, err
	}
	res := SaveResult{ResultID: ids.NewULID(), ReviewID: id, DraftVersion: in.DraftVersion, Result: in.Result, Error: reason,
		AppVersion: in.AppVersion, CreatedAt: now(), ScheduledAt: scheduledAt, ClaimID: in.ClaimID}
	status, err := s.store.SaveResult(ctx, res, a.ID)
	if err != nil {
		return SaveResult{}, err
	}
	res.ReviewStatus = status
	slog.InfoContext(ctx, "[Service] 앱의 저장·발행 결과 받음", "reviewId", id, "draftVersion", in.DraftVersion, "result", in.Result,
		"appVersion", in.AppVersion)
	return res, nil
}
