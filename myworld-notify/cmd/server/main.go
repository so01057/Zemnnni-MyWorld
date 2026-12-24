// Command server runs myworld-notify: it migrates the database, receives notification events
// from Redis and serves each user's inbox under /api/v1/notify.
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

	"github.com/so01057/Zemnnni-MyWorld/go-common/trace"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/app"
	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/platform"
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

	cfg := platform.LoadConfig()
	pool, err := platform.OpenPool(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := app.Prepare(ctx, pool); err != nil {
		return err
	}
	rdb := platform.OpenRedis(cfg)
	defer func() { _ = rdb.Close() }()

	svc := app.New(pool, rdb, cfg)
	background := app.Background(ctx, svc, rdb, cfg)
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: svc.Handler, ReadHeaderTimeout: 10 * time.Second}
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
		err := srv.Shutdown(shutdownCtx)
		/* The readers stop with ctx; waiting lets a notification being stored finish before the pool closes. */
		background.Wait()
		return err
	}
	return nil
}
