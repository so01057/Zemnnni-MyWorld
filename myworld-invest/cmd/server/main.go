// Command server runs myworld-invest: it migrates the database, then serves broker keys, the
// dashboard (also as SSE), orders, stock search/chart/detail, notifications and the membership
// API, and runs the stock sync, the morning brief and the withdrawn-user cleanup.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/app"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/platform"
)

func main() {
	slog.SetDefault(slog.New(trace.LogHandler{Handler: slog.NewJSONHandler(os.Stdout, nil)}))
	if err := run(); err != nil {
		slog.Error("[main] stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := platform.Load()
	if err := cfg.Check(); err != nil {
		return err
	}
	cipher, err := crypto.New(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	pool, err := pgdb.OpenPool(ctx, cfg.DBURL, cfg.DBUser, cfg.DBPassword)
	if err != nil {
		return err
	}
	defer pool.Close()
	paths, err := app.Prepare(ctx, pool)
	if err != nil {
		return err
	}
	guard, err := app.Guard(pool)
	if err != nil {
		return err
	}
	services := app.Build(pool, cfg, cipher, paths)
	app.Background(ctx, pool, cfg, services)

	srv := &http.Server{Addr: ":" + cfg.Port, Handler: app.Router(ctx, guard, services), ReadHeaderTimeout: 10 * time.Second}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("[main] listening", "port", cfg.Port)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}
