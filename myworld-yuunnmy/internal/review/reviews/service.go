// Package reviews is the blog owner's side of the review: a review is a few point lines, a
// posting concept and photos the owner uploads, the drafts the writer and the editor make from them, and the one draft the owner
// confirms. Only yuunnmy members use it, each sees only their own reviews, and an admin sees all.
package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/thumb"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/vision"
)

// Review statuses. The owner's API writes the first three, the desktop app's report SAVED (it saved
// the confirmed draft in the editor), SCHEDULED (Naver will publish it at ScheduledAt) or PUBLISHED.
// The owner may mark a review PUBLISHED too, and a schedule whose time passed reads as it (publish.go).
const (
	StatusUploaded  = "UPLOADED"
	StatusDrafted   = "DRAFTED"
	StatusConfirmed = "CONFIRMED"
	StatusSaved     = "SAVED"
	StatusScheduled = "SCHEDULED"
	StatusPublished = "PUBLISHED"
)

// Draft statuses.
const (
	DraftDraft     = "DRAFT"
	DraftConfirmed = "CONFIRMED"
)

// Bounds of a review.
const (
	MaxStoreName = 100
	MaxLocation  = 100
	MaxPoints    = 15
	MaxPoint     = 200
	MaxMenus     = 20
	MaxPlaces    = 10
	MaxMenuName  = 50
	MaxMenuPrice = 30
	MaxCategory  = 50
	MaxCaption   = 500
	MaxExample   = 4000
	examples     = 3
)

// Errors with the REVIEW codes, after the style guide's REVIEW001..008.
var (
	ErrReviewNotFound = &response.Error{Status: http.StatusNotFound, Code: "REVIEW009", Detail: "없는 리뷰입니다."}
	ErrPhotoNotFound  = &response.Error{Status: http.StatusNotFound, Code: "REVIEW010", Detail: "없는 사진입니다."}
	ErrDraftNotFound  = &response.Error{Status: http.StatusNotFound, Code: "REVIEW011", Detail: "없는 초안 버전입니다."}
	ErrConfirmed      = &response.Error{Status: http.StatusConflict, Code: "REVIEW012", Detail: "확정한 리뷰는 고칠 수 없습니다."}
	ErrPhotoType      = &response.Error{Status: http.StatusBadRequest, Code: "REVIEW013", Detail: "사진은 JPEG, PNG, WebP, HEIC만 올릴 수 있습니다."}
	ErrPhotoSize      = &response.Error{Status: http.StatusRequestEntityTooLarge, Code: "REVIEW014", Detail: "사진 한 장은 20MB까지 올릴 수 있습니다."}
	ErrPhotoCount     = &response.Error{Status: http.StatusBadRequest, Code: "REVIEW015", Detail: fmt.Sprintf("리뷰 하나에 사진은 %d장까지 올릴 수 있습니다.", MaxPhotos)}
	ErrNoGuide        = &response.Error{Status: http.StatusConflict, Code: "REVIEW016",
		Detail: "승인된 스타일 가이드가 없습니다. 관리자 화면에서 스타일 가이드를 만들고 승인한 뒤 다시 시도해 주세요."}
	ErrDrafting        = &response.Error{Status: http.StatusConflict, Code: "REVIEW017", Detail: "이 리뷰의 초안을 만들고 있습니다. 끝난 뒤 다시 시도해 주세요."}
	ErrNoCalls         = &response.Error{Status: http.StatusTooManyRequests, Code: "REVIEW018", Detail: "오늘 남은 Claude 호출 수가 초안 한 번에 필요한 수보다 적습니다. 내일 다시 시도해 주세요."}
	ErrBadOrder        = &response.Error{Status: http.StatusBadRequest, Code: "REVIEW020", Detail: "사진 순서에는 이 리뷰의 사진을 모두 한 번씩 넣어 주세요."}
	ErrNoPhotos        = &response.Error{Status: http.StatusBadRequest, Code: "REVIEW021", Detail: "사진을 한 장 이상 올린 뒤 초안을 만들어 주세요."}
	ErrThumbnail       = &response.Error{Status: http.StatusUnprocessableEntity, Code: "REVIEW022", Detail: "이 사진의 미리보기를 만들 수 없습니다."}
	ErrNoConcept       = &response.Error{Status: http.StatusConflict, Code: "REVIEW023", Detail: "쓸 수 있는 컨셉이 없습니다. 관리자 화면에서 컨셉을 하나 이상 살려 두세요."}
	ErrNoAnalysisCalls = &response.Error{Status: http.StatusTooManyRequests, Code: "REVIEW042",
		Detail: fmt.Sprintf("오늘 남은 Claude 호출 수가 사진 분석과 그 뒤 초안 한 번(%d번)에 필요한 수보다 적습니다. 내일 다시 시도해 주세요.", compose.MaxCalls)}
	ErrUploadTooLarge = &response.Error{Status: http.StatusRequestEntityTooLarge, Code: "REVIEW043",
		Detail: fmt.Sprintf("한 번에 사진 %d장, 합쳐 %dMB까지 올릴 수 있습니다. 나눠서 올려 주세요.", MaxUploadPhotos, maxUpload>>20)}
	ErrPostTypeDrafted = &response.Error{Status: http.StatusConflict, Code: "REVIEW046",
		Detail: "초안이 있는 글은 종류를 바꿀 수 없습니다. 초안을 모두 지우거나 새로 만들어 주세요."}
	ErrPostTypeDrafting = &response.Error{Status: http.StatusConflict, Code: "REVIEW046",
		Detail: "초안을 만드는 중에는 글 종류를 바꿀 수 없습니다."}
	ErrTooManyPlaces = &response.Error{Status: http.StatusConflict, Code: "REVIEW047",
		Detail: "맛집 리뷰에는 장소를 하나만 둘 수 있습니다. 장소를 하나로 줄인 뒤 글 종류를 바꿔 주세요."}
	ErrMemo = &response.Error{Status: http.StatusBadRequest, Code: "REVIEW024", Detail: "memo는 더 받지 않습니다. 포인트(points)로 보내 주세요.",
		Fields: map[string]string{"memo": "memo 대신 points를 보내 주세요."}}
)

