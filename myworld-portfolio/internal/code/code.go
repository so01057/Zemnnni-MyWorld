// Package code serves the public code lists (GET /api/v1/codes/{groupCode}), such as the link
// types a portfolio link can have.
//
// Java counterpart: com.zemnnni.portfolio.domain.code.
package code

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Response matches the Java CodeResponse.
type Response struct {
	Code     string  `json:"code"`
	CodeName string  `json:"codeName"`
	EtcYn    string  `json:"etcYn"`
	ExtJSON  *string `json:"extJson"`
}

// Repository reads pf_code.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// InGroup returns the codes in use in one group, in screen order.
func (r *Repository) InGroup(ctx context.Context, group string) ([]Response, error) {
	rows, err := r.pool.Query(ctx, `SELECT code, code_name, etc_yn, ext_json FROM pf_code
		WHERE group_code = $1 AND use_yn = 'Y' ORDER BY sort_order`, group)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Response, error) {
		var x Response
		err := row.Scan(&x.Code, &x.CodeName, &x.EtcYn, &x.ExtJSON)
		return x, err
	})
}

// Service has no rules of its own yet; it keeps the handler off the repository.
type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) InGroup(ctx context.Context, group string) ([]Response, error) {
	out, err := s.repo.InGroup(ctx, group)
	if out == nil {
		out = []Response{}
	}
	return out, err
}

// Handler serves the code API.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Get("/api/v1/codes/{groupCode}", func(w http.ResponseWriter, r *http.Request) {
		out, err := h.svc.InGroup(r.Context(), chi.URLParam(r, "groupCode"))
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		response.OK(w, out)
	})
}
