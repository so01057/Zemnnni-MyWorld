// Command server runs myworld-portfolio: it migrates the database, then serves portfolios,
// codes, tech stacks and the membership API, and removes withdrawn users' data.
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

	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"
	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"

	"github.com/so01057/Zemnnni-MyWorld/myworld-portfolio/internal/app"
	"github.com/so01057/Zemnnni-MyWorld/myworld-portfolio/internal/platform"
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
	pool, err := pgdb.OpenPool(ctx, cfg.DBURL, cfg.DBUser, cfg.DBPassword)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := app.Prepare(ctx, pool); err != nil {
		return err
	}
	guard, err := app.Guard(pool)
	if err != nil {
		return err
	}
	app.Background(ctx, pool, cfg)

	srv := &http.Server{Addr: ":" + cfg.Port, Handler: app.Router(pool, guard), ReadHeaderTimeout: 10 * time.Second}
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