// ErrDraftCheck is REVIEW019: the draft points at photos the review does not have, or its title
// or blocks are out of bounds.
func ErrDraftCheck(fs []blocks.Finding) error {
	fields := map[string]string{}
	for _, f := range fs {
		fields[f.Code] = strings.Join(f.Issues, " ")
	}
	return &response.Error{Status: http.StatusBadRequest, Code: "REVIEW019", Detail: "초안 검사를 통과하지 못했습니다.", Fields: fields}
}

// Actor is who asks: their user id and whether they are an admin.
type Actor struct {
	ID    string
	Admin bool
}

// Review is one upload: what the owner gave, its sponsor code, its extra request to the writer,
// and where its drafts are.
// SponsoredYn is Y exactly when it has a sponsor code: the server sets it (T-40bg).
// ConceptID is the concept version the owner picked; ConceptName its name. A draft uses the
// live version of that concept. PostType is blocks.PostReview or blocks.PostVlog (T-128): a vlog's
// StoreName is its topic, and it has Places in the order visited and no Place; a store review's
// Places is always empty.
type Review struct {
	ReviewID    string         `json:"reviewId"`
	OwnerUserID string         `json:"ownerUserId"`
	Status      string         `json:"status"`
	PostType    string         `json:"postType"`
	StoreName   string         `json:"storeName"`
	Category    *string        `json:"category"`
	Location    *string        `json:"location"`
	Points      []string       `json:"points"`
	Menus       []blocks.Menu  `json:"menus"`
	Place       *blocks.Place  `json:"place"`
	Places      []blocks.Place `json:"places"`
	ConceptID   *string        `json:"conceptId"`
	ConceptName *string        `json:"conceptName"`
	SponsoredYn string         `json:"sponsoredYn"`
	SponsorCode *string        `json:"sponsorCode"`
	// SponsorTemplateID is the site template the sponsor code was made from, nil for a pasted code or
	// none; SponsorTemplateName is the template's name. SponsorCodeValue is the code value a review
	// made before T-139a was merged with, nil for every later one.
	SponsorTemplateID   *string    `json:"sponsorTemplateId"`
	SponsorCodeValue    *string    `json:"sponsorCodeValue"`
	SponsorTemplateName *string    `json:"sponsorTemplateName"`
	ExtraRequest        *string    `json:"extraRequest"`
	DraftingYn          string     `json:"draftingYn"`
	DraftStartedAt      *time.Time `json:"draftStartedAt"`
	DraftError          *string    `json:"draftError"`
	// FailedUsage is the Claude calls of the failed generation draftError tells of (FailedUsageKey),
	// on GET of one review only, and only while draftError is set and none runs.
	FailedUsage *llm.UsageReport `json:"failedUsage,omitempty"`
	PhotoCount  int              `json:"photoCount"`
	LatestDraft *int             `json:"latestDraftVersion"`
	// LatestDraftAt is when the newest draft version was made (a generation or a rewrite finished),
	// null with no draft. The owner's edit and the confirm never move it, and a failed run makes no version.
	LatestDraftAt *time.Time `json:"latestDraftAt"`
	// ScheduledAt is when Naver was told to publish; PublishedAt and PublishedBy (PublishedByApp and
	// the others) are of a PUBLISHED review only. PublishUnknownYn is Y when an app was about to
	// publish and never told what came of it, or two did publish, so the owner should look at the blog.
	ScheduledAt      *time.Time `json:"scheduledAt"`
	PublishedAt      *time.Time `json:"publishedAt"`
	PublishedBy      *string    `json:"publishedBy"`
	PublishUnknownYn string     `json:"publishUnknownYn"`
	CreatedAt        time.Time  `json:"createdAt"`
	ModifiedAt       time.Time  `json:"modifiedAt"`
	Photos           []Photo    `json:"photos,omitempty"`
}

