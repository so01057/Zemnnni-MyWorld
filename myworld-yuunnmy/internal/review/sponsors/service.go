// Package sponsors is the sites that sponsor a review (T-40ao): a name, a link, a banner image and
// the sponsor's own notice. An admin registers them; members list the active ones to pick from on a
// sponsored review, and the server puts the picked sponsor's banner and notice at the top of the
// draft. Banners and links differ from blogger to blogger, so they live in the database and the
// bucket, never in the repository.
package sponsors

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

// Bounds of a sponsor.
const (
	MaxName        = 50
	MaxLink        = 500
	MaxSponsorText = 300
	MaxBannerBytes = 2 << 20
)

// Errors, after the desktop releases' REVIEW035.
var (
	ErrNotFound    = &response.Error{Status: http.StatusNotFound, Code: "REVIEW036", Detail: "없는 협찬처입니다."}
	ErrBannerType  = &response.Error{Status: http.StatusBadRequest, Code: "REVIEW037", Detail: "배너는 JPEG, PNG, GIF, WebP만 올릴 수 있습니다."}
	ErrBannerSize  = &response.Error{Status: http.StatusRequestEntityTooLarge, Code: "REVIEW038", Detail: "배너는 2MB까지 올릴 수 있습니다."}
	ErrDuplicate   = &response.Error{Status: http.StatusConflict, Code: "REVIEW039", Detail: "같은 이름의 협찬처가 있습니다."}
	ErrNoBanner    = &response.Error{Status: http.StatusNotFound, Code: "REVIEW040", Detail: "이 협찬처에는 배너가 없습니다."}
	errDuplicate   = errors.New("sponsor name taken")
	errNoBannerArg = &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.",
		Fields: map[string]string{"file": "배너 파일을 한 장 넣어 주세요."}}
)

// Sponsor is one sponsor as an admin sees it.
type Sponsor struct {
	SponsorID         string    `json:"sponsorId"`
	Name              string    `json:"name"`
	LinkURL           *string   `json:"linkUrl"`
	SponsorText       *string   `json:"sponsorText"`
	SortOrder         int       `json:"sortOrder"`
	ActiveYn          string    `json:"activeYn"`
	BannerContentType *string   `json:"bannerContentType"`
	BannerSize        *int64    `json:"bannerSize"`
	BannerURL         *string   `json:"bannerUrl"`
	CreatedAt         time.Time `json:"createdAt"`
	ModifiedAt        time.Time `json:"modifiedAt"`
	BannerObjectKey   *string   `json:"-"`
}

// Choice is what a member sees of an active sponsor.
type Choice struct {
	SponsorID   string  `json:"sponsorId"`
	Name        string  `json:"name"`
	LinkURL     *string `json:"linkUrl"`
	SponsorText *string `json:"sponsorText"`
	BannerURL   *string `json:"bannerUrl"`
}

// Store is the database side. Repository implements it.
type Store interface {
	List(ctx context.Context, activeOnly bool) ([]Sponsor, error)
	Get(ctx context.Context, id string) (*Sponsor, error)
	Create(ctx context.Context, s Sponsor, actor string) error
	Update(ctx context.Context, s Sponsor, actor string) error
	/* SetBanner points the sponsor at a new banner (key nil: none) and returns the key it had. */
	SetBanner(ctx context.Context, id string, key, contentType *string, size *int64, actor string) (*string, error)
}

// Service holds the rules.
type Service struct {
	store    Store
	files    objectstore.Store
	basePath string
}

// NewService builds the service. basePath is the API path banners are served under (…/review).
func NewService(store Store, files objectstore.Store, basePath string) *Service {
	return &Service{store: store, files: files, basePath: strings.TrimRight(basePath, "/")}
}

/*
Input is the create and edit body. On edit only the fields sent change, and a field sent as null
counts as not sent. An empty linkUrl or sponsorText clears it: a sponsor without a link has a notice
without a link, one without its own notice uses the default notice.
*/
type Input struct {
	Name        *string `json:"name"`
	LinkURL     *string `json:"linkUrl"`
	SponsorText *string `json:"sponsorText"`
	SortOrder   *int    `json:"sortOrder"`
	ActiveYn    *string `json:"activeYn"`
}

