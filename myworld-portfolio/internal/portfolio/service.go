package portfolio

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Store is what the service needs from the data layer. Repository implements it on Postgres;
// tests use a map.
type Store interface {
	Find(ctx context.Context, id string) (*Portfolio, error)
	ListByUser(ctx context.Context, userID string) ([]Portfolio, error)
	LinksOf(ctx context.Context, portfolioIDs []string) ([]Link, error)
	Insert(ctx context.Context, p Portfolio) error
	Update(ctx context.Context, p Portfolio) error
	Delete(ctx context.Context, id string) error
	InsertLinks(ctx context.Context, links []Link) error
	DeleteLinks(ctx context.Context, portfolioID string) error
	RemoveUser(ctx context.Context, userID string) (links, portfolios, members int64, err error)
	// Tx runs fn with a Store bound to one transaction.
	Tx(ctx context.Context, fn func(Store) error) error
}

// Service holds the portfolio rules: owners (and admins) only, links replaced as a whole.
type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) *Service {
	return &Service{store: store, now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }}
}

// Create stores a new portfolio for user and returns it with its links.
func (s *Service) Create(ctx context.Context, in Input, user authheader.User) (Response, error) {
	if in.PortfolioName == nil || blank(*in.PortfolioName) {
		return Response{}, errNameRequired()
	}
	t := s.now()
	p := Portfolio{ID: ids.NewULID(), UserID: user.ID, Name: *in.PortfolioName, Subtitle: nilIfBlank(in.Subtitle),
		Description: nilIfBlank(in.Description), TechStack: nilIfBlank(in.TechStack), StartDt: nilIfBlank(in.StartDt),
		EndDt: nilIfBlank(in.EndDt), ProjectRole: nilIfBlank(in.ProjectRole), UseYn: ids.Yes,
		Creator: user.ID, CreateDt: t, Modifier: user.ID, ModifyDt: t}
	var links []Link
	if in.Links != nil {
		links = newLinks(p.ID, *in.Links)
	}
	err := s.store.Tx(ctx, func(tx Store) error {
		if err := tx.Insert(ctx, p); err != nil {
			return err
		}
		return tx.InsertLinks(ctx, links)
	})
	if err != nil {
		return Response{}, dataError(err)
	}
	slog.InfoContext(ctx, "[Service] 포트폴리오 등록", "id", p.ID, "userId", user.ID)
	return respond(p, links, detailDate), nil
}

// Get returns one portfolio the user owns. Admins may read anyone's.
func (s *Service) Get(ctx context.Context, id string, user authheader.User) (Response, error) {
	p, err := s.owned(ctx, s.store, id, user)
	if err != nil {
		return Response{}, err
	}
	links, err := s.store.LinksOf(ctx, []string{id})
	if err != nil {
		return Response{}, err
	}
	return respond(*p, links, detailDate), nil
}

// Mine lists the user's portfolios with their links, read in one query for all of them.
func (s *Service) Mine(ctx context.Context, userID string) ([]Response, error) {
	list, err := s.store.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Response, 0, len(list))
	if len(list) == 0 {
		return out, nil
	}
	idList := make([]string, 0, len(list))
	for _, p := range list {
		idList = append(idList, p.ID)
	}
	links, err := s.store.LinksOf(ctx, idList)
	if err != nil {
		return nil, err
	}
	byPortfolio := map[string][]Link{}
	for _, l := range links {
		byPortfolio[l.PortfolioID] = append(byPortfolio[l.PortfolioID], l)
	}
	for _, p := range list {
		out = append(out, respond(p, byPortfolio[p.ID], listDate))
	}
	return out, nil
}

// Update changes the fields the request carries. A blank optional field is cleared; a blank name
// is refused, as in Create. Links given replace all links; links left out stay. useYn changes
// only to Y or N.
func (s *Service) Update(ctx context.Context, id string, in Input, user authheader.User) (Response, error) {
	var out Response
	err := s.store.Tx(ctx, func(tx Store) error {
		p, err := s.owned(ctx, tx, id, user)
		if err != nil {
			return err
		}
		if in.PortfolioName != nil && blank(*in.PortfolioName) {
			return errNameRequired()
		}
		apply(p, in)
		p.Modifier, p.ModifyDt = user.ID, s.now()
		if err := tx.Update(ctx, *p); err != nil {
			return err
		}
		var links []Link
		if in.Links != nil {
			links = newLinks(id, *in.Links)
			if err := tx.DeleteLinks(ctx, id); err != nil {
				return err
			}
			if err := tx.InsertLinks(ctx, links); err != nil {
				return err
			}
		} else if links, err = tx.LinksOf(ctx, []string{id}); err != nil {
			return err
		}
		out = respond(*p, links, detailDate)
		return nil
	})
	if err != nil {
		return Response{}, dataError(err)
	}
	slog.InfoContext(ctx, "[Service] 포트폴리오 수정", "id", id, "modifier", user.ID)
	return out, nil
}

