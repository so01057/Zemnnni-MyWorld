// Package concepts is the posting concepts: named prompts (laid-back, neat, playful, ...) that
// set the mood of a review draft. Members list the live ones to pick from; admins add, edit,
// archive and order them. An edit never changes a row: it adds the next version and archives the
// one before, so a draft keeps pointing at the exact version that wrote it. The versions of one
// concept share origin_id, the id of version 1.
package concepts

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
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

// Statuses.
const (
	StatusActive   = "ACTIVE"
	StatusArchived = "ARCHIVED"
)

// Bounds of a concept.
const (
	MaxName        = 20
	MaxDescription = 100
	MaxPrompt      = 4000
)

// Errors, after the review's REVIEW001..024.
var (
	ErrNotFound  = &response.Error{Status: http.StatusNotFound, Code: "REVIEW025", Detail: "없는 컨셉입니다."}
	ErrNotActive = &response.Error{Status: http.StatusConflict, Code: "REVIEW026", Detail: "보관된 컨셉 버전은 고치거나 보관할 수 없습니다. 지금 버전을 골라 주세요."}
	ErrBadOrder  = &response.Error{Status: http.StatusBadRequest, Code: "REVIEW027", Detail: "순서에는 쓰는 중인 컨셉을 모두 한 번씩 넣어 주세요."}
	errNotActive = errors.New("concept is not active")
)

// Concept is one version of a concept.
type Concept struct {
	ConceptID    string    `json:"conceptId"`
	OriginID     string    `json:"originId"`
	Version      int       `json:"version"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	WriterPrompt string    `json:"writerPrompt"`
	EditorPrompt string    `json:"editorPrompt"`
	Status       string    `json:"status"`
	SortOrder    int       `json:"sortOrder"`
	CreatedAt    time.Time `json:"createdAt"`
	ModifiedAt   time.Time `json:"modifiedAt"`
}

// Choice is what a member sees of a live concept: no prompts.
type Choice struct {
	ConceptID   string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort"`
}

// Store is the database side. Repository implements it.
type Store interface {
	List(ctx context.Context, activeOnly bool) ([]Concept, error)
	Get(ctx context.Context, id string) (*Concept, error)
	Create(ctx context.Context, c Concept, actor string) error
	Revise(ctx context.Context, id string, next Concept, actor string) error
	Archive(ctx context.Context, id, actor string) error
	Reorder(ctx context.Context, ids []string, actor string) error
}

// Service holds the rules.
type Service struct {
	store Store
}

func NewService(store Store) *Service { return &Service{store: store} }

// Input is the create and edit body. An edit sends the whole concept.
type Input struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	WriterPrompt string `json:"writerPrompt"`
	EditorPrompt string `json:"editorPrompt"`
}

func (in Input) check() (Input, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.Description = strings.Join(strings.Fields(in.Description), " ")
	in.WriterPrompt = strings.TrimSpace(in.WriterPrompt)
	in.EditorPrompt = strings.TrimSpace(in.EditorPrompt)
	fields := map[string]string{}
	size := func(field, v string, lo, hi int) {
		if reviews.HasControlChar(v) {
			fields[field] = reviews.ControlCharMessage
		} else if n := utf8.RuneCountInString(v); n < lo || n > hi {
			fields[field] = fmt.Sprintf("%d자부터 %d자 사이로 넣어 주세요.", lo, hi)
		}
	}
	size("name", in.Name, 1, MaxName)
	size("description", in.Description, 1, MaxDescription)
	size("writerPrompt", in.WriterPrompt, 1, MaxPrompt)
	size("editorPrompt", in.EditorPrompt, 0, MaxPrompt)
	if len(fields) > 0 {
		return in, &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.", Fields: fields}
	}
	return in, nil
}

// Choices are the live concepts in their order, for a member to pick from.
func (s *Service) Choices(ctx context.Context) ([]Choice, error) {
	cs, err := s.store.List(ctx, true)
	if err != nil {
		return nil, err
	}
	out := make([]Choice, 0, len(cs))
	for _, c := range cs {
		out = append(out, Choice{ConceptID: c.ConceptID, Name: c.Name, Description: c.Description, SortOrder: c.SortOrder})
	}
	return out, nil
}

// List is every version, live ones first in their order, then the archived ones.
func (s *Service) List(ctx context.Context) ([]Concept, error) {
	return s.store.List(ctx, false)
}

// Create adds a new concept as version 1 at the end of the order.
func (s *Service) Create(ctx context.Context, in Input, actor string) (Concept, error) {
	in, err := in.check()
	if err != nil {
		return Concept{}, err
	}
	id := ids.NewULID()
	c := Concept{ConceptID: id, OriginID: id, Version: 1, Name: in.Name, Description: in.Description, WriterPrompt: in.WriterPrompt,
		EditorPrompt: in.EditorPrompt, Status: StatusActive}
	if err := s.store.Create(ctx, c, actor); err != nil {
		return Concept{}, err
	}
	slog.InfoContext(ctx, "[Service] 컨셉 만듦", "conceptId", id)
	return s.get(ctx, id)
}

// Update makes the next version of a live concept and archives the one before. It returns the
// new version.
func (s *Service) Update(ctx context.Context, id string, in Input, actor string) (Concept, error) {
	in, err := in.check()
	if err != nil {
		return Concept{}, err
	}
	next := Concept{ConceptID: ids.NewULID(), Name: in.Name, Description: in.Description, WriterPrompt: in.WriterPrompt,
		EditorPrompt: in.EditorPrompt, Status: StatusActive}
	if err := s.mapped(ctx, id, s.store.Revise(ctx, id, next, actor)); err != nil {
		return Concept{}, err
	}
	slog.InfoContext(ctx, "[Service] 컨셉 새 버전", "from", id, "conceptId", next.ConceptID)
	return s.get(ctx, next.ConceptID)
}

// Archive takes a live concept out of the list. Reviews that picked it get 409 REVIEW023 on
// their next draft until the owner picks another.
func (s *Service) Archive(ctx context.Context, id, actor string) (Concept, error) {
	if err := s.mapped(ctx, id, s.store.Archive(ctx, id, actor)); err != nil {
		return Concept{}, err
	}
	slog.InfoContext(ctx, "[Service] 컨셉 보관", "conceptId", id)
	return s.get(ctx, id)
}

// OrderInput is the order body: every live concept id once, first shown first.
type OrderInput struct {
	ConceptIDs []string `json:"conceptIds"`
}

// Reorder sets the order of the live concepts.
func (s *Service) Reorder(ctx context.Context, in OrderInput, actor string) ([]Concept, error) {
	if err := s.store.Reorder(ctx, in.ConceptIDs, actor); err != nil {
		return nil, err
	}
	return s.store.List(ctx, true)
}

/* mapped turns the store's not-active into 404 when the id is unknown, 409 when it is archived. */
func (s *Service) mapped(ctx context.Context, id string, err error) error {
	if !errors.Is(err, errNotActive) {
		return err
	}
	c, gerr := s.store.Get(ctx, id)
	if gerr != nil {
		return gerr
	}
	if c == nil {
		return ErrNotFound
	}
	return ErrNotActive
}

func (s *Service) get(ctx context.Context, id string) (Concept, error) {
	c, err := s.store.Get(ctx, id)
	if err != nil {
		return Concept{}, err
	}
	if c == nil {
		return Concept{}, ErrNotFound
	}
	return *c, nil
}
