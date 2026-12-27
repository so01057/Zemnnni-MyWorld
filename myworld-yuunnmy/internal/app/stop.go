package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

/*
DraftWait is how long a server that was told to stop goes on writing the drafts it has started. The
pod's terminationGracePeriodSeconds (k8s/28-yuunnmy-backend.yaml, 1800 seconds) must stay longer
than the preStop pause (10 seconds) and everything in defaultStop together, 1775 seconds now:
Kubernetes kills the process when it runs out, and a killed server tells nobody its drafts failed.
Raise one only with the other.
*/
const DraftWait = 28 * time.Minute

/*
stopPacing bounds each step of Stop, in order. http is for the requests being answered, drafts for the
drafts being written, record for drafts cancelled after that to write down that they failed. idle
takes the place of drafts and record when no draft is being written: collections and style guides
were cancelled by the stop signal and only write down their end. cleanup is for everything that
still uses the database after that.
*/
type stopPacing struct {
	http, drafts, record, idle, cleanup time.Duration
}

var defaultStop = stopPacing{http: 10 * time.Second, drafts: DraftWait, record: 45 * time.Second, idle: 20 * time.Second, cleanup: 30 * time.Second}

/*
Stop ends the server after the stop signal, when the ctx New got has ended. It closes srv, so no new
draft starts here, waits for the drafts being written up to DraftWait, and cancels what is left,
which fails and tells its owner. Then it calls release (from TakeOver) and closePool. Those two
use the database, which may have stopped answering, so they share one limit; past it Stop
returns anyway, and the end of the process closes the connections and frees the lock. The error is
from closing srv.
*/
func (s Service) Stop(srv *http.Server, release, closePool func()) error {
	return s.stop(srv, defaultStop, release, closePool)
}

func (s Service) stop(srv *http.Server, pace stopPacing, release, closePool func()) error {
	ctx, cancel := context.WithTimeout(context.Background(), pace.http)
	defer cancel()
	err := srv.Shutdown(ctx)
	if err != nil {
		slog.Warn("[app] 답하던 요청이 끝나지 않아 연결을 끊는다", "err", err)
		_ = srv.Close()
	}
	s.finish(pace)
	cleaned := inBackground(func() {
		release()
		closePool()
	})
	if !endsIn(cleaned, pace.cleanup) {
		slog.Warn("[app] DB 정리가 끝나지 않아 그대로 끝낸다", "waited", pace.cleanup.String())
	}
	return err
}

/* finish waits for the background work: drafts up to pace.drafts and then cancelled, the rest up to pace.idle. */
func (s Service) finish(pace stopPacing) {
	done := inBackground(s.Wait)
	began, drafts, limit := time.Now(), s.Reviews.Drafting(), pace.idle
	if drafts > 0 {
		limit = pace.drafts
		slog.Info("[app] 만들던 초안이 끝나기를 기다린다", "drafts", drafts, "limit", limit.String())
	}
	if endsIn(done, limit) {
		if drafts > 0 {
			slog.Info("[app] 만들던 초안이 모두 끝났다", "drafts", drafts, "waited", time.Since(began).Round(time.Second).String())
		}
		return
	}
	left := s.Reviews.Drafting()
	slog.Warn("[app] 기다릴 시간을 넘겨 남은 작업을 취소한다", "drafts", left, "limit", limit.String())
	if left == 0 {
		return
	}
	s.Reviews.CancelDrafts()
	if !endsIn(done, pace.record) {
		slog.Error("[app] 취소한 초안이 실패를 남기지 못했다. 다음 서버가 닫는다", "drafts", s.Reviews.Drafting())
	}
}

/* inBackground runs f on its own and returns a channel that closes when f returns. */
func inBackground(f func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	return done
}

/* endsIn waits for done up to d and reports whether it came. */
func endsIn(done <-chan struct{}, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-done:
		return true
	case <-t.C:
		return false
	}
}
