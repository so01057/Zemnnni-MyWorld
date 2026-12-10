// Package periodshare links one user's period records to exactly one other person (a partner, a
// guardian) by a code, independent of calendars. The owner issues a code (PENDING), the other
// person redeems it (ACTIVE), and either side can end the link.
//
// Java counterpart: com.zemnnni.plan.domain.periodshare (PeriodShareService, PeriodShareController).
package periodshare

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/authclient"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/invite"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// MaxLabelLength bounds the name the owner shows to the viewer.
const MaxLabelLength = 50

// Share is one pl_period_shares row.
type Share struct {
	ID         string
	OwnerID    string
	ViewerID   *string
	InviteCode *string
	Label      *string
	UseYn      string
}

// Response matches the Java PeriodShareResponse: a card in the owner's list.
type Response struct {
	ID                string  `json:"id"`
	Status            string  `json:"status"`
	InviteCode        *string `json:"inviteCode"`
	ViewerID          *string `json:"viewerId"`
	ViewerDisplayName *string `json:"viewerDisplayName"`
	Label             *string `json:"label"`
}

// Service holds the share rules.
type Service struct {
	pool *pgxpool.Pool
	auth *authclient.Client
}

func NewService(pool *pgxpool.Pool, auth *authclient.Client) *Service {
	return &Service{pool: pool, auth: auth}
}

func (s *Service) response(ctx context.Context, x Share) Response {
	out := Response{ID: x.ID, Status: "PENDING", ViewerID: x.ViewerID, Label: x.Label}
	if x.ViewerID == nil {
		out.InviteCode = x.InviteCode
		return out
	}
	out.Status = "ACTIVE"
	name, ok := s.auth.Nickname(ctx, *x.ViewerID)
	if !ok {
		name = authclient.Fallback(*x.ViewerID)
	}
	out.ViewerDisplayName = &name
	return out
}

const columns = `id, owner_id, viewer_id, invite_code, label, use_yn`

func scan(r pgx.CollectableRow) (Share, error) {
	var x Share
	err := r.Scan(&x.ID, &x.OwnerID, &x.ViewerID, &x.InviteCode, &x.Label, &x.UseYn)
	return x, err
}

func find(ctx context.Context, db platform.DB, id string) (Share, error) {
	rows, err := db.Query(ctx, `SELECT `+columns+` FROM pl_period_shares WHERE id = $1`, id)
	if err != nil {
		return Share{}, err
	}
	x, err := pgx.CollectOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return Share{}, planerr.New(planerr.ShareNotFound)
	}
	return x, err
}

// Create issues a new code. The owner passes it on (a chat app, say) and the other person
// redeems it.
func (s *Service) Create(ctx context.Context, ownerID string) (Response, error) {
	x := Share{ID: platform.NewID(), OwnerID: ownerID, UseYn: "Y"}
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		code, err := invite.Unique(func(code string) (bool, error) {
			return platform.Exists(ctx, tx, `SELECT 1 FROM pl_period_shares WHERE invite_code = $1 AND use_yn = 'Y'`, code)
		})
		if err != nil {
			return err
		}
		x.InviteCode = &code
		now := platform.Now()
		_, err = tx.Exec(ctx, `INSERT INTO pl_period_shares (id, owner_id, invite_code, use_yn, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, 'Y', $2, $4, $2, $4)`, x.ID, ownerID, code, now)
		return err
	})
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[PeriodShareService] 생리 공유 코드 발급 완료", "owner", ownerID, "shareId", x.ID)
	return s.response(ctx, x), nil
}

