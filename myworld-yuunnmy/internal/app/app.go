// Package app assembles the service: migrate, build the router. main only adds the HTTP server
// around it, so tests can build the exact same handler.
//
// yuunnmy gathers features for one person, the blog owner. Each feature lives in
// internal/<feature>/ and mounts under BasePath/<feature>; the blog review is the first.
package app

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/health"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/admin"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/collect"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

// BasePath is where the gateway will route yuunnmy traffic.
const BasePath = "/api/v1/yuunnmy"

// Prepare migrates the database and closes collection runs a stopped process left RUNNING.
func Prepare(ctx context.Context, pool *pgxpool.Pool) error {
	if err := platform.Migrate(ctx, pool, migrations.FS); err != nil {
		return err
	}
	n, err := admin.NewRepository(pool).FailInterrupted(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		slog.WarnContext(ctx, "[app] 중단된 수집 실행을 FAILED로 닫음", "count", n)
	}
	return nil
}

// Service is the assembled HTTP handler and the background work it starts.
type Service struct {
	Handler http.Handler
	Review  *admin.Service
}

// New builds the router. ctx is the server's lifetime: background collection stops with it.
func New(ctx context.Context, pool *pgxpool.Pool, cfg platform.Config) Service {
	repo := admin.NewRepository(pool)
	collector := collect.New(cfg.NaverBaseURL, cfg.NaverBlogID, repo,
		collect.Pacing{Request: cfg.RequestDelay, Jitter: cfg.RequestJitter, Page: cfg.PageDelay})
	review := admin.NewService(ctx, repo, collector, cfg.NaverBlogID)

	r := chi.NewRouter()
	r.Use(middleware.Recoverer, trace.Middleware, authheader.Optional)
	r.Get("/health", health.Handler)
	r.Route(BasePath, func(r chi.Router) {
		r.Route("/review", admin.NewHandler(review).Routes)
	})
	return Service{Handler: r, Review: review}
}