// Photo is one uploaded photo. FileName is the export name with the order in front (01_x.jpg):
// draft image blocks point at it, and the desktop app will save the file under it.
type Photo struct {
	PhotoID      string  `json:"photoId"`
	SortOrder    int     `json:"sortOrder"`
	FileName     string  `json:"fileName"`
	OriginalName string  `json:"originalName"`
	ContentType  string  `json:"contentType"`
	Size         int64   `json:"size"`
	Caption      *string `json:"caption"`
	/* Menu is the owner's tag: one of the review's menus names, blocks.NoMenu, or nil for none. */
	Menu      *string `json:"menu"`
	URL       string  `json:"url"`
	ObjectKey string  `json:"-"`
	/* SHA256 is the hex SHA-256 of the original, nil for a photo uploaded before it was kept. */
	SHA256 *string `json:"-"`
	/* TakenAt is when the camera says the photo was taken, by its own clock, nil when the file does not say. */
	TakenAt *time.Time `json:"-"`
	/* TakenAtLocal is TakenAt as the API gives it, with no zone ("2026-05-17T18:00:00"): a clock, not an instant. */
	TakenAtLocal *string `json:"takenAt"`
	/* Analysis is the model's reading of the photo (vision), nil until it is analysed; AnalysisAt is when. */
	Analysis   *vision.Analysis `json:"analysis"`
	AnalysisAt *time.Time       `json:"analysisAt"`
	/* Kind is the owner's kind (one of the vision kinds), nil when the analysis decides. */
	Kind *string `json:"kind"`
	/* Use is the owner's IN or OUT for the draft, nil when the server decides. */
	Use *string `json:"use"`
	/* Effective is the final kind and dish, the owner's word over the analysis (vision.Resolve). */
	Effective vision.Effective `json:"effective"`
}

// Draft is one version of a review's draft, in the block format.
type Draft struct {
	ReviewID string          `json:"reviewId"`
	Version  int             `json:"version"`
	Status   string          `json:"status"`
	Title    string          `json:"title"`
	Blocks   []blocks.Block  `json:"blocks,omitempty"`
	Report   *compose.Report `json:"editorReport,omitempty"`
	// UsageTotal is the sum of the Claude calls that made the draft (editorReport.usage.total), in
	// the list too; nil for drafts made before it was kept.
	UsageTotal *llm.UsageTotal `json:"usageTotal,omitempty"`
	// OwnerFeedback is the owner's feedback the version was rewritten from, cut to
	// FeedbackSummaryChars, in the list too so a screen need not open every version; nil on a
	// generated first draft (the field is always there, null then).
	OwnerFeedback     *FeedbackSummary `json:"ownerFeedback"`
	Rounds            int              `json:"rounds"`
	StyleGuideVersion int              `json:"styleGuideVersion"`
	ConceptID         *string          `json:"conceptId"`
	// Tags are the post's tags (T-40da), never blocks: suggested by the writer and the server
	// (blocks.SuggestTags) or the owner's own, [] on a draft made before them.
	Tags []string `json:"tags"`
	// CoverPhotoID is the post's cover photo, one the draft's blocks use; null leaves it to the blog.
	CoverPhotoID *string `json:"coverPhotoId"`
	// AutoCoverPhotoID is the photo the server picked as the cover, or the one the owner took off
	// (T-40dw). The API gives coverBy instead, read from the two (coverPick.by).
	AutoCoverPhotoID *string   `json:"-"`
	CreatedAt        time.Time `json:"createdAt"`
	ModifiedAt       time.Time `json:"modifiedAt"`
}

// FeedbackSummaryChars is how much of the owner's feedback a version's summary keeps.
const FeedbackSummaryChars = 80

// FeedbackSummary is the start of the feedback a version was rewritten from and the version it started from.
type FeedbackSummary struct {
	FromVersion int    `json:"fromVersion"`
	Feedback    string `json:"feedback"`
}

/* feedbackSummary is of cut to FeedbackSummaryChars, nil when there is none. */
func feedbackSummary(of *compose.OwnerFeedback) *FeedbackSummary {
	if of == nil {
		return nil
	}
	return &FeedbackSummary{FromVersion: of.FromVersion, Feedback: truncate(of.Feedback, FeedbackSummaryChars)}
}