func (in Input) apply(s *Sponsor, create bool) error {
	fields := map[string]string{}
	if in.Name != nil || create {
		name := ""
		if in.Name != nil {
			name = strings.Join(strings.Fields(*in.Name), " ")
		}
		if n := utf8.RuneCountInString(name); n == 0 || n > MaxName {
			fields["name"] = fmt.Sprintf("1자부터 %d자 사이로 넣어 주세요.", MaxName)
		}
		s.Name = name
	}
	if in.LinkURL != nil {
		s.LinkURL = optional(*in.LinkURL)
		if s.LinkURL != nil && !ValidLink(*s.LinkURL) {
			fields["linkUrl"] = fmt.Sprintf("http나 https 주소를 한 줄로 %d자까지 넣어 주세요.", MaxLink)
		}
	}
	if in.SponsorText != nil {
		s.SponsorText = optional(*in.SponsorText)
		if s.SponsorText != nil && (utf8.RuneCountInString(*s.SponsorText) > MaxSponsorText || !oneLine(*s.SponsorText)) {
			fields["sponsorText"] = fmt.Sprintf("한 줄로 %d자까지 넣을 수 있습니다.", MaxSponsorText)
		}
	}
	if in.SortOrder != nil {
		if *in.SortOrder < 0 {
			fields["sortOrder"] = "0 이상의 정수를 넣어 주세요."
		}
		s.SortOrder = *in.SortOrder
	}
	if in.ActiveYn != nil {
		switch v := strings.ToUpper(strings.TrimSpace(*in.ActiveYn)); v {
		case "Y", "N":
			s.ActiveYn = v
		default:
			fields["activeYn"] = "Y 또는 N을 넣어 주세요."
		}
	}
	if s.ActiveYn == "" {
		s.ActiveYn = "Y"
	}
	if len(fields) > 0 {
		return &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.", Fields: fields}
	}
	return nil
}

