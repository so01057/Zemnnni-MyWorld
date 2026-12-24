// Package app assembles the service: migrate, build the router. main only adds the HTTP server
// around it, so tests can build the exact same handler.
//
// yuunnmy gathers features for one person, the blog owner. Each feature lives in
// internal/<feature>/ and mounts under BasePath/<feature>; the blog review is the first. Who may
// use them is internal/access: users ask, an admin approves, and only then are they members.
package app

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/health"
	"github.com/so01057/Zemnnni-MyWorld/go-common/membership"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"
	"github.com/so01057/Zemnnni-MyWorld/go-common/withdrawal"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/access"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/cleanup"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/admin"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/collect"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/concepts"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/desktop"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/places"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/sponsortemplates"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/styleguide"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/thumb"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

// BasePath is where the gateway will route yuunnmy traffic.
const BasePath = "/api/v1/yuunnmy"

// The consumer group and the fixed consumer name yuunnmy reads the user-withdrawn stream with. One
// name, so a restarted process picks up the messages it took and never acknowledged.
const (
	withdrawalGroup    = "yuunnmy"
	withdrawalConsumer = "main"
)

// Tables are the yuunnmy membership tables (go-common membership, like every member service).
var Tables = membership.Tables{Member: "yu_service_member", Policy: "yu_access_policy", Grade: "yu_grade_master"}

/*
Prepare migrates the database and closes the collection runs, style guide runs, draft generations
and Claude calls a stopped process left running. With notify (cfg.Notify.Enabled), the owners of
the interrupted drafts are told they failed.

It returns whether notifications are on from here: notify, unless the outbox table is missing or
not the shape migration 00020 gave it. The service then starts as if notifications were off. Why
they are off is logged here, once, in its own words for each reason: the setting is not Y, or the
outbox cannot be used. Pass the answer on to New and Background.
*/
func Prepare(ctx context.Context, pool *pgxpool.Pool, notify bool) (bool, error) {
	if err := platform.Migrate(ctx, pool, migrations.FS); err != nil {
		return false, err
	}
	if !notify {
		slog.InfoContext(ctx, "[app] YUUNNMY_NOTIFY_ENABLED 가 Y가 아니라 알림을 보내지 않는다")
	} else if err := reviews.CheckNotifyOutbox(ctx, pool); err != nil {
		slog.ErrorContext(ctx, "[app] yu_notify_outbox 를 쓸 수 없어 알림을 끄고 뜬다. 초안은 그대로 만들어진다", "err", err)
		notify = false
	}
	for _, c := range []struct {
		what  string
		close func(context.Context) (int64, error)
	}{
		{"수집 실행", admin.NewRepository(pool).FailInterrupted},
		{"스타일 가이드 생성", styleguide.NewRepository(pool).FailInterrupted},
		{"리뷰 초안 생성", reviews.NewRepository(pool).Notifying(notify).FailInterrupted},
		{"Claude 호출", llm.NewRepository(pool).FailInterrupted},
	} {
		n, err := c.close(ctx)
		if err != nil {
			return false, err
		}
		if n > 0 {
			slog.WarnContext(ctx, "[app] 중단된 작업을 FAILED로 닫음", "what", c.what, "count", n)
		}
	}
	return notify, nil
}

// Service is the assembled HTTP handler and the background work it starts.
type Service struct {
	Handler    http.Handler
	Review     *admin.Service
	StyleGuide *styleguide.Service
	Reviews    *reviews.Service
	LLM        *llm.Client
	Cleanup    *cleanup.Service
}

// Wait blocks until every background job (collection, style guide, draft) has ended.
func (s Service) Wait() {
	s.Review.Wait()
	s.StyleGuide.Wait()
	s.Reviews.Wait()
}

/*
Background starts the notification relay, which moves yu_notify_outbox rows to the Redis stream
until ctx ends. It does nothing and says nothing when notifications are off (Prepare said why),
and only warns when they are on but Redis is not configured: the rows then wait in the outbox. It
reports whether the relay started.
*/
func Background(ctx context.Context, pool *pgxpool.Pool, cfg platform.Config) bool {
	n := cfg.Notify
	if !n.Enabled {
		return false
	}
	if n.RedisHost == "" {
		slog.WarnContext(ctx, "[app] REDIS_HOST 가 비어 있어 알림 발행(Relay)을 돌리지 않는다. 알림은 yu_notify_outbox 에 쌓인다")
		return false
	}
	rdb := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(n.RedisHost, n.RedisPort), Password: n.RedisPassword})
	go func() {
		defer func() { _ = rdb.Close() }()
		notifyevent.Relay(ctx, pool, rdb, reviews.NotifyOutbox, n.RelayEvery)
	}()
	return true
}