func apply(p *Portfolio, in Input) {
	if in.PortfolioName != nil {
		p.Name = *in.PortfolioName
	}
	for dst, src := range map[**string]*string{
		&p.Subtitle: in.Subtitle, &p.Description: in.Description, &p.TechStack: in.TechStack,
		&p.StartDt: in.StartDt, &p.EndDt: in.EndDt, &p.ProjectRole: in.ProjectRole,
	} {
		if src != nil {
			*dst = nilIfBlank(src)
		}
	}
	if in.UseYn != nil && (*in.UseYn == ids.Yes || *in.UseYn == ids.No) {
		p.UseYn = *in.UseYn
	}
}

// Toggle flips use_yn between Y and N.
func (s *Service) Toggle(ctx context.Context, id string, user authheader.User) error {
	return s.store.Tx(ctx, func(tx Store) error {
		p, err := s.owned(ctx, tx, id, user)
		if err != nil {
			return err
		}
		p.UseYn = ids.YN(p.UseYn != ids.Yes)
		p.Modifier, p.ModifyDt = user.ID, s.now()
		if err := tx.Update(ctx, *p); err != nil {
			return err
		}
		slog.InfoContext(ctx, "[Service] 포트폴리오 상태 변경", "id", id, "useYn", p.UseYn)
		return nil
	})
}

// Delete removes a portfolio and its links.
func (s *Service) Delete(ctx context.Context, id string, user authheader.User) error {
	return s.store.Tx(ctx, func(tx Store) error {
		if _, err := s.owned(ctx, tx, id, user); err != nil {
			return err
		}
		if err := tx.DeleteLinks(ctx, id); err != nil {
			return err
		}
		if err := tx.Delete(ctx, id); err != nil {
			return err
		}
		slog.InfoContext(ctx, "[Service] 포트폴리오 삭제", "id", id, "operator", user.ID)
		return nil
	})
}

// RemoveUser deletes everything a withdrawn user left here: links, portfolios, membership.
// Running it twice gives the same result.
func (s *Service) RemoveUser(ctx context.Context, userID string) error {
	return s.store.Tx(ctx, func(tx Store) error {
		links, portfolios, members, err := tx.RemoveUser(ctx, userID)
		if err != nil {
			return err
		}
		slog.InfoContext(ctx, "[Service] 탈퇴 회원 데이터 삭제", "userId", userID, "links", links, "portfolios", portfolios, "members", members)
		return nil
	})
}

func (s *Service) owned(ctx context.Context, store Store, id string, user authheader.User) (*Portfolio, error) {
	p, err := store.Find(ctx, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, ErrNotFound
	}
	if !user.Admin() && (user.ID == "" || p.UserID != user.ID) {
		slog.WarnContext(ctx, "[Service] 다른 사람의 포트폴리오 접근 차단", "owner", p.UserID, "requester", user.ID)
		return nil, response.ErrForbidden
	}
	return p, nil
}

// newLinks turns request links into rows. Links without a URL are skipped; the sort order is
// the position in the request, as the Java service stored it.
func newLinks(portfolioID string, in []LinkInput) []Link {
	var out []Link
	for i, l := range in {
		if l.LinkURL == nil || strings.TrimSpace(*l.LinkURL) == "" {
			continue
		}
		typ := "ETC"
		if l.LinkType != nil && *l.LinkType != "" {
			typ = *l.LinkType
		}
		label := typ
		if l.LinkLabel != nil {
			label = *l.LinkLabel
		}
		out = append(out, Link{ID: ids.NewULID(), PortfolioID: portfolioID, Type: typ, Label: label,
			URL: strings.TrimSpace(*l.LinkURL), SortOrder: i})
	}
	return out
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

// nilIfBlank stores an empty optional field as NULL. Other values stay as sent, spaces included.
func nilIfBlank(s *string) *string {
	if s == nil || blank(*s) {
		return nil
	}
	return s
}

func errNameRequired() error {
	return invalid("portfolioName", "포트폴리오 이름을 입력해 주세요.")
}

func invalid(field, msg string) error {
	return &response.Error{Status: response.ErrInvalidRequest.Status, Code: response.ErrInvalidRequest.Code,
		Detail: response.ErrInvalidRequest.Detail, Fields: map[string]string{field: msg}}
}