// Guide is the approved style guide the writer follows.
type Guide struct {
	Version int
	Content string
}

// Store is the database side. Repository implements it.
type Store interface {
	/* CreateReview adds r and returns its id. When r's owner already has a review made with key, it adds nothing and returns that one's id. */
	CreateReview(ctx context.Context, r Review, key *string, actor string) (string, error)
	/* ReviewIDByKey is the owner's review made with key, or empty. */
	ReviewIDByKey(ctx context.Context, owner, key string) (string, error)
	Reviews(ctx context.Context, owner string, statuses []string) ([]Review, error)
	Review(ctx context.Context, id string) (*Review, error)
	UpdateReview(ctx context.Context, r Review, actor string) error
	Photos(ctx context.Context, reviewID string) ([]Photo, error)
	AddPhotos(ctx context.Context, reviewID string, photos []Photo, max int, actor string) error
	ReorderPhotos(ctx context.Context, reviewID string, order []string, actor string) error
	UpdatePhoto(ctx context.Context, reviewID, photoID string, e PhotoEdit, actor string) error
	DeletePhoto(ctx context.Context, reviewID, photoID, actor string) (*Photo, error)
	StartDrafting(ctx context.Context, reviewID, actor string) error
	FinishDrafting(ctx context.Context, reviewID string, message *string) error
	SaveDraft(ctx context.Context, d Draft, actor string) (int, error)
	Drafts(ctx context.Context, reviewID string) ([]Draft, error)
	Draft(ctx context.Context, reviewID string, version int) (*Draft, error)
	ChainDraft(ctx context.Context, reviewID string, version int) (*Draft, error)
	DeleteDraft(ctx context.Context, reviewID string, version int, actor string) error
	DeleteReview(ctx context.Context, reviewID string) error
	UpdateDraft(ctx context.Context, d Draft, actor string) error
	ConfirmDraft(ctx context.Context, reviewID string, version int, actor string) error
	ConfirmedDraft(ctx context.Context, reviewID string) (*Draft, error)
	SetPhotoSHA256(ctx context.Context, reviewID, photoID, sum string) error
	SaveAnalysis(ctx context.Context, reviewID, photoID string, a vision.Analysis) error
	ClearAnalysis(ctx context.Context, reviewID string) error
	SaveResult(ctx context.Context, r SaveResult, actor string) (string, error)
	/* ClaimPublish takes the review for one publish as claimID and returns when; of many at once one gets it. */
	ClaimPublish(ctx context.Context, reviewID, claimID, actor string) (time.Time, error)
	MarkPublished(ctx context.Context, reviewID, actor string) error
	UnmarkPublished(ctx context.Context, reviewID, actor string) error
	/* PublishDue writes PUBLISHED to the reviews whose schedule has passed and returns how many. */
	PublishDue(ctx context.Context) (int64, error)
	ApprovedGuide(ctx context.Context) (*Guide, error)
	ActiveConcept(ctx context.Context, conceptID string) (*blocks.Concept, error)
	SponsorTemplateHTML(ctx context.Context, templateID string) (*string, error)
	ConceptActive(ctx context.Context, conceptID string) (bool, error)
	DefaultConcept(ctx context.Context) (*blocks.Concept, error)
	SimilarPosts(ctx context.Context, category string, n int) ([]post.Post, error)
}

// Generator is the Claude call layer. *llm.Client is the real one.
type Generator interface {
	Ready() error
	Generate(ctx context.Context, req llm.Request) (llm.Result, error)
	Usage(ctx context.Context) (llm.Usage, error)
	Model() string
	StrongModel() string
}

// Thumbnailer makes a photo's smaller JPEGs, one per entry of thumb.Sizes. *thumb.Maker is the
// real one; it wraps every reason a photo gives none in thumb.ErrCannotMake.
type Thumbnailer interface {
	Make(ctx context.Context, contentType string, data []byte) (thumb.Images, error)
}

// Service holds the rules of the owner's review API.
type Service struct {
	store    Store
	files    objectstore.Store
	thumbs   Thumbnailer
	llm      Generator
	basePath string
	/* minChars is the shortest body the drafts should have; zero turns the length check off. */
	minChars int
	/* writerTokens and editorTokens are the output caps of the draft calls; zero is the package default. */
	writerTokens int
	editorTokens int
	/* vision reads the photos before the writer; analyzing holds one lock per review so two runs never read the same photo twice. */
	vision    *vision.Analyzer
	analyzing sync.Map
	/* base ends with the stop signal and stops a photo analysis on its own; drafts ends only by CancelDrafts. */
	base         context.Context
	drafts       context.Context
	cancelDrafts context.CancelFunc
	/* drafting counts the draft generations running in this process. */
	drafting atomic.Int32
	wg       sync.WaitGroup
	/* render writes a past post for the writer; styleguide.RenderPost in production. */
	render func(n int, p post.Post) string
	/* retryWait is the pause between tries to clear a deleted review's folder. */
	retryWait time.Duration
}

