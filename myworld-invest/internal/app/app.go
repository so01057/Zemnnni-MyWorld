// Package app assembles the invest service: migrate and seed, build the router, start the
// background work. main only adds the HTTP server around it, so tests can build the same handler.
package app

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/health"
	"github.com/so01057/Zemnnni-MyWorld/go-common/membership"
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"
	"github.com/so01057/Zemnnni-MyWorld/go-common/withdrawal"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dashboard"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dividend"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/holding"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/market"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/notification"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/order"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/quote"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/migrations"
)

// VersionTable is where goose records the invest migrations.
const VersionTable = "inv_goose_db_version"

// Tables are the invest membership tables.
var Tables = membership.Tables{Member: "inv_service_member", Policy: "inv_access_policy", Grade: "inv_grade_master"}

// Withdrawal consumer group and name, the same the Java service read with.
const (
	withdrawalGroup    = "invest"
	withdrawalConsumer = "main"
)

// Prepare brings the schema up to date (a Flyway-managed database is handed over to goose
// first), drops the old one-key-per-broker constraint (SchemaUpgradeRunner) and seeds the
// broker API paths. It returns the loaded path cache.
func Prepare(ctx context.Context, pool *pgxpool.Pool) (*broker.Paths, error) {
	if _, err := pgdb.AdoptFlyway(ctx, pool, VersionTable, migrations.LastFlyway); err != nil {
		return nil, err
	}
	if err := pgdb.Migrate(ctx, pool, migrations.FS, VersionTable); err != nil {
		return nil, err
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE inv_user_broker_key DROP CONSTRAINT IF EXISTS uq_inv_user_broker_key_user_broker`); err != nil {
		return nil, err
	}
	repo := broker.NewRepository(pool)
	if err := repo.SeedConfigs(ctx, httpx.Now()); err != nil {
		return nil, err
	}
	configs, err := repo.ActiveConfigs(ctx)
	if err != nil {
		return nil, err
	}
	paths := &broker.Paths{}
	paths.Load(configs)
	return paths, nil
}

// Guard builds the access policy guard. Paths no policy matches need a signed-in user.
func Guard(pool *pgxpool.Pool) (*membership.Guard, error) {
	return membership.New(pool, Tables, membership.Authenticated, 30*time.Second)
}

// Services is every service of the invest API, built once and shared by the router and the
// background jobs.
type Services struct {
	Keys      *broker.KeyService
	Clients   *broker.Clients
	Dashboard *dashboard.Service
	Holdings  *holding.Service
	Dividends *dividend.Service
	Quotes    *quote.Hub
	Orders    *order.Service
	Syncer    *stock.Syncer
	Chart     *stock.ChartService
	Detail    *stock.DetailService
	Settings  *notification.SettingService
	Connect   *notification.ConnectService
	Scheduler *notification.Scheduler
	// Prices is the prices each user's own Toss key gave.
	Prices     *market.Prices
	Indicators *market.Indicators
	cfg        platform.Config
}

// KeysChanged drops what is kept for a user from their broker keys, after a key was registered,
// changed or deleted, or the user left.
func (s *Services) KeysChanged(userID string) {
	s.Prices.Forget(userID)
	s.Dashboard.KeysChanged(userID)
}

// Build wires the services. The cipher must come from a non-blank key.
func Build(pool *pgxpool.Pool, cfg platform.Config, cipher *crypto.Cipher, paths *broker.Paths) *Services {
	u := cfg.URLs
	toss := broker.NewTossClient(u.Toss, paths)
	clients := broker.NewClients(toss, broker.NewKISClient(u.KIS), broker.NewKiwoomClient(u.Kiwoom))
	keyRepo := broker.NewRepository(pool)
	keys := broker.NewKeyService(keyRepo, cipher, clients)
	dash := dashboard.NewService(keys, clients)
	stocks := stock.NewRepository(pool)
	detail := stock.NewDetailService(stocks, u.Naver, u.Yahoo)
	prices := market.NewPrices(keys, toss)
	calendar := market.NewCalendar(toss)
	detail.WithLive(stock.Live{Keys: keys, Prices: prices, Warnings: toss, Sessions: calendar})
	holdings := holding.NewService(holding.NewRepository(pool), stocks, detail).WithLive(prices)
	dash.WithManual(holdings)
	dash.WithMarket(calendar, prices, stock.NewKeylessRate(u.Yahoo))
	dash.WithNames(stockNames{masters: stocks})
	dash.WithDividends(detail.Dividends())
	notes := notification.NewRepository(pool)
	settings := notification.NewSettingService(notes)
	kakao := notification.NewKakaoClient(notes, cipher, u.KakaoAuth, u.KakaoAPI, cfg.Kakao.AppKey, cfg.Kakao.AppSecret)
	mail := notification.NewMailer(cfg.Mail.Host, cfg.Mail.Port, cfg.Mail.Username, cfg.Mail.Password, cfg.Mail.From)
	brief := notification.NewBriefBuilder(dash, detail)
	return &Services{
		Keys: keys, Clients: clients, Dashboard: dash,
		Holdings:  holdings,
		Dividends: dividend.NewService(dividend.NewRepository(pool), keys, toss),
		Quotes:    quote.NewHub(quote.NewTossFeed(toss, u.TossWS), quote.Options{Enabled: cfg.QuoteRealtime, OnQuote: noteQuote(prices)}),
		Orders:    order.NewService(keyRepo, clients, cipher, cfg.TradingEnabled),
		Syncer:    stock.NewSyncer(stocks, u.KIND, u.Nasdaq),
		Chart:     stock.NewChartService(stocks, keys, toss, u.Yahoo),
		Detail:    detail,
		Settings:  settings,
		Connect:   notification.NewConnectService(notes, settings, kakao, cipher, u.KakaoAuth, cfg.Kakao.AppKey, cfg.Kakao.RedirectURI),
		Scheduler: notification.NewScheduler(settings, notes, brief, mail, kakao),
		Prices:    prices, Indicators: market.NewIndicators(keys, toss),
		cfg: cfg,
	}
}

// noteQuote puts the realtime prices of a user's Toss connection with the ones asked with their
// key.
func noteQuote(prices *market.Prices) func(userID string, q quote.Quote) {
	return func(userID string, q quote.Quote) {
		prices.Note(userID, time.Now(), map[string]broker.MarketPrice{q.StockCode: {Price: q.CurrentPrice, Currency: q.Currency}})
	}
}

// Router serves /health and the Kakao OAuth callback to anyone, and the other invest APIs
// behind the access policies. The callback stays outside because the browser comes back from
// Kakao without a token; its state, stored for the user who asked for the auth URL, names the
// user. bg is the context background work started by a request (the manual stock sync) runs in.
func Router(bg context.Context, guard *membership.Guard, s *Services) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, trace.Middleware)
	Public(r, s)
	r.Group(func(r chi.Router) {
		r.Use(authheader.Optional, guard.Middleware)
		Mount(r, bg, s)
		guard.Routes(r, "/api/v1/invest/membership", "/api/v1/invest/admin")
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, response.ErrNotFound) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, errMethod) })
	return r
}

// Public adds the routes anyone may call, outside the access policies: /health and the Kakao
// OAuth callback.
func Public(r chi.Router, s *Services) {
	r.Get("/health", health.Handler)
	r.Get(notification.CallbackPath, s.notifications().KakaoCallback)
}

// Mount adds the invest API routes (everything but /health, the Kakao callback and the
// membership API).
func Mount(r chi.Router, bg context.Context, s *Services) {
	broker.NewHandler(s.Keys).Routes(r.With(afterWrite(func(userID string) {
		s.KeysChanged(userID)
		s.Dividends.KeysChanged(userID)
	})))
	dashboard.NewHandler(s.Dashboard, s.Quotes, bg.Done()).Routes(r)
	dashboard.NewTxHandler(s.Dashboard).Routes(r)
	dividend.NewHandler(s.Dividends).Routes(r)
	order.NewHandler(s.Orders).Routes(r)
	holding.NewHandler(s.Holdings).Routes(r.With(afterWrite(s.Dashboard.ManualChanged)))
	market.NewHandler(s.Indicators).Routes(r)
	stock.NewHandler(bg, s.Syncer, s.Chart, s.Detail).Routes(r)
	s.notifications().Routes(r)
}

// afterWrite calls changed with the user's id after a request that wrote something: any method
// but GET and HEAD, answered below 400. The key and hand-written holding routes use it to drop
// what the dashboard streams of that user share, so the next round shows what was saved.
func afterWrite(changed func(userID string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			if ww.Status() < http.StatusBadRequest {
				changed(authheader.From(r.Context()).ID)
			}
		})
	}
}

func (s *Services) notifications() *notification.Handler {
	return notification.NewHandler(s.Settings, s.Connect, s.Scheduler, s.cfg.Kakao.FrontendURL)
}

var errMethod = &response.Error{Status: http.StatusMethodNotAllowed, Code: "COMMON405", Detail: "지원하지 않는 요청 방식입니다."}

// Background starts the work that runs beside the API until ctx ends: the stock master fill
// at startup, the weekly stock sync, the per-minute morning brief, the daily collection of
// received dividends and the withdrawal consumer.
// When ctx ends it closes the realtime quote connections and ends the dividend lookups.
func Background(ctx context.Context, pool *pgxpool.Pool, cfg platform.Config, s *Services) {
	if cfg.StockSyncOnStart {
		go s.Syncer.InitOnStartup(ctx)
	}
	go weekly(ctx, time.Monday, 1, s.Syncer.SyncAll)
	go func() {
		<-ctx.Done()
		s.Quotes.Close()
		s.Detail.Dividends().Close()
	}()
	go s.Scheduler.Run(ctx)
	go s.Dividends.Run(ctx)

	rdb := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(cfg.RedisHost, cfg.RedisPort), Password: cfg.RedisPassword})
	go func() {
		<-ctx.Done()
		_ = rdb.Close()
	}()
	go withdrawal.Consume(ctx, rdb, withdrawalGroup, withdrawalConsumer, cfg.WithdrawalEvery, func(ctx context.Context, userID string) error {
		return Leave(ctx, pool, s, userID)
	})
}

// NextWeekly is the next time at weekday hour:00 UTC strictly after now (cron "0 0 h ? * DAY"
// on the UTC container).
func NextWeekly(now time.Time, day time.Weekday, hour int) time.Time {
	now = now.UTC()
	t := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, time.UTC)
	for !t.After(now) || t.Weekday() != day {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

func weekly(ctx context.Context, day time.Weekday, hour int, job func(context.Context)) {
	for {
		next := NextWeekly(time.Now(), day, hour)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
		job(ctx)
	}
}

// RemoveUser deletes the rows a withdrawn user left here (Leave also drops what the process
// cached for the user), in one transaction and in the Java
// order: watch stocks of the user's settings, settings, broker keys, the Kakao connection and
// the membership row, then the hand-written holdings (in use or not) and the received dividends.
// The dividends go after the broker keys: a collection stores only while it holds the key's row,
// so none can store after this. Running it twice gives the same result.
func RemoveUser(ctx context.Context, pool *pgxpool.Pool, userID string) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var counts [8]int64
		for i, sql := range []string{
			`DELETE FROM inv_watch_stock WHERE setting_id IN (SELECT id FROM inv_notification_setting WHERE user_id = $1)`,
			`DELETE FROM inv_notification_setting WHERE user_id = $1`,
			`DELETE FROM inv_user_broker_key WHERE user_id = $1`,
			`DELETE FROM inv_user_kakao_auth WHERE user_id = $1`,
			`DELETE FROM inv_service_member WHERE user_id = $1`,
			`DELETE FROM inv_manual_holding WHERE user_id = $1`,
			`DELETE FROM inv_dividend_receipt WHERE user_id = $1`,
			`DELETE FROM inv_dividend_sync WHERE user_id = $1`,
		} {
			tag, err := tx.Exec(ctx, sql, userID)
			if err != nil {
				return err
			}
			counts[i] = tag.RowsAffected()
		}
		slog.InfoContext(ctx, "[UserWithdrawalCleanupService] 탈퇴 회원 데이터 삭제", "userId", userID, "watchStocks", counts[0],
			"settings", counts[1], "brokerKeys", counts[2], "kakaoAuth", counts[3], "members", counts[4],
			"manualHoldings", counts[5], "dividends", counts[6])
		return nil
	})
}
