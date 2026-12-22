// Package sponsortemplates is the review sites' sponsor code templates (T-40dd). A site's sponsor
// code HTML is the same for every campaign but its code, so an admin registers it once with
// blocks.CodePlaceholder where the code goes, and a review picks the site and gives only the code
// value (reviews merges the two). Members list the live templates to pick from; admins register,
// edit and turn them off. Nothing here fetches an address in a template or sends one to the model.
package sponsortemplates

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

// Bounds of a template.
const (
	MaxName     = 50
	MaxCodeHint = 300
	MaxSort     = 9999
)

// Errors, after REVIEW043 (REVIEW036..040 were the old sponsors' and are not used again).
var (
	ErrNotFound  = &response.Error{Status: http.StatusNotFound, Code: "REVIEW044", Detail: "없는 협찬 템플릿입니다."}
	ErrNameTaken = &response.Error{Status: http.StatusConflict, Code: "REVIEW045", Detail: "같은 이름의 협찬 템플릿이 이미 있습니다. 다른 이름을 넣거나 그 템플릿을 고쳐 주세요."}
	errDuplicate = errors.New("sponsor template name is taken")
)

// Template is one site's sponsor code template.
type Template struct {
	TemplateID string    `json:"templateId"`
	Name       string    `json:"name"`
	HTML       string    `json:"html"`
	CodeHint   *string   `json:"codeHint"`
	UseYn      string    `json:"useYn"`
	SortOrder  int       `json:"sortOrder"`
	CreatedAt  time.Time `json:"createdAt"`
	ModifiedAt time.Time `json:"modifiedAt"`
}

// Choice is what a member sees of a live template: its name and how to find the code, not its HTML.
type Choice struct {
	TemplateID string  `json:"templateId"`
	Name       string  `json:"name"`
	CodeHint   *string `json:"codeHint"`
	SortOrder  int     `json:"sortOrder"`
}

// Store is the database side. Repository implements it.
type Store interface {
	List(ctx context.Context, liveOnly bool) ([]Template, error)
	Get(ctx context.Context, id string) (*Template, error)
	Create(ctx context.Context, t Template, actor string) error
	Update(ctx context.Context, t Template, actor string) (bool, error)
	Disable(ctx context.Context, id, actor string) (bool, error)
}

// Service holds the rules.
type Service struct {
	store Store
}

func NewService(store Store) *Service { return &Service{store: store} }

// Input is the register and edit body. An edit sends the whole template; no sortOrder is 0.
type Input struct {
	Name      string  `json:"name"`
	HTML      string  `json:"html"`
	CodeHint  *string `json:"codeHint"`
	SortOrder int     `json:"sortOrder"`
}

/* check cleans in and refuses what cannot be a template: blocks.CheckSponsorTemplate tries it with a made-up value. */
func (in Input) check() (Input, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.HTML = strings.TrimSpace(in.HTML)
	if in.CodeHint != nil {
		if h := strings.TrimSpace(*in.CodeHint); h == "" {
			in.CodeHint = nil
		} else {
			in.CodeHint = &h
		}
	}
	fields := map[string]string{}
	if n := utf8.RuneCountInString(in.Name); n == 0 || n > MaxName {
		fields["name"] = fmt.Sprintf("1자부터 %d자 사이로 넣어 주세요.", MaxName)
	}
	if reviews.HasControlChar(in.HTML) {
		fields["html"] = reviews.ControlCharMessage
	} else if msg := blocks.CheckSponsorTemplate(in.HTML); msg != "" {
		fields["html"] = msg
	}
	if in.CodeHint != nil {
		if reviews.HasControlChar(*in.CodeHint) {
			fields["codeHint"] = reviews.ControlCharMessage
		} else if utf8.RuneCountInString(*in.CodeHint) > MaxCodeHint {
			fields["codeHint"] = fmt.Sprintf("%d자까지 넣을 수 있습니다.", MaxCodeHint)
		}
	}
	if in.SortOrder < 0 || in.SortOrder > MaxSort {
		fields["sortOrder"] = fmt.Sprintf("0부터 %d 사이로 넣어 주세요.", MaxSort)
	}
	if len(fields) > 0 {
		return in, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.", Fields: fields}
	}
	return in, nil
}

// Choices are the live templates in their order, for a member to pick from.
func (s *Service) Choices(ctx context.Context) ([]Choice, error) {
	ts, err := s.store.List(ctx, true)
	if err != nil {
		return nil, err
	}
	out := make([]Choice, 0, len(ts))
	for _, t := range ts {
		out = append(out, Choice{TemplateID: t.TemplateID, Name: t.Name, CodeHint: t.CodeHint, SortOrder: t.SortOrder})
	}
	return out, nil
}

// List is every template, live ones first in their order, then the turned-off ones.
func (s *Service) List(ctx context.Context) ([]Template, error) {
	return s.store.List(ctx, false)
}

// Create registers a live template.
func (s *Service) Create(ctx context.Context, in Input, actor string) (Template, error) {
	in, err := in.check()
	if err != nil {
		return Template{}, err
	}
	t := Template{TemplateID: ids.NewULID(), Name: in.Name, HTML: in.HTML, CodeHint: in.CodeHint, UseYn: "Y", SortOrder: in.SortOrder}
	if err := s.store.Create(ctx, t, actor); errors.Is(err, errDuplicate) {
		return Template{}, ErrNameTaken
	} else if err != nil {
		return Template{}, err
	}
	slog.InfoContext(ctx, "[Service] 협찬 템플릿 등록", "templateId", t.TemplateID)
	return s.get(ctx, t.TemplateID)
}

// Update replaces a template's name, HTML, hint and order. Reviews made from it keep their code.
func (s *Service) Update(ctx context.Context, id string, in Input, actor string) (Template, error) {
	in, err := in.check()
	if err != nil {
		return Template{}, err
	}
	ok, err := s.store.Update(ctx, Template{TemplateID: id, Name: in.Name, HTML: in.HTML, CodeHint: in.CodeHint, SortOrder: in.SortOrder}, actor)
	switch {
	case errors.Is(err, errDuplicate):
		return Template{}, ErrNameTaken
	case err != nil:
		return Template{}, err
	case !ok:
		return Template{}, ErrNotFound
	}
	slog.InfoContext(ctx, "[Service] 협찬 템플릿 고침", "templateId", id)
	return s.get(ctx, id)
}

// Disable turns a template off: members no longer see or pick it, and reviews made from it keep their code.
func (s *Service) Disable(ctx context.Context, id, actor string) (Template, error) {
	ok, err := s.store.Disable(ctx, id, actor)
	if err != nil {
		return Template{}, err
	}
	if !ok {
		return Template{}, ErrNotFound
	}
	slog.InfoContext(ctx, "[Service] 협찬 템플릿 끔", "templateId", id)
	return s.get(ctx, id)
}

func (s *Service) get(ctx context.Context, id string) (Template, error) {
	t, err := s.store.Get(ctx, id)
	if err != nil {
		return Template{}, err
	}
	if t == nil {
		return Template{}, ErrNotFound
	}
	return *t, nil
}