// Mine lists the owner's links, pending codes and connected people, newest first.
func (s *Service) Mine(ctx context.Context, ownerID string) ([]Response, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM pl_period_shares WHERE owner_id = $1 AND use_yn = 'Y'
		ORDER BY create_dt DESC NULLS LAST, id DESC`, ownerID)
	if err != nil {
		return nil, err
	}
	shares, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, err
	}
	out := []Response{}
	for _, x := range shares {
		out = append(out, s.response(ctx, x))
	}
	return out, nil
}

// Redeem connects the viewer with the code. Not one's own code, not a used code, and not a
// second link to the same person.
func (s *Service) Redeem(ctx context.Context, code *string, viewerID string) (Response, error) {
	if platform.Blank(code) {
		return Response{}, planerr.New(planerr.ShareCodeRequired)
	}
	var x Share
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		rows, err := tx.Query(ctx, `SELECT `+columns+` FROM pl_period_shares WHERE invite_code = $1 AND use_yn = 'Y' LIMIT 1`,
			strings.ToUpper(strings.TrimSpace(*code)))
		if err != nil {
			return err
		}
		x, err = pgx.CollectOneRow(rows, scan)
		if errors.Is(err, pgx.ErrNoRows) {
			return planerr.New(planerr.ShareCodeInvalid)
		}
		if err != nil {
			return err
		}
		if x.OwnerID == viewerID {
			return planerr.New(planerr.ShareCodeOwn)
		}
		if x.ViewerID != nil {
			return planerr.New(planerr.ShareCodeUsed)
		}
		linked, err := platform.Exists(ctx, tx, `SELECT 1 FROM pl_period_shares WHERE owner_id = $1 AND viewer_id = $2 AND use_yn = 'Y'`,
			x.OwnerID, viewerID)
		if err != nil {
			return err
		}
		if linked {
			return planerr.New(planerr.ShareAlreadyConnected)
		}
		x.ViewerID, x.InviteCode = &viewerID, nil
		_, err = tx.Exec(ctx, `UPDATE pl_period_shares SET viewer_id = $2, invite_code = NULL, modifier = $2, modify_dt = $3 WHERE id = $1`,
			x.ID, viewerID, platform.Now())
		return err
	})
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[PeriodShareService] 생리 공유 연결 완료", "owner", x.OwnerID, "viewer", viewerID, "shareId", x.ID)
	return s.response(ctx, x), nil
}

// Revoke ends a link or cancels a code; the owner or the viewer may do it.
func (s *Service) Revoke(ctx context.Context, id, requesterID string) error {
	return platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		x, err := find(ctx, tx, id)
		if err != nil {
			return err
		}
		if x.OwnerID != requesterID && (x.ViewerID == nil || *x.ViewerID != requesterID) {
			return planerr.New(planerr.ShareRevokeForbidden)
		}
		_, err = tx.Exec(ctx, `UPDATE pl_period_shares SET use_yn = 'N', modifier = $2, modify_dt = $3 WHERE id = $1`, id, requesterID, platform.Now())
		if err == nil {
			slog.InfoContext(ctx, "[PeriodShareService] 생리 공유 연결 해지", "shareId", id, "requester", requesterID)
		}
		return err
	})
}

// UpdateLabel sets the name the viewer sees for the owner (blank clears it).
func (s *Service) UpdateLabel(ctx context.Context, id string, label *string, ownerID string) (Response, error) {
	var x Share
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		var err error
		if x, err = find(ctx, tx, id); err != nil {
			return err
		}
		if x.OwnerID != ownerID {
			return planerr.New(planerr.ShareUpdateOwnerOnly)
		}
		var value *string
		if label != nil {
			trimmed := strings.TrimSpace(*label)
			if utf8.RuneCountInString(trimmed) > MaxLabelLength {
				return planerr.New(planerr.ShareLabelTooLong, MaxLabelLength)
			}
			if trimmed != "" {
				value = &trimmed
			}
		}
		x.Label = value
		_, err = tx.Exec(ctx, `UPDATE pl_period_shares SET label = $2, modifier = $3, modify_dt = $4 WHERE id = $1`, id, value, ownerID, platform.Now())
		return err
	})
	if err != nil {
		return Response{}, err
	}
	return s.response(ctx, x), nil
}

// Handler serves /api/v1/plan/period/shares.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Mount adds /shares under the /api/v1/plan/period router.
func (h *Handler) Mount(r chi.Router) {
	r.Route("/shares", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.Mine(r.Context(), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Post("/", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.Create(r.Context(), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Post("/redeem", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				InviteCode *string `json:"inviteCode"`
			}
			if web.Decode(w, r, &in) {
				out, err := h.svc.Redeem(r.Context(), in.InviteCode, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Put("/{id}/label", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Label *string `json:"label"`
			}
			if web.Decode(w, r, &in) {
				out, err := h.svc.UpdateLabel(r.Context(), chi.URLParam(r, "id"), in.Label, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.Revoke(r.Context(), chi.URLParam(r, "id"), web.UserID(r)))
		})
	})
}
