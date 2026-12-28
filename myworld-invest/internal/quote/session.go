package quote

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"slices"
	"time"
)

// Why a connection ended, when the feed gave no Failure of its own.
const (
	kindConnect    = "connect"
	kindDropped    = "dropped"
	kindIdle       = "idle"
	kindKeyChanged = "key-changed"
	kindClosed     = "closed"
)

// run keeps the user's connection up until the session is retired or the hub closes. A failed
// or lost connection is retried after MinBackoff, doubling up to MaxBackoff, with up to a fifth
// added at random so retries do not line up. It first waits for the user's session before this
// one to have closed its connection, so a user never has two at once.
func (s *session) run(ctx context.Context) {
	defer s.hub.wg.Done()
	defer s.hub.ended(s)
	if s.after != nil {
		/* also when this session is retired meanwhile: the one after it waits for this one */
		<-s.after
	}
	opt := s.hub.opt
	backoff := opt.MinBackoff
	for ctx.Err() == nil {
		cred := s.credential()
		if cred.AppKey == "" {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
			}
			continue
		}
		why, since := s.serve(ctx, cred)
		s.setLive(false)
		if ctx.Err() != nil {
			if !since.IsZero() {
				slog.Info("[QuoteHub] 실시간 시세 연결 닫음", "userId", s.userID)
			}
			return
		}
		if why.Kind == kindKeyChanged {
			backoff = opt.MinBackoff
			continue
		}
		if !since.IsZero() && time.Since(since) >= opt.Stable {
			backoff = opt.MinBackoff
		}
		if why.Hold {
			backoff = opt.MaxBackoff
		}
		slog.Warn("[QuoteHub] 실시간 시세 연결 실패, 다시 연결", "userId", s.userID, "kind", why.Kind, "retryIn", backoff.String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff + rand.N(backoff/5+1)):
		}
		backoff = min(backoff*2, opt.MaxBackoff)
	}
}

// serve makes one connection and stays on it until it ends. It returns why it ended and when
// it came up (zero when it never did).
func (s *session) serve(ctx context.Context, cred Credential) (*Failure, time.Time) {
	opt := s.hub.opt
	cctx, cancel := context.WithTimeout(ctx, opt.Handshake)
	conn, err := s.hub.feed.Connect(cctx, cred)
	cancel()
	if err != nil {
		return failure(err, kindConnect), time.Time{}
	}
	since := time.Now()

	/* The reader has its own context: a connection that is closed on purpose should get its
	   goodbye from Close, not be torn down by a cancelled read. So Close runs before stop. Only a
	   silent connection is torn down first (see idle below): nobody would answer the goodbye. */
	rctx, stop := context.WithCancel(context.Background())
	defer func() {
		_ = conn.Close()
		stop()
	}()
	in := make(chan Frame, 64)
	lost := make(chan error, 1)
	go func() {
		for {
			f, err := conn.Recv(rctx)
			if err != nil {
				lost <- err
				return
			}
			/* here and not where the frame is handled: frames may wait in the channel below */
			at := time.Now().UnixMilli()
			for i := range f.Quotes {
				f.Quotes[i].ReceivedAt = at
			}
			select {
			case in <- f:
			case <-rctx.Done():
				return
			}
		}
	}()

	var declared []Stock
	following := map[Stock]struct{}{}
	var declaredAt time.Time
	declare := func() bool {
		want := s.wanted()
		if slices.Equal(want, declared) {
			return true
		}
		wctx, cancel := context.WithTimeout(ctx, opt.Handshake)
		defer cancel()
		if conn.Declare(wctx, want) != nil {
			return false
		}
		declared, declaredAt = want, time.Now()
		following = make(map[Stock]struct{}, len(want))
		for _, c := range want {
			following[c] = struct{}{}
		}
		slog.Info("[QuoteHub] 실시간 시세 구독", "userId", s.userID, "stocks", len(want))
		return true
	}
	slog.Info("[QuoteHub] 실시간 시세 연결", "userId", s.userID)
	if !declare() {
		return &Failure{Kind: kindDropped}, since
	}
	s.setLive(true)

	ping := time.NewTicker(opt.Ping)
	defer ping.Stop()
	idle := time.NewTimer(opt.Idle)
	defer idle.Stop()
	/* later fires when a change that came too soon after the last Declare may go out. */
	later := time.NewTimer(opt.Declare)
	later.Stop()
	defer later.Stop()
	/* send is the one place a Declare goes out from once the connection is up, for a change and
	   for the end of a wait alike: it looks at when the last one went and waits out the rest. */
	send := func() bool {
		if left := opt.Declare - time.Since(declaredAt); left > 0 {
			later.Reset(left)
			return true
		}
		return declare()
	}
	for {
		select {
		case <-ctx.Done():
			return &Failure{Kind: kindClosed}, since
		case err := <-lost:
			return failure(err, kindDropped), since
		case <-idle.C:
			stop()
			return &Failure{Kind: kindIdle}, since
		case <-ping.C:
			wctx, cancel := context.WithTimeout(ctx, opt.Handshake)
			err := conn.Ping(wctx)
			cancel()
			if err != nil {
				return &Failure{Kind: kindDropped}, since
			}
		case <-s.wake:
			if s.credential() != cred {
				return &Failure{Kind: kindKeyChanged}, since
			}
			if !send() {
				return &Failure{Kind: kindDropped}, since
			}
		case <-later.C:
			if !send() {
				return &Failure{Kind: kindDropped}, since
			}
		case f := <-in:
			idle.Reset(opt.Idle)
			if f.Rejected > 0 {
				slog.Warn("[QuoteHub] 증권사가 구독을 거부한 종목은 주기 조회에 맡김", "userId", s.userID, "rejected", f.Rejected)
			}
			for _, q := range f.Quotes {
				if _, ok := following[Stock{Market: q.Market, Code: q.StockCode}]; ok && plausible(q) {
					s.publish(q)
				}
			}
		}
	}
}
