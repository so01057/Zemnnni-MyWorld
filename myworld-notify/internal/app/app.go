// Package app assembles the service: migrate, build the router, start the background readers.
// main only adds the HTTP server around it, so tests can build the exact same service.
//
// notify is the notification service. Each feature lives in internal/<feature>/ with tables
// nt_<feature>_*: inbox (received notifications) is the first, chat (nt_chat_) will sit beside it.
package app

import (
	"context"
	"net/http"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/health"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"
	"github.com/so01057/Zemnnni-MyWorld/go-common/withdrawal"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/inbox"
	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/migrations"
)

// BasePath is where the gateway will route notify traffic.
const BasePath = "/api/v1/notify"

/* The consumer group this service reads the user-withdrawn stream with. */
const (
	withdrawalGroup    = "myworld-notify"
	withdrawalConsumer = "main"
)

// Prepare migrates the database.
func Prepare(ctx context.Context, pool *pgxpool.Pool) error {
	return platform.Migrate(ctx, pool, migrations.FS)
}

// Service is the assembled HTTP handler and the features behind it.
type Service struct {
	Handler http.Handler
	Inbox   *inbox.Service
}

// New builds the router.
func New(pool *pgxpool.Pool) Service {
	box := inbox.NewService(inbox.NewRepository(pool))
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, trace.Middleware)
	r.Get("/health", health.Handler)
	r.Group(func(r chi.Router) {
		r.Use(authheader.Optional)
		r.Route(BasePath, inbox.NewHandler(box).Routes)
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, response.ErrNotFound) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, errMethod) })
	return Service{Handler: r, Inbox: box}
}

var errMethod = &response.Error{Status: http.StatusMethodNotAllowed, Code: "COMMON405", Detail: "지원하지 않는 요청 방식입니다."}

// Background starts the notification consumer, the user-withdrawn consumer and the daily
// retention sweep. They run until ctx ends; the returned WaitGroup is done when all have stopped.
func Background(ctx context.Context, s Service, rdb *redis.Client, cfg platform.Config) *sync.WaitGroup {
	var wg sync.WaitGroup
	wg.Go(func() { inbox.NewConsumer(rdb, s.Inbox, cfg.ConsumeEvery).Run(ctx) })
	wg.Go(func() {
		withdrawal.Consume(ctx, rdb, withdrawalGroup, withdrawalConsumer, cfg.WithdrawalEvery, s.Inbox.RemoveUser)
	})
	wg.Go(func() { s.Inbox.RunRetention(ctx, cfg.RetentionDays) })
	return &wg
}
