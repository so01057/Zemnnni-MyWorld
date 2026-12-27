// Command server runs myworld-yuunnmy: it migrates the database and serves the blog owner's
// features under /api/v1/yuunnmy. The blog review admin API is the first.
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

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/app"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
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
	cfg.Notify.Enabled, err = app.Prepare(ctx, pool, cfg.Notify.Enabled)
	if err != nil {
		pool.Close()
		return err
	}
	if cfg.NaverBlogID == "" {
		slog.Warn("[main] YUUNNMY_NAVER_BLOG_ID 가 비어 있어 블로그 리뷰 수집은 꺼져 있다")
	}

	svc := app.New(ctx, pool, cfg)
	app.Background(ctx, pool, cfg)
	svc.ConsumeWithdrawals(ctx, cfg)
	/* svc.Stop releases it last: until then the next server closes none of the drafts this one is finishing. */
	release := app.TakeOver(pool, cfg.Notify.Enabled)
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: svc.Handler, ReadHeaderTimeout: 10 * time.Second}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("[main] listening", "port", cfg.Port)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case err = <-errCh:
		stop()
	case <-ctx.Done():
	}
	/*
		stop is not called on the signal: kubelet may send it again while the drafts are finished, and
		the second one must not kill the process.
	*/
	stopErr := svc.Stop(srv, release, pool.Close)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return stopErr
}
