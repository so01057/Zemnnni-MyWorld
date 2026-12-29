// Package app assembles the service: migrate, build the router, start the background work.
// main only adds the HTTP server around it, so tests can build the same handler.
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

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/authclient"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/cleanup"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/comment"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/dayphoto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/event"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/extract"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/gifticon"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/holiday"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/notification"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/period"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/periodshare"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/push"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/reminder"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/setting"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/migrations"
)

// VersionTable is where goose records the plan migrations.
const VersionTable = "pl_goose_db_version"

// Tables are the plan membership tables.
var Tables = membership.Tables{Member: "pl_service_member", Policy: "pl_access_policy", Grade: "pl_grade_master"}

// Withdrawal consumer group and name. The Java service read with the same group and consumer,
// so messages it took but never acknowledged are picked up here.
const (
	withdrawalGroup    = "plan"
	withdrawalConsumer = "main"
)

// Prepare brings the schema up to date. A database the Java service managed with Flyway is
// first handed over to goose.
func Prepare(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pgdb.AdoptFlyway(ctx, pool, VersionTable, migrations.LastFlyway); err != nil {
		return err
	}
	return pgdb.Migrate(ctx, pool, migrations.FS, VersionTable)
}

// Guard builds the access policy guard. Paths no policy matches need a signed-in user.
func Guard(pool *pgxpool.Pool) (*membership.Guard, error) {
	return membership.New(pool, Tables, membership.Authenticated, 30*time.Second)
}

// Services are the parts the router and the background work share.
type Services struct {
	Push         *push.Service
	Notification *notification.Service
	Calendar     *calendar.Service
	Event        *event.Service
	Holidays     *holiday.Repository
	Cleanup      *cleanup.Service
	DayPhoto     *dayphoto.Service
	Gifticon     *gifticon.Service
	Extract      *extract.Service
	cfg          platform.Config
	pool         *pgxpool.Pool
}

// Build wires the services.
func Build(pool *pgxpool.Pool, cfg platform.Config) *Services {
	auth := authclient.New(cfg.AuthServiceURL)
	pushes := push.NewService(pool, cfg.VapidPublicKey, cfg.VapidPrivateKey, cfg.VapidSubject, cfg.WebPushExtraOrigins)
	notes := notification.NewService(pool, pushes)
	holidays := holiday.NewRepository(pool)
	store := objectstore.New(cfg)
	photos := dayphoto.NewService(pool, store)
	gifticons := gifticon.NewService(pool, store, auth)
	files := calendar.AllFiles{photos, gifticons}
	events := event.NewService(pool, notes)
	extracts := extract.NewService(pool, store, events, extract.Settings{UserIDs: cfg.ExtractUserIDs, APIKey: cfg.AnthropicAPIKey,
		BaseURL: cfg.AnthropicBaseURL, Model: cfg.ExtractModel, STTURL: cfg.STTURL, DailyLimit: cfg.ExtractDailyLimit})
	return &Services{
		Push:         pushes,
		Notification: notes,
		Calendar:     calendar.NewService(pool, auth, files),
		Event:        events,
		Holidays:     holidays,
		Cleanup:      cleanup.NewService(pool, files, extracts),
		DayPhoto:     photos,
		Gifticon:     gifticons,
		Extract:      extracts,
		cfg:          cfg,
		pool:         pool,
	}
}

// Router serves /health and the plan APIs behind the access policies.
func Router(s *Services, guard *membership.Guard) http.Handler {
	pool := s.pool
	auth := authclient.New(s.cfg.AuthServiceURL)
	uploads := dayphoto.NewUploads()
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, trace.Middleware)
	r.Get("/health", health.Handler)
	r.Group(func(r chi.Router) {
		r.Use(authheader.Optional, guard.Middleware)
		calendar.NewHandler(s.Calendar).Routes(r, dayphoto.NewHandler(s.DayPhoto, uploads).Mount, gifticon.NewHandler(s.Gifticon, uploads).Mount)
		event.NewHandler(s.Event, s.Calendar).Routes(r, comment.NewService(pool, s.Event).Mount)
		extract.NewHandler(s.Extract, uploads).Routes(r)
		holiday.NewHandler(s.Holidays).Routes(r)
		notification.NewHandler(s.Notification).Routes(r)
		period.NewHandler(period.NewService(pool, auth)).Routes(r, periodshare.NewHandler(periodshare.NewService(pool, auth)).Mount)
		push.NewHandler(s.Push).Routes(r)
		setting.NewHandler(setting.NewService(pool)).Routes(r)
		guard.Routes(r, "/api/v1/plan/membership", "/api/v1/plan/admin")
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, response.ErrNotFound) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, errMethod) })
	return r
}

var errMethod = &response.Error{Status: http.StatusMethodNotAllowed, Code: "COMMON405", Detail: "지원하지 않는 요청 방식입니다."}

// Background starts the user-withdrawn consumer, the reminder schedulers, the holiday sync and the
// clean-up of event extractions.
// They run until ctx ends.
func Background(ctx context.Context, s *Services) {
	cfg := s.cfg
	rdb := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(cfg.RedisHost, cfg.RedisPort), Password: cfg.RedisPassword})
	go func() {
		<-ctx.Done()
		_ = rdb.Close()
	}()
	go withdrawal.Consume(ctx, rdb, withdrawalGroup, withdrawalConsumer, cfg.WithdrawalEvery, s.Cleanup.RemoveUser)
	go reminder.New(s.Notification.Reminders(), nil).Run(ctx)
	go s.Extract.Run(ctx)
	go holiday.NewSyncer(s.Holidays, holiday.NewClient(cfg.DataGoKrBaseURL, cfg.DataGoKrKey), s.Event).Run(ctx)
}
