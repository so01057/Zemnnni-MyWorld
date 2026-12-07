// Package app assembles the service: migrate, sync posts, build the router. main only adds
// the HTTP server around it, so tests can build the exact same handler.
package app

import (
	"context"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/health"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/content"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/postsync"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/migrations"
)

// BasePath is where the gateway routes blog traffic.
const BasePath = "/api/v1/blog"

// Prepare migrates the database and syncs the posts on disk into it.
func Prepare(ctx context.Context, pool *pgxpool.Pool, cfg platform.Config) (postsync.Result, error) {
	if err := platform.Migrate(ctx, pool, migrations.FS); err != nil {
		return postsync.Result{}, err
	}
	blogCfg, err := content.LoadConfig(cfg.ConfigFile)
	if err != nil {
		return postsync.Result{}, err
	}
	posts, err := content.LoadPosts(os.DirFS(cfg.PostsDir))
	if err != nil {
		return postsync.Result{}, err
	}
	return postsync.Run(ctx, pool, blogCfg, posts)
}

// Router serves /health and the public read API.
func Router(pool *pgxpool.Pool, cfg platform.Config) http.Handler {
	svc := post.NewService(post.NewRepository(pool), BasePath)
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, trace.Middleware, authheader.Optional)
	r.Get("/health", health.Handler)
	r.Route(BasePath, post.NewHandler(svc, cfg.PostsDir).Routes)
	return r
}