// DraftSettings shape a draft generation. MinChars is the shortest draft body the length check
// accepts (zero: no length check). WriterMaxTokens and EditorMaxTokens are the output caps of the
// writer's and the editor's calls (zero: writer.DefaultMaxTokens, editor.DefaultMaxTokens).
type DraftSettings struct {
	MinChars        int
	WriterMaxTokens int
	EditorMaxTokens int
	// PhotoAnalysisModel is the model that reads the photos first; empty is vision.DefaultModel.
	PhotoAnalysisModel string
}

// NewService builds the service. base is the server's lifetime: a photo analysis in the background and
// the daily write of passed schedules (publishDaily) stop with it, but a draft generation goes on until it is done or CancelDrafts (T-131). basePath
// is the API path photos are served under.
func NewService(base context.Context, store Store, files objectstore.Store, thumbs Thumbnailer, gen Generator, basePath string,
	draft DraftSettings, render func(int, post.Post) string) *Service {
	drafts, cancelDrafts := context.WithCancel(context.WithoutCancel(base))
	s := &Service{store: store, files: files, thumbs: thumbs, llm: gen, basePath: strings.TrimRight(basePath, "/"), minChars: draft.MinChars,
		writerTokens: draft.WriterMaxTokens, editorTokens: draft.EditorMaxTokens, vision: vision.New(gen, draft.PhotoAnalysisModel), base: base,
		drafts: drafts, cancelDrafts: cancelDrafts, render: render,
		retryWait: 200 * time.Millisecond}
	go s.publishDaily()
	return s
}

// Wait blocks until background generations end. Tests and shutdown use it.
func (s *Service) Wait() { s.wg.Wait() }

// Drafting is how many draft generations this process is running.
func (s *Service) Drafting() int { return int(s.drafting.Load()) }

// CancelDrafts stops the running draft generations: each fails and tells its owner so. No draft can
// be made after it, so only a server that is ending calls it.
func (s *Service) CancelDrafts() { s.cancelDrafts() }

// Input is the POST and PATCH body. On PATCH every field is optional. Memo is only there to refuse
// the old body: a memo key, whatever its value (null too), is 400 REVIEW024. Place, SponsorCode and
// ExtraRequest are raw so a null (clear it) differs from no key (keep it). Whether a review is sponsored follows
// its sponsor code alone: sponsoredYn, sponsorText and sponsorId keys (T-40bg) are ignored. Places is
// a vlog's (the whole list, null or [] for none); Place a store review's.
type Input struct {
	PostType    *string         `json:"postType"`
	StoreName   *string         `json:"storeName"`
	Category    *string         `json:"category"`
	Location    *string         `json:"location"`
	Points      *[]string       `json:"points"`
	Menus       *[]blocks.Menu  `json:"menus"`
	Place       json.RawMessage `json:"place"`
	Places      json.RawMessage `json:"places"`
	ConceptID   *string         `json:"conceptId"`
	SponsorCode json.RawMessage `json:"sponsorCode"`
	/* SponsorTemplateID goes instead of SponsorCode. SponsorCodeValue next to it is ignored (T-139a). */
	SponsorTemplateID json.RawMessage `json:"sponsorTemplateId"`
	SponsorCodeValue  json.RawMessage `json:"sponsorCodeValue"`
	ExtraRequest      json.RawMessage `json:"extraRequest"`
	Memo              json.RawMessage `json:"memo"`
	/* RequestKey is POST's alone (requestKey); PATCH ignores it. */
	RequestKey json.RawMessage `json:"requestKey"`
}

