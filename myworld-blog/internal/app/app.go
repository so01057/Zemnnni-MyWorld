// Package app assembles the service: migrate, build the router. main only adds the HTTP server
// around it, so tests can build the exact same handler.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/comment"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/draftimport"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/postadmin"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/report"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/setting"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/migrations"
)

// BasePath is where the gateway routes blog traffic.
const BasePath = "/api/v1/blog"

// Prepare migrates the database. Posts, categories and series live there (bl_post, bl_category,
// bl_series) and the admin API writes them; the old file posts came in through migrations 00005
// and 00006.
func Prepare(ctx context.Context, pool *pgxpool.Pool) error {
	return platform.Migrate(ctx, pool, migrations.FS)
}

// Router serves /health, the public read API, comments, a user's own reports, and the
// admin settings and post API.
func Router(pool *pgxpool.Pool, cfg platform.Config) http.Handler {
	svc := post.NewService(post.NewRepository(pool), BasePath)
	settings := setting.NewService(setting.NewRepository(pool))
	comments := comment.NewService(comment.NewRepository(pool), settings, ipHashSecret(cfg))
	admin := postadmin.NewService(postadmin.NewRepository(pool), cfg.BlogWebURL)
	logReportSavers(cfg.ReportUserIDs)
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, trace.Middleware, authheader.Optional)
	r.Get("/health", health.Handler)
	r.Route(BasePath, func(r chi.Router) {
		post.NewHandler(svc).Routes(r)
		comment.NewHandler(comments).Routes(r)
		setting.NewHandler(settings).Routes(r)
		postadmin.NewHandler(admin).Routes(r)
		report.NewHandler(report.NewService(report.NewRepository(pool), time.Now), cfg.ReportUserIDs).Routes(r)
	})
	return r
}

// Background starts the jobs that run beside the server until ctx ends: the user-withdrawn
// consumer, the notification relay, the daily IP hash cleanup, and, when BLOG_DRAFT_REPO is
// set, the hourly import of merged PRs' blog drafts.
func Background(ctx context.Context, pool *pgxpool.Pool, cfg platform.Config) {
	comments := comment.NewService(comment.NewRepository(pool), setting.NewService(setting.NewRepository(pool)), "")
	reports := report.NewService(report.NewRepository(pool), time.Now)
	rdb := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(cfg.RedisHost, cfg.RedisPort), Password: cfg.RedisPassword})
	go func() {
		<-ctx.Done()
		_ = rdb.Close()
	}()
	go comment.ConsumeWithdrawals(ctx, rdb, removeUser(comments, reports), 30*time.Second)
	go notifyevent.Relay(ctx, pool, rdb, report.NotifyOutbox, 2*time.Second)
	go comment.ForgetOldIPsDaily(ctx, comments)
	startDraftImport(ctx, pool, cfg)
}

// removeUser deletes what a withdrawn user has in the blog. A failure leaves the event for the
// next round, and running it again changes nothing.
func removeUser(comments *comment.Service, reports *report.Service) func(context.Context, string) error {
	return func(ctx context.Context, userID string) error {
		c, err := comments.RemoveUser(ctx, userID)
		if err != nil {
			return err
		}
		n, err := reports.RemoveUser(ctx, userID)
		if err != nil {
			return err
		}
		slog.InfoContext(ctx, "[app] 탈퇴 회원 데이터 정리", "userId", userID, "comments", c, "reports", n)
		return nil
	}
}

// draftImportEvery is how often the draft import reads GitHub after its first run at startup.
const draftImportEvery = time.Hour

func startDraftImport(ctx context.Context, pool *pgxpool.Pool, cfg platform.Config) {
	if cfg.BlogDraftRepo == "" {
		slog.Info("[app] BLOG_DRAFT_REPO 가 없어 블로그 초안 가져오기를 끈다")
		return
	}
	if !draftimport.ValidRepo(cfg.BlogDraftRepo) {
		slog.Warn("[app] BLOG_DRAFT_REPO 가 owner/name 꼴이 아니라 블로그 초안 가져오기를 끈다", "repo", cfg.BlogDraftRepo)
		return
	}
	posts := postadmin.NewService(postadmin.NewRepository(pool), cfg.BlogWebURL)
	im := draftimport.New(cfg.BlogDraftRepo, draftimport.NewRepository(pool), posts, draftimport.Options{})
	go im.Run(ctx, draftImportEvery)
}

// logReportSavers says how many users may save reports, never who.
func logReportSavers(ids []string) {
	if len(ids) == 0 {
		slog.Warn("[app] REPORT_USER_IDS 가 비어 있어 아무도 작업 보고를 저장하지 못한다", "users", 0)
		return
	}
	slog.Info("[app] 작업 보고를 저장할 수 있는 계정", "users", len(ids))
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
