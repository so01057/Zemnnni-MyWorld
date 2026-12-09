// Package app assembles the service: migrate, seed, build the router, start the background
// work. main only adds the HTTP server around it, so tests can build the same handler.
package app

import (
	"context"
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
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"
	"github.com/so01057/Zemnnni-MyWorld/go-common/withdrawal"

	"github.com/so01057/Zemnnni-MyWorld/myworld-portfolio/internal/code"
	"github.com/so01057/Zemnnni-MyWorld/myworld-portfolio/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-portfolio/internal/portfolio"
	"github.com/so01057/Zemnnni-MyWorld/myworld-portfolio/internal/techstack"
	"github.com/so01057/Zemnnni-MyWorld/myworld-portfolio/migrations"
)

// VersionTable is where goose records the portfolio migrations.
const VersionTable = "pf_goose_db_version"

// Tables are the portfolio membership tables.
var Tables = membership.Tables{Member: "pf_service_member", Policy: "pf_access_policy", Grade: "pf_grade_master"}

// Withdrawal consumer group and name. The Java service read with the same group and consumer,
// so messages it took but never acknowledged are picked up here.
const (
	withdrawalGroup    = "portfolio"
	withdrawalConsumer = "main"
)

// Prepare brings the schema up to date and seeds the tech stacks. A database the Java service
// managed with Flyway is first handed over to goose.
func Prepare(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pgdb.AdoptFlyway(ctx, pool, VersionTable, migrations.LastFlyway); err != nil {
		return err
	}
	if err := pgdb.Migrate(ctx, pool, migrations.FS, VersionTable); err != nil {
		return err
	}
	_, err := techstack.NewRepository(pool).SeedIfEmpty(ctx)
	return err
}

// Guard builds the access policy guard. Paths no policy matches need a signed-in user.
func Guard(pool *pgxpool.Pool) (*membership.Guard, error) {
	return membership.New(pool, Tables, membership.Authenticated, 30*time.Second)
}

// Router serves /health and the portfolio APIs behind the access policies.
func Router(pool *pgxpool.Pool, guard *membership.Guard) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, trace.Middleware)
	r.Get("/health", health.Handler)
	r.Group(func(r chi.Router) {
		r.Use(authheader.Optional, guard.Middleware)
		portfolio.NewHandler(portfolio.NewService(portfolio.NewRepository(pool))).Routes(r)
		code.NewHandler(code.NewService(code.NewRepository(pool))).Routes(r)
		techstack.NewHandler(techstack.NewService(techstack.NewRepository(pool))).Routes(r)
		guard.Routes(r, "/api/v1/membership", "/api/v1/portfolio/admin")
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, response.ErrNotFound) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, errMethod) })
	return r
}

var errMethod = &response.Error{Status: http.StatusMethodNotAllowed, Code: "COMMON405", Detail: "지원하지 않는 요청 방식입니다."}

// Background starts the user-withdrawn consumer. It runs until ctx ends.
func Background(ctx context.Context, pool *pgxpool.Pool, cfg platform.Config) {
	rdb := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(cfg.RedisHost, cfg.RedisPort), Password: cfg.RedisPassword})
	go func() {
		<-ctx.Done()
		_ = rdb.Close()
	}()
	svc := portfolio.NewService(portfolio.NewRepository(pool))
	go withdrawal.Consume(ctx, rdb, withdrawalGroup, withdrawalConsumer, cfg.WithdrawalEvery, svc.RemoveUser)
}