/*
apply checks in and writes it over r. create requires the store name, the points, the menus and
the concept; a concept sent on PATCH changes it but cannot clear it, and menus sent on PATCH
replace the list but cannot empty it. A place is optional: an object sets it, null clears it. The
post type decides the rest (applyPostType, applyPlaces): a vlog needs no menu and has places instead
of a place.
*/
func (in Input) apply(r *Review, create bool) error {
	if len(in.Memo) > 0 {
		return ErrMemo
	}
	fields := map[string]string{}
	changed, err := in.applyPostType(r, create, fields)
	if err != nil {
		return err
	}
	if in.StoreName != nil || create {
		name := ""
		if in.StoreName != nil {
			name = StoreName(*in.StoreName)
		}
		if name == "" || utf8.RuneCountInString(name) > MaxStoreName {
			fields["storeName"] = fmt.Sprintf("1자부터 %d자 사이로 넣어 주세요.", MaxStoreName)
			if r.vlog() {
				fields["storeName"] = fmt.Sprintf("글의 주제를 1자부터 %d자 사이로 넣어 주세요.", MaxStoreName)
			}
		}
		r.StoreName = name
	}
	if in.Points != nil || create {
		var raw []string
		if in.Points != nil {
			raw = *in.Points
		}
		points, msg := Points(raw)
		if msg != "" {
			fields["points"] = msg
		}
		r.Points = points
	}
	if in.Menus != nil || create || changed {
		raw := r.Menus
		if in.Menus != nil {
			raw = *in.Menus
		}
		menus, msg := menusFor(r.PostType, raw)
		if msg != "" {
			fields["menus"] = msg
		}
		r.Menus = menus
	}
	in.applyPlaces(r, fields)
	if in.Location != nil {
		r.Location = optional(*in.Location)
		if r.Location != nil && (utf8.RuneCountInString(*r.Location) > MaxLocation || !oneLine(*r.Location)) {
			fields["location"] = fmt.Sprintf("한 줄로 %d자까지 넣을 수 있습니다.", MaxLocation)
		}
	}
	if in.ConceptID != nil || create {
		var id *string
		if in.ConceptID != nil {
			id = optional(*in.ConceptID)
		}
		if id == nil {
			fields["conceptId"] = "컨셉을 골라 주세요."
		} else {
			r.ConceptID = id
		}
	}
	sponsorInput(in, r, fields)
	extraRequest(in.ExtraRequest, r, fields)
	if in.Category != nil {
		r.Category = optional(*in.Category)
		if r.Category != nil && utf8.RuneCountInString(*r.Category) > MaxCategory {
			fields["category"] = fmt.Sprintf("%d자까지 넣을 수 있습니다.", MaxCategory)
		}
	}
	if len(fields) > 0 {
		return badRequest(fields)
	}
	return nil
}

func badRequest(fields map[string]string) error {
	return &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.", Fields: fields}
}

/*
Points cleans the owner's point lines: a line break inside an entry splits it, every line is
trimmed, and empty lines go. What is left must be 1 to MaxPoints lines of at most MaxPoint
characters; otherwise msg says what is wrong.
*/
func Points(in []string) (points []string, msg string) {
	points = []string{}
	for _, entry := range in {
		for _, line := range strings.Split(strings.ReplaceAll(entry, "\r", "\n"), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				points = append(points, line)
			}
		}
	}
	switch {
	case len(points) == 0 || len(points) > MaxPoints:
		return points, fmt.Sprintf("포인트는 1줄부터 %d줄까지 넣어 주세요.", MaxPoints)
	}
	for _, p := range points {
		if utf8.RuneCountInString(p) > MaxPoint {
			return points, fmt.Sprintf("포인트 한 줄은 %d자까지 넣을 수 있습니다.", MaxPoint)
		}
	}
	return points, ""
}

/*
Menus cleans the dishes the owner ordered: names and prices are trimmed and an empty price is
none. There must be 1 to MaxMenus dishes, each named in 1 to MaxMenuName characters with a price
of at most MaxMenuPrice, all on one line; otherwise msg says what is wrong.
*/
func Menus(in []blocks.Menu) (menus []blocks.Menu, msg string) {
	menus = []blocks.Menu{}
	for _, m := range in {
		m.Name = strings.TrimSpace(m.Name)
		if m.Price != nil {
			m.Price = optional(*m.Price)
		}
		menus = append(menus, m)
	}
	if len(menus) == 0 || len(menus) > MaxMenus {
		return menus, fmt.Sprintf("시킨 메뉴는 1개부터 %d개까지 넣어 주세요.", MaxMenus)
	}
	for _, m := range menus {
		if n := utf8.RuneCountInString(m.Name); n == 0 || n > MaxMenuName || !oneLine(m.Name) {
			return menus, fmt.Sprintf("메뉴 이름은 한 줄로 1자부터 %d자까지 넣어 주세요.", MaxMenuName)
		}
		if m.Price != nil && (utf8.RuneCountInString(*m.Price) > MaxMenuPrice || !oneLine(*m.Price)) {
			return menus, fmt.Sprintf("가격은 한 줄로 %d자까지 넣을 수 있습니다.", MaxMenuPrice)
		}
	}
	return menus, ""
}

