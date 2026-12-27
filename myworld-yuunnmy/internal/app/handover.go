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
aliveLock names the PostgreSQL session advisory lock every running server holds, shared. The
database frees it when the session ends, so a server that can also take it exclusively knows no
other server is alive: each gave it back when it ended, or died and its connection with it. A server
from before T-131 held it exclusively, which keeps the shared lock away until that server is gone.
*/
const aliveLock = "yu_server_alive"

/*
handoverPacing is how often the lock is tried and its session checked, and how long one try may
take. settle is how long no other server may be seen before the leftovers are closed: longer than a
live server whose session broke needs to notice (check, timeout) and take the lock again (try).
*/
type handoverPacing struct {
	try, check, timeout, settle time.Duration
}

var defaultPacing = handoverPacing{try: time.Second, check: 10 * time.Second, timeout: 5 * time.Second, settle: 20 * time.Second}

/*
TakeOver holds aliveLock for as long as this server lives and, once no other server is alive, closes
the work an earlier server left RUNNING (CloseInterrupted). Call it right before serving: requests
are answered meanwhile, and what counts as left over is what started before this call, so work this
server starts is never closed. During a rolling deploy the server before holds the lock until it
ends, up to DraftWait after its stop signal, so a draft it finishes meanwhile ends as it should
instead of being closed under it (T-128, T-131). With another deploy in that time three servers are
alive, and the newest waits for both others.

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
			err := holdAlive(ctx, pool.Config().ConnConfig, pace, func(conn *pgx.Conn) error {
				if closed {
					return nil
				}
				if err := aloneThen(ctx, conn, pace, func() error { return CloseInterrupted(ctx, pool, notify, started) }); err != nil {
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
holdAlive opens a session of its own, takes its share of aliveLock, calls held once it has it, and
keeps the session until ctx ends or something fails. It is no pool connection: it would take one away from the
requests for good. The lock is tried again and again instead of waited for in the database, so a
session that died while waiting is noticed too.
*/
func holdAlive(ctx context.Context, cfg *pgx.ConnConfig, pace handoverPacing, held func(*pgx.Conn) error) error {
	conn, err := within(ctx, pace.timeout, func(ctx context.Context) (*pgx.Conn, error) { return pgx.ConnectConfig(ctx, cfg) })
	if err != nil {
		return err
	}
	defer func() {
		_, _ = within(context.Background(), pace.timeout, func(ctx context.Context) (struct{}, error) { return struct{}{}, conn.Close(ctx) })
	}()
	for waiting := false; ; waiting = true {
		got, err := askLock(ctx, conn, pace, "pg_try_advisory_lock_shared")
		if err != nil {
			return err
		}
		if got {
			break
		}
		if !waiting {
			logWaiting(ctx)
		}
		if pause(ctx, pace.try); ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if err := held(conn); err != nil {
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

/*
aloneThen waits until no other server holds its share of aliveLock and then calls f with the lock held
exclusively, so no server can start meanwhile. The others must be gone twice, settle apart: a server
that is alive but lost its session gets that long to come back, and its work is not closed under it.
*/
func aloneThen(ctx context.Context, conn *pgx.Conn, pace handoverPacing, f func() error) error {
	unlock := func() error {
		_, err := askLock(ctx, conn, pace, "pg_advisory_unlock")
		return err
	}
	said, settled := false, false
	for {
		alone, err := askLock(ctx, conn, pace, "pg_try_advisory_lock")
		if err != nil {
			return err
		}
		wait := pace.try
		switch {
		case alone && settled:
			if err := f(); err != nil {
				return err
			}
			return unlock()
		case alone:
			if err := unlock(); err != nil {
				return err
			}
			settled, wait = true, pace.settle
		default:
			if !said {
				logWaiting(ctx)
			}
			said, settled = true, false
		}
		if pause(ctx, wait); ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

/* askLock calls one of PostgreSQL's advisory lock functions that answer yes or no on aliveLock. */
func askLock(ctx context.Context, conn *pgx.Conn, pace handoverPacing, function string) (bool, error) {
	return within(ctx, pace.timeout, func(ctx context.Context) (yes bool, err error) {
		err = conn.QueryRow(ctx, `SELECT `+function+`(hashtext($1))`, aliveLock).Scan(&yes)
		return yes, err
	})
}

func logWaiting(ctx context.Context) {
	slog.InfoContext(ctx, "[app] 앞 서버가 아직 일하고 있어 끊긴 작업 닫기를 미룬다")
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
