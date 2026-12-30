// Package inbox is the notification inbox: it receives the notification events other services
// publish (go-common/notifyevent), keeps one row per user and event, and serves them grouped by
// the publishing service. A group is a "room": the screen shows one room per service, like a
// messenger shows one per sender.
//
// Titles and bodies are personal. They are never logged: logs carry ids, service and type only.
package inbox

import (
	"context"
	"crypto/rand"
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/live"
)

// Page size of a room's notification list.
const (
	DefaultLimit = 30
	MaxLimit     = 100
)

// Notification is one row of a room. ReadAt is nil until the user reads it.
type Notification struct {
	ID         string     `json:"id"`
	Service    string     `json:"service"`
	Type       string     `json:"type"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Path       string     `json:"path"`
	Level      string     `json:"level"`
	OccurredAt time.Time  `json:"occurredAt"`
	ReadYn     string     `json:"readYn"`
	ReadAt     *time.Time `json:"readAt"`
}

// Last is the newest notification of a room, enough for the room list.
type Last struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	OccurredAt time.Time `json:"occurredAt"`
}

// Room is one service the user has notifications from.
type Room struct {
	Service     string `json:"service"`
	UnreadCount int64  `json:"unreadCount"`
	Last        Last   `json:"last"`
}

// Rooms is the room list, newest room first, with the unread count over all rooms.
type Rooms struct {
	UnreadCount int64  `json:"unreadCount"`
	Rooms       []Room `json:"rooms"`
}

// Page is one page of a room. NextBefore is the before value of the next page, nil on the last.
type Page struct {
	Items      []Notification `json:"items"`
	HasNext    bool           `json:"hasNext"`
	NextBefore *string        `json:"nextBefore"`
}

// ReadResult is the room's unread count after a read.
type ReadResult struct {
	Service     string `json:"service"`
	UnreadCount int64  `json:"unreadCount"`
}

/* store is what the service needs from the data layer (Repository). */
type store interface {
	Insert(ctx, write context.Context, id string, e notifyevent.Event, at time.Time) (bool, error)
	Rooms(ctx context.Context, userID string) ([]Room, error)
	List(ctx context.Context, userID, service, before string, limit int) ([]Notification, error)
	MarkRead(ctx context.Context, userID, service, upTo string, at time.Time) error
	Unread(ctx context.Context, userID, service string) (int64, error)
	Delete(ctx context.Context, userID, id string) (bool, error)
	IDByKey(ctx context.Context, userID, service, dedupeKey string) (string, bool, error)
	TrimType(ctx context.Context, userID, service, typ string, keep int) (int64, error)
	DeleteUser(ctx context.Context, userID string) (int64, error)
	DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error)
	One(ctx context.Context, userID, id string) (Notification, bool, error)
	Since(ctx context.Context, userID, lastID string, overlap time.Duration, limit int) ([]Notification, bool, error)
	UnreadByRoom(ctx context.Context, userID string) ([]RoomUnread, error)
}

// Service holds the inbox rules. Every read and change is scoped to the user it is given.
type Service struct {
	repo store
	out  Announcer
	/* How many of a user's own notifications (POST /send) are kept. */
	sendKeep int
	now      func() time.Time
}

// NewService builds the inbox. out is told about every stored change; nil tells no one. sendKeep
// is how many of a user's own notifications (POST /send) are kept, from 1.
func NewService(repo store, out Announcer, sendKeep int) *Service {
	return &Service{repo: repo, out: out, sendKeep: sendKeep, now: func() time.Time { return time.Now().UTC() }}
}

/* trimTimeout bounds the removal of older notifications after a save, so it cannot hold the answer back for long. */
const trimTimeout = 2 * time.Second

/* leftGrace is how long the writes of a save may still hold a database connection after its caller went away. */
const leftGrace = 3 * time.Second

/*
outlive returns a context for work that a caller who goes away must not cut off at once: it ends
leftGrace after ctx was canceled. A deadline of ctx stays as it is.
*/
func outlive(ctx context.Context) (context.Context, context.CancelFunc) {
	out, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stopDeadline := func() {}
	if at, ok := ctx.Deadline(); ok {
		out, stopDeadline = context.WithDeadline(out, at)
	}
	stop := context.AfterFunc(ctx, func() {
		select {
		case <-time.After(leftGrace):
			cancel()
		case <-out.Done():
		}
	})
	return out, func() {
		stop()
		stopDeadline()
		cancel()
	}
}

var servicePattern = regexp.MustCompile(`^[a-z0-9_-]{1,20}$`)

/*
Save stores a received event. A repeat of one the user already has (same service and dedupe key)
is not an error: it reports false and the caller treats the message as done. Open connections
are told only after the row is stored, and only about a new row.
*/
func (s *Service) Save(ctx context.Context, e notifyevent.Event) (bool, error) {
	_, stored, err := s.save(ctx, e, 0)
	return stored, err
}

/*
save is Save with the id of the new row. The id means nothing when nothing was stored. With keep
above zero, only that many of the user's newest notifications of the event's service and type stay.
The older ones go before the connections are told, so the counts they get are already right.
A caller that goes away before the insert has a connection stops the save. After that the row is
written and told about all the same, but the writes get only leftGrace more.
*/
func (s *Service) save(ctx context.Context, e notifyevent.Event, keep int) (string, bool, error) {
	now := s.now()
	id := newID(e.OccurredAt, now)
	write, cancel := outlive(ctx)
	defer cancel()
	stored, err := s.repo.Insert(ctx, write, id, e, now)
	if err != nil {
		return "", false, err
	}
	if stored {
		if keep > 0 {
			s.trim(write, e, keep)
		}
		s.announce(ctx, KindNotification, e.UserID, id)
	}
	return id, stored, nil
}

/*
change runs a write on what the user already has and tells the connections when it changed
something. A caller that goes away does not cut the write off at once (outlive), so what is told
is already stored. When the write fails all the same after the caller left, the database may still
have done it, so that is told too: one signal too many only makes the screens count again.
*/
func (s *Service) change(ctx context.Context, kind, userID string, write func(context.Context) (bool, error)) error {
	writeCtx, cancel := outlive(ctx)
	defer cancel()
	changed, err := write(writeCtx)
	if changed || (err != nil && ctx.Err() != nil) {
		s.announce(ctx, kind, userID, "")
	}
	return err
}

/* trim never fails the save it follows: what it could not remove, the next one does. */
func (s *Service) trim(ctx context.Context, e notifyevent.Event, keep int) {
	ctx, cancel := context.WithTimeout(ctx, trimTimeout)
	defer cancel()
	if _, err := s.repo.TrimType(ctx, e.UserID, e.Service, e.Type, keep); err != nil {
		slog.WarnContext(ctx, "[inbox] 한도를 넘은 옛 알림을 지우지 못함, 다음 저장 때 다시 지운다",
			"userId", e.UserID, "service", e.Service, "type", e.Type, "error", err.Error())
	}
}

/*
newID makes a ULID whose time part is when the event happened. The contract says arrival order is
not the order to show, so the id carries occurredAt and sorting by id is sorting by it. A time
ahead of this server's clock is cut to now: a publisher with a fast clock must not pin its
notification above everything that arrives later. Times before 1970 become 0.
*/
func newID(occurred, now time.Time) string {
	t := occurred
	if t.After(now) {
		t = now
	}
	ms := t.UnixMilli()
	if ms < 0 {
		ms = 0
	}
	return ulid.MustNew(uint64(ms), rand.Reader).String()
}

func (s *Service) Rooms(ctx context.Context, userID string) (*Rooms, error) {
	rooms, err := s.repo.Rooms(ctx, userID)
	if err != nil {
		return nil, err
	}
	sort.Slice(rooms, func(i, j int) bool { return rooms[i].Last.ID > rooms[j].Last.ID })
	out := &Rooms{Rooms: rooms}
	if out.Rooms == nil {
		out.Rooms = []Room{}
	}
	for _, r := range rooms {
		out.UnreadCount += r.UnreadCount
	}
	return out, nil
}

/* List is one page of a room, newest first. limit is the raw query value: empty means DefaultLimit, above MaxLimit means MaxLimit. */
func (s *Service) List(ctx context.Context, userID, service, before, limit string) (*Page, error) {
	if !servicePattern.MatchString(service) {
		return nil, response.ErrInvalidRequest
	}
	if before != "" {
		id, ok := canonID(before)
		if !ok {
			return nil, response.ErrInvalidRequest
		}
		before = id
	}
	size := DefaultLimit
	if limit != "" {
		n, err := strconv.Atoi(limit)
		if err != nil || n < 1 {
			return nil, response.ErrInvalidRequest
		}
		size = min(n, MaxLimit)
	}
	/* One more than asked tells whether another page follows. */
	items, err := s.repo.List(ctx, userID, service, before, size+1)
	if err != nil {
		return nil, err
	}
	page := &Page{Items: items}
	if len(items) > size {
		page.Items = items[:size]
		page.HasNext = true
		page.NextBefore = &page.Items[size-1].ID
	}
	if page.Items == nil {
		page.Items = []Notification{}
	}
	for i := range page.Items {
		page.Items[i].ReadYn = "N"
		if page.Items[i].ReadAt != nil {
			page.Items[i].ReadYn = "Y"
		}
	}
	return page, nil
}

/*
Read marks the room read up to and including upTo. Calling it again changes nothing. upTo is a
position, not a lookup: an id that is not the user's still only ever touches the user's own rows.
*/
func (s *Service) Read(ctx context.Context, userID, service, upTo string) (*ReadResult, error) {
	upTo, ok := canonID(upTo)
	if !servicePattern.MatchString(service) || !ok {
		return nil, response.ErrInvalidRequest
	}
	err := s.change(ctx, KindUnread, userID, func(ctx context.Context) (bool, error) {
		err := s.repo.MarkRead(ctx, userID, service, upTo, s.now())
		return err == nil, err
	})
	if err != nil {
		return nil, err
	}
	unread, err := s.repo.Unread(ctx, userID, service)
	if err != nil {
		return nil, err
	}
	return &ReadResult{Service: service, UnreadCount: unread}, nil
}

/* Delete removes one of the user's notifications. Someone else's and a missing one both answer 404, so an id cannot be probed. */
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	id, ok := canonID(id)
	if !ok {
		return response.ErrNotFound
	}
	var deleted bool
	err := s.change(ctx, KindUnread, userID, func(ctx context.Context) (_ bool, err error) {
		deleted, err = s.repo.Delete(ctx, userID, id)
		return deleted, err
	})
	if err != nil {
		return err
	}
	if !deleted {
		return response.ErrNotFound
	}
	return nil
}

// RemoveUser is the withdrawal.Handler: it deletes everything the withdrawn user had and ends
// that user's open connections on every pod.
func (s *Service) RemoveUser(ctx context.Context, userID string) error {
	var n int64
	err := s.change(ctx, live.KindKick, userID, func(ctx context.Context) (_ bool, err error) {
		n, err = s.repo.DeleteUser(ctx, userID)
		return err == nil, err
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "[inbox] 탈퇴 회원 알림 삭제", "userId", userID, "count", n)
	return nil
}

// Purge deletes notifications that happened more than days ago. One whose occurredAt is ahead of
// the time it was received counts from the time it was received, so a far future occurredAt does
// not keep it for ever.
func (s *Service) Purge(ctx context.Context, days int) (int64, error) {
	return s.repo.DeleteBefore(ctx, s.now().AddDate(0, 0, -days))
}

// RunRetention purges once now and then once a day until ctx ends. A failed sweep is logged
// and tried again the next day.
func (s *Service) RunRetention(ctx context.Context, days int) {
	slog.Info("[inbox] 보관 기간 정리 시작", "days", days)
	tick := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	for {
		n, err := s.Purge(ctx, days)
		switch {
		case err != nil && ctx.Err() == nil:
			slog.Error("[inbox] 오래된 알림 삭제 실패, 다음 주기에 다시 시도", "error", err.Error())
		case n > 0:
			slog.Info("[inbox] 오래된 알림 삭제", "count", n, "days", days)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func isID(s string) bool {
	_, err := ulid.ParseStrict(s)
	return err == nil
}

/*
canonID checks an id from a request and returns it the way ids are stored. A ULID reads the same
in either case, but the id column compares bytes: a lower-case id would sort above every stored
one and quietly match the wrong rows.
*/
func canonID(s string) (string, bool) {
	if !isID(s) {
		return "", false
	}
	return strings.ToUpper(s), true
}
