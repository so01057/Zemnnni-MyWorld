// Package push stores browsers' Web Push subscriptions and sends pushes to them. Without VAPID
// keys the service still starts; sending is skipped with one warning at startup.
//
// Java counterpart: com.zemnnni.plan.domain.push (PushSenderService, PushController).
package push

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/webpush"
)

// Subscription is one pl_push_subscriptions row.
type Subscription struct {
	ID       string
	UserID   string
	Endpoint string
	P256dh   string
	Auth     string
	CreateDt *time.Time
	ModifyDt *time.Time
}

// Service keeps subscriptions and sends.
type Service struct {
	pool      *pgxpool.Pool
	endpoints webpush.Endpoints
	sender    *webpush.Sender
	publicKey string
}

// NewService builds the service. With an empty key sending is off; a key pair that does not
// parse also turns it off, logged, without stopping the service. extraOrigins are accepted next
// to the browsers' push services, for a fake push server in local tests; production has none.
func NewService(pool *pgxpool.Pool, publicKey, privateKey, subject string, extraOrigins []string) *Service {
	s := &Service{pool: pool, publicKey: publicKey}
	if len(extraOrigins) > 0 {
		endpoints, err := webpush.NewEndpoints(extraOrigins...)
		if err != nil {
			slog.Error("[PushSenderService] WEB_PUSH_EXTRA_ORIGINS 를 읽지 못해 무시합니다.", "error", err.Error())
		} else {
			s.endpoints = endpoints
			slog.Warn("[PushSenderService] 시험용 푸시 주소가 허용돼 있습니다. 운영에서는 WEB_PUSH_EXTRA_ORIGINS 를 비워 두세요.", "origins", extraOrigins)
		}
	}
	if publicKey == "" || privateKey == "" {
		slog.Warn("[PushSenderService] VAPID 키가 설정되지 않아 웹 푸시 발송이 비활성화됩니다.")
		return s
	}
	keys, err := webpush.ParseKeys(publicKey, privateKey)
	if err != nil {
		slog.Error("[PushSenderService] PushService 초기화 실패", "error", err.Error())
		return s
	}
	s.sender = webpush.NewSender(keys, subject, s.endpoints)
	slog.Info("[PushSenderService] VAPID 기반 웹 푸시 서비스 초기화 완료")
	return s
}

// SubscribeRequest is what the browser sends after PushManager.subscribe.
type SubscribeRequest struct {
	Endpoint *string `json:"endpoint"`
	P256dh   *string `json:"p256dh"`
	Auth     *string `json:"auth"`
}

/* maxPerUser is how many subscriptions one user keeps. */
const maxPerUser = 20

// Subscribe upserts by endpoint: the same browser subscribing again only updates the keys
// (and the owner). Values no browser would send are COMMON400. Past maxPerUser the user's least
// recently registered subscriptions are removed.
func (s *Service) Subscribe(ctx context.Context, in SubscribeRequest, userID string) error {
	endpoint, p256dh, auth := platform.Deref(in.Endpoint), platform.Deref(in.P256dh), platform.Deref(in.Auth)
	if s.endpoints.Check(endpoint) != nil || webpush.CheckKeys(p256dh, auth) != nil {
		return response.ErrInvalidRequest
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return save(ctx, tx, endpoint, p256dh, auth, userID)
	})
}

func save(ctx context.Context, tx pgx.Tx, endpoint, p256dh, auth, userID string) error {
	/* One registration per user at a time, or two could each miss the other's row when counting. */
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('pl_push_subscriptions:' || $1::text, 0))`, userID); err != nil {
		return err
	}
	now := platform.Now()
	tag, err := tx.Exec(ctx, `INSERT INTO pl_push_subscriptions
		(id, user_id, endpoint, p256dh_key, auth_key, creator, create_dt, modifier, modify_dt)
		VALUES ($1, $2, $3, $4, $5, $2, $6, $2, $6)
		ON CONFLICT (endpoint) DO UPDATE SET user_id = EXCLUDED.user_id, p256dh_key = EXCLUDED.p256dh_key,
			auth_key = EXCLUDED.auth_key, modifier = EXCLUDED.modifier, modify_dt = EXCLUDED.modify_dt`,
		platform.NewID(), userID, endpoint, p256dh, auth, now)
	if err != nil {
		return err
	}
	old, err := tx.Exec(ctx, `DELETE FROM pl_push_subscriptions WHERE id IN (
		SELECT id FROM pl_push_subscriptions WHERE user_id = $1
		ORDER BY (endpoint = $2) DESC, COALESCE(modify_dt, create_dt) DESC NULLS LAST, id DESC OFFSET $3)`,
		userID, endpoint, maxPerUser)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "[PushSenderService] 푸시 구독 등록·갱신", "user", userID, "rows", tag.RowsAffected(), "removedOld", old.RowsAffected())
	return nil
}

// Unsubscribe removes the endpoint when it belongs to the user. Any stored endpoint can be
// removed, so only a NUL, which Postgres text cannot hold, is refused.
func (s *Service) Unsubscribe(ctx context.Context, endpoint *string, userID string) error {
	if strings.ContainsRune(platform.Deref(endpoint), 0) {
		return response.ErrInvalidRequest
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM pl_push_subscriptions WHERE endpoint = $1 AND user_id = $2`, endpoint, userID)
	return err
}