/* menusFor is Menus for a post of the given type: a vlog may have none. */
func menusFor(postType string, in []blocks.Menu) ([]blocks.Menu, string) {
	if postType != blocks.PostVlog {
		return Menus(in)
	}
	if len(in) == 0 {
		return []blocks.Menu{}, ""
	}
	if len(in) > MaxMenus {
		return in, fmt.Sprintf("메뉴는 %d개까지 넣을 수 있습니다.", MaxMenus)
	}
	return Menus(in)
}

/* placeOf reads the place sent: null is none, an object is checked by blocks.Place.Clean. */
func placeOf(raw json.RawMessage) (*blocks.Place, string) {
	if strings.TrimSpace(string(raw)) == "null" {
		return nil, ""
	}
	var p blocks.Place
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, "장소는 name, category, address, roadAddress, mapx, mapy, link 글자로 된 객체여야 합니다."
	}
	clean, bad := p.Clean()
	if len(bad) > 0 {
		return nil, strings.Join(bad, " ")
	}
	return &clean, ""
}

/*
StoreName is the store name as a review keeps it: the direction marks (U+202A to U+202E, U+2066 to
U+2069) are taken out, then the spaces around it. They can turn the text around on the screen and
in a notification, and the notification contract refuses them. What is left may be empty, which
is a missing name.
*/
func StoreName(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
			return -1
		}
		return r
	}, s))
}

