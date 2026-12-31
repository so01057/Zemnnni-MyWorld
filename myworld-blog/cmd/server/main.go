// Command server runs myworld-blog: it migrates the database and serves the public read API
// and the admin API under /api/v1/blog.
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

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/app"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/platform"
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

	app.Background(ctx, pool, cfg)

	ln, err := platform.Listen(ctx, ":"+cfg.Port)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: platform.LimitBody(app.Router(pool, cfg)), ReadHeaderTimeout: 10 * time.Second}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("[main] listening", "port", cfg.Port)
		errCh <- srv.Serve(ln)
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