// SubscriptionInfo is the debugging view of one subscription.
type SubscriptionInfo struct {
	ID        string          `json:"id"`
	Endpoint  string          `json:"endpoint"`
	P256dhLen int             `json:"p256dhLen"`
	AuthLen   int             `json:"authLen"`
	CreateDt  *jtime.DateTime `json:"createDt"`
	ModifyDt  *jtime.DateTime `json:"modifyDt"`
}

// List shows the user's subscriptions (count, endpoint, key lengths) for debugging stale ones.
func (s *Service) List(ctx context.Context, userID string) ([]SubscriptionInfo, error) {
	subs, err := s.byUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []SubscriptionInfo{}
	for _, x := range subs {
		out = append(out, SubscriptionInfo{ID: x.ID, Endpoint: x.Endpoint, P256dhLen: len(x.P256dh), AuthLen: len(x.Auth),
			CreateDt: jtime.DateTimePtr(x.CreateDt), ModifyDt: jtime.DateTimePtr(x.ModifyDt)})
	}
	return out, nil
}

func (s *Service) byUser(ctx context.Context, userID string) ([]Subscription, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, user_id, endpoint, p256dh_key, auth_key, create_dt, modify_dt
		FROM pl_push_subscriptions WHERE user_id = $1 ORDER BY create_dt, id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Subscription, error) {
		var x Subscription
		err := r.Scan(&x.ID, &x.UserID, &x.Endpoint, &x.P256dh, &x.Auth, &x.CreateDt, &x.ModifyDt)
		return x, err
	})
}

// Payload is what the service worker shows: title, body and the page to open.
func Payload(title, body string, eventID *string) []byte {
	page := "/"
	if eventID != nil {
		page = "/?eventId=" + *eventID
	}
	b, _ := json.Marshal(map[string]string{"title": title, "body": body, "url": page})
	return b
}

// SendToUser pushes to every subscription of the user. A subscription the push service says
// is gone (404, 410) is deleted. Failures are logged; the caller's work is already committed.
func (s *Service) SendToUser(ctx context.Context, userID, title, body string, eventID *string) {
	if s.sender == nil {
		return
	}
	subs, err := s.byUser(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "[PushSenderService] 구독 조회 실패", "user", userID, "error", err.Error())
		return
	}
	slog.InfoContext(ctx, "[PushSenderService] sendToUser 시작", "user", userID, "subscriptions", len(subs))
	s.deliver(ctx, subs, Payload(title, body, eventID))
}

/* deliver sends payload to each subscription. Logs name a subscription by its row ID and push host, never by its endpoint. */
func (s *Service) deliver(ctx context.Context, subs []Subscription, payload []byte) {
	for _, sub := range subs {
		host := pushHost(sub.Endpoint)
		status, err := s.sender.Send(ctx, webpush.Subscription{Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth}, payload)
		switch {
		case errors.Is(err, webpush.ErrEndpoint):
			slog.WarnContext(ctx, "[PushSenderService] 허용되지 않은 구독 주소라 발송을 건너뜀", "subscriptionId", sub.ID)
		case err != nil:
			slog.ErrorContext(ctx, "[PushSenderService] 푸시 발송 중 오류", "subscriptionId", sub.ID, "pushHost", host, "kind", failureKind(err))
		case status == http.StatusNotFound || status == http.StatusGone:
			if _, err := s.pool.Exec(ctx, `DELETE FROM pl_push_subscriptions WHERE id = $1`, sub.ID); err != nil {
				slog.ErrorContext(ctx, "[PushSenderService] 만료된 구독 삭제 실패", "subscriptionId", sub.ID, "pushHost", host, "error", err.Error())
			} else {
				slog.InfoContext(ctx, "[PushSenderService] 만료된 구독 삭제", "subscriptionId", sub.ID, "pushHost", host)
			}
		case status >= 300:
			slog.WarnContext(ctx, "[PushSenderService] 푸시 발송 실패", "status", status, "subscriptionId", sub.ID, "pushHost", host)
		default:
			slog.InfoContext(ctx, "[PushSenderService] 발송 결과", "status", status, "subscriptionId", sub.ID, "pushHost", host)
		}
	}
}

/* pushHost is the push service's host name, the only part of an endpoint the logs show: the rest identifies one browser. */
func pushHost(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

/* failureKind names why a send got no status. The error text stays out of the logs. */
func failureKind(err error) string {
	var (
		timeout net.Error
		network *net.OpError
		cert    *tls.CertificateVerificationError
		record  tls.RecordHeaderError
		request *url.Error
	)
	switch {
	case errors.Is(err, context.Canceled):
		return "취소됨"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "시간 초과"
	case errors.As(err, &network), errors.As(err, &cert), errors.As(err, &record), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "연결 실패"
	case errors.As(err, &request):
		return "응답 해석 실패"
	default:
		return "요청 준비 실패"
	}
}

// Handler serves /api/v1/plan/push.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/plan/push", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/public-key", func(w http.ResponseWriter, r *http.Request) {
			web.Reply(w, r, map[string]string{"publicKey": h.svc.publicKey}, nil)
		})
		r.Get("/subscriptions", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.List(r.Context(), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Post("/subscribe", func(w http.ResponseWriter, r *http.Request) {
			var in SubscribeRequest
			if web.Decode(w, r, &in) {
				web.Done(w, r, h.svc.Subscribe(r.Context(), in, web.UserID(r)))
			}
		})
		r.Delete("/subscribe", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Endpoint *string `json:"endpoint"`
			}
			if web.Decode(w, r, &in) {
				web.Done(w, r, h.svc.Unsubscribe(r.Context(), in.Endpoint, web.UserID(r)))
			}
		})
	})
}