/*
ConsumeWithdrawals starts reading the user-withdrawn stream (consumer group "yuunnmy") until ctx
ends: each withdrawn user's yuunnmy data is removed by Cleanup.RemoveUser. It does not depend on
the notification setting. Without REDIS_HOST it only warns and nothing is read; the events stay in
the stream for the day Redis is configured. It reports whether the consumer started.
*/
func (s Service) ConsumeWithdrawals(ctx context.Context, cfg platform.Config) bool {
	n := cfg.Notify
	if n.RedisHost == "" {
		slog.WarnContext(ctx, "[app] REDIS_HOST 가 비어 있어 탈퇴 이벤트를 읽지 않는다. 탈퇴한 사용자의 데이터가 지워지지 않는다")
		return false
	}
	rdb := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(n.RedisHost, n.RedisPort), Password: n.RedisPassword})
	go func() {
		defer func() { _ = rdb.Close() }()
		withdrawal.Consume(ctx, rdb, withdrawalGroup, withdrawalConsumer, cfg.WithdrawalEvery, s.Cleanup.RemoveUser)
	}()
	return true
}

// New builds the router. ctx is the server's lifetime: background collection stops with it.
func New(ctx context.Context, pool *pgxpool.Pool, cfg platform.Config) Service {
	repo := admin.NewRepository(pool)
	collector := collect.New(cfg.NaverBaseURL, cfg.NaverBlogID, repo,
		collect.Pacing{Request: cfg.RequestDelay, Jitter: cfg.RequestJitter, Page: cfg.PageDelay})
	review := admin.NewService(ctx, repo, collector, cfg.NaverBlogID)
	claude := llm.New(cfg.LLM, llm.NewRepository(pool))
	guides := styleguide.NewService(ctx, styleguide.NewRepository(pool), claude)
	files := objectstore.New(cfg.Storage)
	owner := reviews.NewService(ctx, reviews.NewRepository(pool).Notifying(cfg.Notify.Enabled), files, thumb.New(thumb.NewHeifConvert("")), claude, BasePath+"/review",
		reviews.DraftSettings{MinChars: cfg.DraftMinChars, WriterMaxTokens: cfg.WriterMaxTokens, EditorMaxTokens: cfg.EditorMaxTokens,
			PhotoAnalysisModel: cfg.PhotoAnalysisModel},
		styleguide.RenderPost)
	guard, err := membership.New(pool, Tables, membership.Authenticated, 30*time.Second)
	if err != nil {
		/* Only a typo in Tables gets here, never a runtime condition. */
		panic(err)
	}
	gate := access.NewHandler(access.NewService(access.NewRepository(pool), guard))

	r := chi.NewRouter()
	r.Use(middleware.Recoverer, trace.Middleware)
	r.Get("/health", health.Handler)
	r.Group(func(r chi.Router) {
		r.Use(authheader.Optional, guard.Middleware)
		r.Route(BasePath, func(r chi.Router) {
			r.Route("/review", func(r chi.Router) {
				admin.NewHandler(review).Routes(r)
				styleguide.NewHandler(guides).Routes(r)
				reviews.NewHandler(owner, guard).Routes(r)
				concepts.NewHandler(concepts.NewService(concepts.NewRepository(pool)), guard).Routes(r)
				sponsortemplates.NewHandler(sponsortemplates.NewService(sponsortemplates.NewRepository(pool)), guard).Routes(r)
				places.NewHandler(places.New(places.Config(cfg.NaverSearch)), guard).Routes(r)
				desktop.NewHandler(desktop.NewService(desktop.NewRepository(pool), files, BasePath+"/review"), guard).Routes(r)
			})
			r.Route("/llm", llm.NewHandler(claude).Routes)
			r.Route("/access", gate.Routes)
		})
		/* Joining by hand needs an approved request; approval joins the user itself. */
		r.Group(func(r chi.Router) {
			r.Use(gate.JoinGate(BasePath + "/membership/join"))
			guard.Routes(r, BasePath+"/membership", BasePath+"/admin")
		})
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, response.ErrNotFound) })
	return Service{Handler: r, Review: review, StyleGuide: guides, Reviews: owner, LLM: claude, Cleanup: cleanup.NewService(pool, files)}
}
