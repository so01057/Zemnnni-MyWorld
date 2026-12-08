// Package app assembles the service: migrate, sync posts, build the router. main only adds
// the HTTP server around it, so tests can build the exact same handler.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/health"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/comment"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/content"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/postsync"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/setting"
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

// Router serves /health, the public read API, comments and the admin settings.
func Router(pool *pgxpool.Pool, cfg platform.Config) http.Handler {
	svc := post.NewService(post.NewRepository(pool), BasePath)
	settings := setting.NewService(setting.NewRepository(pool))
	comments := comment.NewService(comment.NewRepository(pool), settings, ipHashSecret(cfg))
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, trace.Middleware, authheader.Optional)
	r.Get("/health", health.Handler)
	r.Route(BasePath, func(r chi.Router) {
		post.NewHandler(svc, cfg.PostsDir).Routes(r)
		comment.NewHandler(comments).Routes(r)
		setting.NewHandler(settings).Routes(r)
	})
	return r
}

// Background starts the jobs that run beside the server until ctx ends: the user-withdrawn
// consumer and the daily IP hash cleanup.
func Background(ctx context.Context, pool *pgxpool.Pool, cfg platform.Config) {
	comments := comment.NewService(comment.NewRepository(pool), setting.NewService(setting.NewRepository(pool)), "")
	rdb := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(cfg.RedisHost, cfg.RedisPort), Password: cfg.RedisPassword})
	go func() {
		<-ctx.Done()
		_ = rdb.Close()
	}()
	go comment.ConsumeWithdrawals(ctx, rdb, comments, 30*time.Second)
	go comment.ForgetOldIPsDaily(ctx, comments)
}

// ipHashSecret is IP_HASH_SECRET, or a random value when it is unset. A random value still
// hides addresses; it only resets rate limits when the process restarts.
func ipHashSecret(cfg platform.Config) string {
	if cfg.IPHashSecret != "" {
		return cfg.IPHashSecret
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	slog.Warn("[app] IP_HASH_SECRET 이 없어 임시 값을 쓴다. 재시작하면 댓글 속도 제한이 초기화된다")
	return hex.EncodeToString(b)
}
