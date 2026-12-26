package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/admin"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/styleguide"
)

/*
aliveLock names the PostgreSQL session advisory lock a running server holds. The database frees it
when the session ends, so it is free exactly when no server is alive: the last one gave it back
when it ended, or died and its connection with it.
*/
const aliveLock = "yu_server_alive"

/* handoverPacing is how often the lock is tried and its session checked, and how long one try may take. */
type handoverPacing struct {
	try, check, timeout time.Duration
}

var defaultPacing = handoverPacing{try: time.Second, check: 10 * time.Second, timeout: 5 * time.Second}

/*
TakeOver holds aliveLock for as long as this server lives and, the first time it gets it, closes
the work an earlier server left RUNNING (CloseInterrupted). Call it right before serving: requests
are answered meanwhile, and what counts as left over is what started before this call, so work this
server starts is never closed. During a rolling deploy the server before holds the lock until it
ends, so a draft it finishes before it is told to stop ends as it should instead of being closed
under it (T-128). A draft still being written when the stop signal comes is cancelled and fails.

A session that breaks is opened again and the lock taken again. release gives the lock back; call
it last, when this server's own background work has ended. The database frees the lock a moment
after release returns when it cut off a query on the lock's session.
*/
func TakeOver(pool *pgxpool.Pool, notify bool) (release func()) {
	return takeOver(pool, notify, defaultPacing)
}

func takeOver(pool *pgxpool.Pool, notify bool, pace handoverPacing) (release func()) {
	started := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		closed := false
		for ctx.Err() == nil {
			err := holdAlive(ctx, pool.Config().ConnConfig, pace, func() error {
				if closed {
					return nil
				}
				if err := CloseInterrupted(ctx, pool, notify, started); err != nil {
					return err
				}
				closed = true
				return nil
			})
			if ctx.Err() == nil {
				slog.WarnContext(ctx, "[app] 서버 잠금 연결이 끊겨 다시 잡는다", "err", err)
				pause(ctx, pace.try)
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

/*
holdAlive opens a session of its own, waits for aliveLock, calls held once it has it, and keeps the
session until ctx ends or something fails. It is no pool connection: it would take one away from the
requests for good. The lock is tried again and again instead of waited for in the database, so a
session that died while waiting is noticed too.
*/
func holdAlive(ctx context.Context, cfg *pgx.ConnConfig, pace handoverPacing, held func() error) error {
	conn, err := within(ctx, pace.timeout, func(ctx context.Context) (*pgx.Conn, error) { return pgx.ConnectConfig(ctx, cfg) })
	if err != nil {
		return err
	}
	defer func() {
		_, _ = within(context.Background(), pace.timeout, func(ctx context.Context) (struct{}, error) { return struct{}{}, conn.Close(ctx) })
	}()
	for waiting := false; ; waiting = true {
		got, err := within(ctx, pace.timeout, func(ctx context.Context) (got bool, err error) {
			err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, aliveLock).Scan(&got)
			return got, err
		})
		if err != nil {
			return err
		}
		if got {
			break
		}
		if !waiting {
			slog.InfoContext(ctx, "[app] 앞 서버가 아직 일하고 있어 끊긴 작업 닫기를 미룬다")
		}
		if pause(ctx, pace.try); ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if err := held(); err != nil {
		return err
	}
	for {
		if pause(ctx, pace.check); ctx.Err() != nil {
			return ctx.Err()
		}
		if _, err := within(ctx, pace.timeout, func(ctx context.Context) (struct{}, error) { return struct{}{}, conn.Ping(ctx) }); err != nil {
			return err
		}
	}
}

/* within calls f with a context that ends after d. */
func within[T any](ctx context.Context, d time.Duration, f func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	return f(ctx)
}

/* pause waits d or until ctx ends. */
func pause(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

/*
CloseInterrupted closes the collection runs, style guide runs, draft generations and Claude calls
that started before the given time and are still RUNNING. Only call it when the server that started
them is gone (TakeOver). With notify, the owners of the interrupted drafts are told they failed.
*/
func CloseInterrupted(ctx context.Context, pool *pgxpool.Pool, notify bool, before time.Time) error {
	for _, c := range []struct {
		what  string
		close func(context.Context, time.Time) (int64, error)
	}{
		{"수집 실행", admin.NewRepository(pool).FailInterrupted},
		{"스타일 가이드 생성", styleguide.NewRepository(pool).FailInterrupted},
		{"리뷰 초안 생성", reviews.NewRepository(pool).Notifying(notify).FailInterrupted},
		{"Claude 호출", llm.NewRepository(pool).FailInterrupted},
	} {
		n, err := c.close(ctx, before)
		if err != nil {
			return err
		}
		if n > 0 {
			slog.WarnContext(ctx, "[app] 중단된 작업을 FAILED로 닫음", "what", c.what, "count", n)
		}
	}
	return nil
}