// ValidLink reports whether s is a sponsor link: an http or https address with a host, on one
// line, at most MaxLink characters.
func ValidLink(s string) bool {
	if utf8.RuneCountInString(s) > MaxLink || !oneLine(s) || strings.ContainsAny(s, " \"<>") {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func oneLine(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func optional(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

/* withURL fills the banner's view path, the one members and the desktop app read it from. */
func (s *Service) withURL(x Sponsor) Sponsor {
	if x.BannerObjectKey != nil {
		u := BannerPath(s.basePath, x.SponsorID)
		x.BannerURL = &u
	}
	return x
}

// BannerPath is where members read a sponsor's banner: …/review/sponsors/{id}/banner.
func BannerPath(basePath, sponsorID string) string {
	return strings.TrimRight(basePath, "/") + "/sponsors/" + sponsorID + "/banner"
}

// Choices are the active sponsors in their order, for a member to pick from.
func (s *Service) Choices(ctx context.Context) ([]Choice, error) {
	xs, err := s.store.List(ctx, true)
	if err != nil {
		return nil, err
	}
	out := make([]Choice, 0, len(xs))
	for _, x := range xs {
		x = s.withURL(x)
		out = append(out, Choice{SponsorID: x.SponsorID, Name: x.Name, LinkURL: x.LinkURL, SponsorText: x.SponsorText, BannerURL: x.BannerURL})
	}
	return out, nil
}

// List is every sponsor, active ones first, each in its order.
func (s *Service) List(ctx context.Context) ([]Sponsor, error) {
	xs, err := s.store.List(ctx, false)
	if err != nil {
		return nil, err
	}
	for i := range xs {
		xs[i] = s.withURL(xs[i])
	}
	return xs, nil
}

// Get is one sponsor.
func (s *Service) Get(ctx context.Context, id string) (Sponsor, error) {
	x, err := s.store.Get(ctx, id)
	if err != nil {
		return Sponsor{}, err
	}
	if x == nil {
		return Sponsor{}, ErrNotFound
	}
	return s.withURL(*x), nil
}

// Create adds a sponsor; without a sortOrder it goes last.
func (s *Service) Create(ctx context.Context, in Input, actor string) (Sponsor, error) {
	x := Sponsor{SponsorID: ids.NewULID(), SortOrder: -1}
	if err := in.apply(&x, true); err != nil {
		return Sponsor{}, err
	}
	if err := duplicate(s.store.Create(ctx, x, actor)); err != nil {
		return Sponsor{}, err
	}
	slog.InfoContext(ctx, "[Service] 협찬처 만듦", "sponsorId", x.SponsorID)
	return s.Get(ctx, x.SponsorID)
}

// Update changes the fields sent: name, link, notice, order and whether members can pick it.
func (s *Service) Update(ctx context.Context, id string, in Input, actor string) (Sponsor, error) {
	x, err := s.store.Get(ctx, id)
	if err != nil {
		return Sponsor{}, err
	}
	if x == nil {
		return Sponsor{}, ErrNotFound
	}
	if err := in.apply(x, false); err != nil {
		return Sponsor{}, err
	}
	if err := duplicate(s.store.Update(ctx, *x, actor)); err != nil {
		return Sponsor{}, err
	}
	slog.InfoContext(ctx, "[Service] 협찬처 고침", "sponsorId", id)
	return s.Get(ctx, id)
}

func duplicate(err error) error {
	if errors.Is(err, errDuplicate) {
		return ErrDuplicate
	}
	return err
}

/*
DetectBanner tells the banner format from the file's first bytes, never from the name or the
header the client sent: JPEG, PNG, GIF or WebP.
*/
func DetectBanner(b []byte) (string, bool) {
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "image/jpeg", true
	case len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return "image/png", true
	case len(b) >= 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a"):
		return "image/gif", true
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp", true
	}
	return "", false
}

/*
UploadBanner stores one banner for the sponsor under a new key (sponsors/{id}/banner-<ULID>), points
the row at it and removes the one before. A file that is not one of the four formats by its bytes,
or over MaxBannerBytes, is refused and nothing is stored.
*/
func (s *Service) UploadBanner(ctx context.Context, id string, body io.Reader, actor string) (Sponsor, error) {
	if body == nil {
		return Sponsor{}, errNoBannerArg
	}
	x, err := s.store.Get(ctx, id)
	if err != nil {
		return Sponsor{}, err
	}
	if x == nil {
		return Sponsor{}, ErrNotFound
	}
	data, err := io.ReadAll(io.LimitReader(body, MaxBannerBytes+1))
	if err != nil {
		return Sponsor{}, response.ErrInvalidRequest
	}
	if len(data) > MaxBannerBytes {
		return Sponsor{}, ErrBannerSize
	}
	ct, ok := DetectBanner(data)
	if !ok {
		return Sponsor{}, ErrBannerType
	}
	key := "sponsors/" + id + "/banner-" + ids.NewULID()
	if err := s.files.Put(ctx, key, ct, data); err != nil {
		return Sponsor{}, err
	}
	size := int64(len(data))
	old, err := s.store.SetBanner(ctx, id, &key, &ct, &size, actor)
	if err != nil {
		s.remove(ctx, id, &key)
		return Sponsor{}, err
	}
	s.remove(ctx, id, old)
	slog.InfoContext(ctx, "[Service] 협찬처 배너 올림", "sponsorId", id, "contentType", ct, "size", size)
	return s.Get(ctx, id)
}

// DeleteBanner takes the sponsor's banner away; its drafts then open with the notice alone.
func (s *Service) DeleteBanner(ctx context.Context, id, actor string) (Sponsor, error) {
	x, err := s.store.Get(ctx, id)
	if err != nil {
		return Sponsor{}, err
	}
	if x == nil {
		return Sponsor{}, ErrNotFound
	}
	old, err := s.store.SetBanner(ctx, id, nil, nil, nil, actor)
	if err != nil {
		return Sponsor{}, err
	}
	s.remove(ctx, id, old)
	slog.InfoContext(ctx, "[Service] 협찬처 배너 지움", "sponsorId", id)
	return s.Get(ctx, id)
}

func (s *Service) remove(ctx context.Context, id string, key *string) {
	if key == nil {
		return
	}
	if err := s.files.Delete(context.WithoutCancel(ctx), *key); err != nil {
		slog.WarnContext(ctx, "[Service] 협찬처 배너 파일을 지우지 못함", "sponsorId", id, "err", err)
	}
}

// Banner is a sponsor's banner as the view endpoint streams it.
type Banner struct {
	FileName    string
	ContentType string
	Size        int64
	Body        io.ReadCloser
}

/*
OpenBanner streams a sponsor's banner from the bucket. An inactive sponsor's banner is still
served: reviews that picked it before keep their top. The caller closes Body.
*/
func (s *Service) OpenBanner(ctx context.Context, id string) (Banner, error) {
	x, err := s.store.Get(ctx, id)
	if err != nil {
		return Banner{}, err
	}
	if x == nil {
		return Banner{}, ErrNotFound
	}
	if x.BannerObjectKey == nil || x.BannerContentType == nil {
		return Banner{}, ErrNoBanner
	}
	rc, size, err := s.files.Open(ctx, *x.BannerObjectKey)
	if errors.Is(err, objectstore.ErrNotFound) {
		return Banner{}, ErrNoBanner
	}
	if err != nil {
		return Banner{}, err
	}
	if size < 0 && x.BannerSize != nil {
		size = *x.BannerSize
	}
	return Banner{FileName: blocks.BannerFile(*x.BannerContentType), ContentType: *x.BannerContentType, Size: size, Body: rc}, nil
}