/* oneLine reports whether s has no line break, tab or other control character. */
func oneLine(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

/*
checkConcept refuses a concept id that is not a live concept, so a review never points at a typo
or an archived one. A PATCH that sends none keeps the review's concept unchecked.
*/
func (s *Service) checkConcept(ctx context.Context, in Input, r *Review) error {
	if in.ConceptID == nil || r.ConceptID == nil {
		return nil
	}
	ok, err := s.store.ConceptActive(ctx, *r.ConceptID)
	if err != nil {
		return err
	}
	if !ok {
		return badRequest(map[string]string{"conceptId": "쓸 수 있는 컨셉을 골라 주세요."})
	}
	return nil
}

func optional(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

/*
Create starts a review in UPLOADED; made is true then. When the actor already has a review made with
the same request key, that review comes back as it is now with made false, and the rest of the body
is not looked at. A key is the actor's own: another owner's review under it is never seen. Deleting
the review frees its key.
*/
func (s *Service) Create(ctx context.Context, a Actor, in Input) (out Review, made bool, err error) {
	key, err := requestKey(in.RequestKey)
	if err != nil {
		return Review{}, false, err
	}
	if key != nil {
		id, err := s.store.ReviewIDByKey(ctx, a.ID, *key)
		if err != nil {
			return Review{}, false, err
		}
		if id != "" {
			out, err = s.Get(ctx, a, id)
			return out, false, err
		}
	}
	r := Review{ReviewID: ids.NewULID(), OwnerUserID: a.ID, Status: StatusUploaded, PostType: blocks.PostReview, Places: []blocks.Place{}, DraftingYn: "N",
		PublishUnknownYn: "N"}
	if err := in.apply(&r, true); err != nil {
		return Review{}, false, err
	}
	if err := s.checkConcept(ctx, in, &r); err != nil {
		return Review{}, false, err
	}
	if err := s.useTemplate(ctx, in, &r); err != nil {
		return Review{}, false, err
	}
	id, err := s.store.CreateReview(ctx, r, key, a.ID)
	if err != nil {
		return Review{}, false, err
	}
	if made = id == r.ReviewID; made {
		slog.InfoContext(ctx, "[Service] 리뷰 만듦", "reviewId", id)
	}
	out, err = s.Get(ctx, a, id)
	return out, made, err
}

// List is the actor's reviews, newest first, only in the given statuses when there are any. An
// admin sees everyone's.
func (s *Service) List(ctx context.Context, a Actor, statuses []string) ([]Review, error) {
	owner := a.ID
	if a.Admin {
		owner = ""
	}
	return s.store.Reviews(ctx, owner, statuses)
}

/* own loads a review the actor may see. Someone else's review is not found, not forbidden, so its existence does not leak. */
func (s *Service) own(ctx context.Context, a Actor, id string) (*Review, error) {
	r, err := s.store.Review(ctx, id)
	if err != nil {
		return nil, err
	}
	if r == nil || (!a.Admin && r.OwnerUserID != a.ID) {
		return nil, ErrReviewNotFound
	}
	return r, nil
}

/* editable is own plus the rule that a CONFIRMED (or later) review no longer changes. */
func (s *Service) editable(ctx context.Context, a Actor, id string) (*Review, error) {
	r, err := s.own(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if r.Status != StatusUploaded && r.Status != StatusDrafted {
		return nil, ErrConfirmed
	}
	return r, nil
}

// Get is one review with its photos.
func (s *Service) Get(ctx context.Context, a Actor, id string) (Review, error) {
	r, err := s.own(ctx, a, id)
	if err != nil {
		return Review{}, err
	}
	photos, err := s.photos(ctx, id)
	if err != nil {
		return Review{}, err
	}
	r.Photos = photos
	if r.DraftError != nil && r.DraftingYn == "N" {
		r.FailedUsage = s.failedUsage(ctx, id)
	}
	return *r, nil
}

// Update changes what the owner gave (post type, store, category, location, points, menus, concept, sponsor
// code, extra request) before the review is confirmed. A photo tagged with a dish the new menus no
// longer hold loses its tag in the same transaction. The post type changes only while the review has
// no draft and none is being made (409 REVIEW046); the photo analyses are then forgotten, since a
// vlog's look for other things.
func (s *Service) Update(ctx context.Context, a Actor, id string, in Input) (Review, error) {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return Review{}, err
	}
	if err := in.apply(r, false); err != nil {
		return Review{}, err
	}
	if err := s.checkConcept(ctx, in, r); err != nil {
		return Review{}, err
	}
	if err := s.useTemplate(ctx, in, r); err != nil {
		return Review{}, err
	}
	if err := s.store.UpdateReview(ctx, *r, a.ID); err != nil {
		return Review{}, err
	}
	return s.Get(ctx, a, id)
}

/* takenAtLayout is how the API writes a camera's clock: ISO 8601 without a zone, since none is known. */
const takenAtLayout = "2006-01-02T15:04:05"

/* photos lists a review's photos with their export names, view URLs and camera times. */
func (s *Service) photos(ctx context.Context, reviewID string) ([]Photo, error) {
	ps, err := s.store.Photos(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	for i := range ps {
		ps[i].FileName = FileName(ps[i].SortOrder, ps[i].OriginalName, ps[i].ContentType)
		ps[i].URL = fmt.Sprintf("%s/reviews/%s/photos/%s", s.basePath, reviewID, ps[i].PhotoID)
		if t := ps[i].TakenAt; t != nil {
			ps[i].TakenAtLocal = new(t.Format(takenAtLayout))
		}
		ps[i].Effective = vision.Resolve(ps[i].Analysis, ps[i].Kind, ps[i].Menu)
	}
	return ps, nil
}

// Photos lists a review's photos in order.
func (s *Service) Photos(ctx context.Context, a Actor, id string) ([]Photo, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return nil, err
	}
	return s.photos(ctx, id)
}

// Reorder sets the photo order: order holds every photo id of the review once.
func (s *Service) Reorder(ctx context.Context, a Actor, id string, order []string) ([]Photo, error) {
	if _, err := s.editable(ctx, a, id); err != nil {
		return nil, err
	}
	if err := s.store.ReorderPhotos(ctx, id, order, a.ID); err != nil {
		return nil, err
	}
	return s.photos(ctx, id)
}

func (s *Service) photo(ctx context.Context, reviewID, photoID string) (Photo, error) {
	ps, err := s.photos(ctx, reviewID)
	if err != nil {
		return Photo{}, err
	}
	for _, p := range ps {
		if p.PhotoID == photoID {
			return p, nil
		}
	}
	return Photo{}, ErrPhotoNotFound
}

// DeletePhoto removes a photo; the ones after it move up one place.
func (s *Service) DeletePhoto(ctx context.Context, a Actor, id, photoID string) error {
	if _, err := s.editable(ctx, a, id); err != nil {
		return err
	}
	p, err := s.store.DeletePhoto(ctx, id, photoID, a.ID)
	if err != nil {
		return err
	}
	keys := []string{p.ObjectKey}
	for size := range thumb.Sizes {
		keys = append(keys, SizeKey(p.ObjectKey, size))
	}
	for _, key := range keys {
		if err := s.files.Delete(ctx, key); err != nil {
			slog.WarnContext(ctx, "[Service] 사진 파일을 지우지 못함, 행은 지움", "reviewId", id, "photoId", photoID, "err", err)
		}
	}
	slog.InfoContext(ctx, "[Service] 사진 지움", "reviewId", id, "photoId", photoID)
	return nil
}

// PhotoData is one photo's bytes for the view endpoint.
func (s *Service) PhotoData(ctx context.Context, a Actor, id, photoID string) (Photo, []byte, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return Photo{}, nil, err
	}
	p, err := s.photo(ctx, id, photoID)
	if err != nil {
		return Photo{}, nil, err
	}
	data, err := s.files.Get(ctx, p.ObjectKey)
	if errors.Is(err, objectstore.ErrNotFound) {
		return Photo{}, nil, ErrPhotoNotFound
	}
	if err != nil {
		return Photo{}, nil, err
	}
	return p, data, nil
}

func now() time.Time { return time.Now().In(post.KST) }

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
