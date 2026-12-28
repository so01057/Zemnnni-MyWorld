package dashboard

import (
	"context"
	"crypto/sha256"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

const (
	// txAtOnce is how many transaction lists one user reads from the brokers at a time.
	txAtOnce = 2
	// txWaitMax is how long a request waits in all, from when it came, for one of those places or
	// for the same page being read by another request, before it is ErrTxBusy.
	txWaitMax = 5 * time.Second
	// txKeepFor is how long a page is answered again without asking the brokers.
	txKeepFor = 10 * time.Second
	// txKeptMax is the number of kept pages, over all users, after which no more are kept until
	// the old ones ran out.
	txKeptMax = 2048
)

// ErrTxBusy is INV024: the user already has txAtOnce lists under way and none ended in time.
var ErrTxBusy = &response.Error{Status: http.StatusTooManyRequests, Code: "INV024",
	Detail: "거래내역을 불러오는 중입니다. 잠시 후 다시 시도해 주세요."}

// txGate stands between the transaction API and the brokers: each user reads txAtOnce lists at
// a time, and a page that was read is answered again for txKeepFor. A page is kept for the user
// who read it, under the filter and cursor it was asked with, and never given to anyone else.
// The zero value is ready to use.
type txGate struct {
	mu    sync.Mutex
	users map[string]*txUser
	kept  int
	// now is time.Now when nil.
	now func() time.Time
	// wait is txWaitMax when zero.
	wait time.Duration
}

// txUser is one user at the gate. busy counts the requests under way, reading the pages being
// read now. epoch moves when the user's keys change: a list read before that is not kept.
type txUser struct {
	places  chan struct{}
	busy    int
	epoch   uint64
	pages   map[txKey]txKept
	reading map[txKey]chan struct{}
}

type txKey [sha256.Size]byte

type txKept struct {
	list  TxList
	until time.Time
}

// txKeyOf names a request: its filter and cursor, hashed so that a long cursor is not kept.
func txKeyOf(f TxFilter, cursor string) txKey {
	return sha256.Sum256([]byte(strings.Join(f.Types, ",") + "\x00" + f.From + "\x00" + f.To + "\x00" + cursor))
}

func (g *txGate) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

// user gives the user's entry, made when missing. g.mu is held.
func (g *txGate) user(userID string) *txUser {
	if g.users == nil {
		g.users = map[string]*txUser{}
	}
	u := g.users[userID]
	if u == nil {
		u = &txUser{places: make(chan struct{}, txAtOnce), pages: map[txKey]txKept{}, reading: map[txKey]chan struct{}{}}
		g.users[userID] = u
	}
	return u
}

// tidy drops the pages of u that ran out, and u itself when nothing is left of it. g.mu is held.
func (g *txGate) tidy(userID string, u *txUser, now time.Time) {
	for k, p := range u.pages {
		if !now.Before(p.until) {
			delete(u.pages, k)
			g.kept--
		}
	}
	if u.busy == 0 && len(u.pages) == 0 && g.users[userID] == u {
		delete(g.users, userID)
	}
}

// do answers the page the user read with this key less than txKeepFor ago, or reads it with
// read in one of the user's places and keeps it. A page that is being read is not read twice:
// the same request sent again meanwhile waits for it. All the waiting of one request together,
// whatever the requests before it did, ends after txWaitMax with ErrTxBusy, or with ctx's error
// when ctx ends first; a request that ended takes no place. Once read is called nothing here cuts
// it off. A failed read is not kept, nor is a list that goes without an account (FailedBrokers):
// asking again reads again, and requests that waited for it do so one after another.
func (g *txGate) do(ctx context.Context, userID string, k txKey, read func() (TxList, error)) (TxList, error) {
	wait := g.wait
	if wait == 0 {
		wait = txWaitMax
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	g.mu.Lock()
	u := g.user(userID)
	u.busy++
	defer func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		u.busy--
		g.tidy(userID, u, g.clock())
	}()
	for {
		if p, ok := u.pages[k]; ok && g.clock().Before(p.until) {
			g.mu.Unlock()
			return p.list, nil
		}
		same := u.reading[k]
		if same == nil {
			break
		}
		g.mu.Unlock()
		select {
		case <-same:
		case <-t.C:
			return TxList{}, ErrTxBusy
		case <-ctx.Done():
			return TxList{}, ctx.Err()
		}
		g.mu.Lock()
	}
	done := make(chan struct{})
	u.reading[k] = done
	epoch := u.epoch
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		delete(u.reading, k)
		g.mu.Unlock()
		close(done)
	}()
	select {
	case u.places <- struct{}{}:
		defer func() { <-u.places }()
	case <-t.C:
		return TxList{}, ErrTxBusy
	case <-ctx.Done():
		return TxList{}, ctx.Err()
	}
	/* a place that came free in the moment the request ended is given back */
	if err := ctx.Err(); err != nil {
		return TxList{}, err
	}
	list, err := read()
	if err != nil {
		return TxList{}, err
	}
	if len(list.FailedBrokers) == 0 {
		g.keep(u, k, epoch, list)
	}
	return list, nil
}

// keep remembers a page of u for txKeepFor, unless the user's keys changed since epoch or the
// gate is full. The list is shared with later answers and must not be changed.
func (g *txGate) keep(u *txUser, k txKey, epoch uint64, list TxList) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if u.epoch != epoch {
		return
	}
	now := g.clock()
	if g.kept >= txKeptMax {
		for id, x := range g.users {
			g.tidy(id, x, now)
		}
		if g.kept >= txKeptMax {
			return
		}
	}
	if _, had := u.pages[k]; !had {
		g.kept++
	}
	u.pages[k] = txKept{list: list, until: now.Add(txKeepFor)}
}

// forget drops the user's kept pages and keeps a list still under way from being kept: what the
// old keys gave is not answered again.
func (g *txGate) forget(userID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	u := g.users[userID]
	if u == nil {
		return
	}
	u.epoch++
	g.kept -= len(u.pages)
	u.pages = map[txKey]txKept{}
	g.tidy(userID, u, g.clock())
}
