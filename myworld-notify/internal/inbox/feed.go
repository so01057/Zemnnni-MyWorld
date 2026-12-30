package inbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/live"
)

// Signal kinds and event names of the inbox on the realtime connection.
const (
	KindNotification = "notification"
	KindUnread       = "unread"
)

// ReplayLimit is how many missed notifications a reconnect gets. Past it the screen is told to
// read the lists again.
const ReplayLimit = 100

// ReplayOverlap is how far before the last one it got a reconnect starts again. The time of receipt
// is taken before the row is written, so when many come at once one with an earlier time can be
// stored, and told about, after one with a later time.
const ReplayOverlap = 10 * time.Second

/* Announcer tells every pod that something of a user changed (live.Live). */
type Announcer interface {
	Publish(ctx context.Context, s live.Signal) error
}

/* Pushed is the data of a "notification" event. */
type Pushed struct {
	ID         string    `json:"id"`
	Service    string    `json:"service"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	Path       string    `json:"path"`
	Level      string    `json:"level"`
	OccurredAt time.Time `json:"occurredAt"`
}

/* RoomUnread is one room of an "unread" event. */
type RoomUnread struct {
	Service     string `json:"service"`
	UnreadCount int64  `json:"unreadCount"`
}

/* Unread is the data of an "unread" event: the count over all rooms and per room. */
type Unread struct {
	UnreadCount int64        `json:"unreadCount"`
	Rooms       []RoomUnread `json:"rooms"`
}

/* announceTimeout bounds the telling after a change, apart from the change itself: past it the signal is given up. */
const announceTimeout = 2 * time.Second

/*
announce never fails the change it follows: the change is stored, and a screen that missed the
signal reads it on its next load. For the same reason a caller that went away does not stop it.
*/
func (s *Service) announce(ctx context.Context, kind, userID, id string) {
	if s.out == nil {
		return
	}
	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), announceTimeout)
	defer cancel()
	if err := s.out.Publish(pubCtx, live.Signal{Kind: kind, UserID: userID, ID: id}); err != nil {
		slog.WarnContext(ctx, "[inbox] 실시간 연결에 알리지 못함", "kind", kind, "userId", userID, "id", id, "error", err.Error())
	}
}

/*
Opening is live.Feed: what a new connection gets first. With lastID it is every notification
received after ReplayOverlap before that one, oldest first, by time of receipt and not by id: an id
follows occurredAt, so one that arrived late with an old occurredAt sorts before lastID and would be
skipped. The screen drops the ones it already has by id. When lastID is no longer the user's, or
there are more than ReplayLimit to send, it is a reset instead.
*/
func (s *Service) Opening(ctx context.Context, userID, lastID string) ([]live.Event, error) {
	var events []live.Event
	if lastID != "" {
		id, ok := canonID(lastID)
		if !ok {
			return nil, response.ErrInvalidRequest
		}
		missed, found, err := s.repo.Since(ctx, userID, id, ReplayOverlap, ReplayLimit+1)
		if err != nil {
			return nil, err
		}
		if !found || len(missed) > ReplayLimit {
			events = append(events, live.Event{Name: live.EventReset, Data: struct{}{}})
		} else {
			for _, n := range missed {
				events = append(events, pushed(n))
			}
		}
	}
	unread, err := s.unread(ctx, userID)
	if err != nil {
		return nil, err
	}
	return append(events, unread), nil
}

/* Events is live.Feed: the notification a signal is about. It is nothing when it was deleted in between. */
func (s *Service) Events(ctx context.Context, sig live.Signal) ([]live.Event, error) {
	if sig.Kind != KindNotification {
		return nil, nil
	}
	n, found, err := s.repo.One(ctx, sig.UserID, sig.ID)
	if err != nil || !found {
		return nil, err
	}
	return []live.Event{pushed(n)}, nil
}

/* State is live.Feed: the unread counts now. */
func (s *Service) State(ctx context.Context, userID string) ([]live.Event, error) {
	unread, err := s.unread(ctx, userID)
	if err != nil {
		return nil, err
	}
	return []live.Event{unread}, nil
}

func pushed(n Notification) live.Event {
	return live.Event{Name: KindNotification, ID: n.ID, Data: Pushed{ID: n.ID, Service: n.Service, Title: n.Title,
		Body: n.Body, Path: n.Path, Level: n.Level, OccurredAt: n.OccurredAt}}
}

func (s *Service) unread(ctx context.Context, userID string) (live.Event, error) {
	rooms, err := s.repo.UnreadByRoom(ctx, userID)
	if err != nil {
		return live.Event{}, err
	}
	out := Unread{Rooms: rooms}
	if out.Rooms == nil {
		out.Rooms = []RoomUnread{}
	}
	for _, r := range rooms {
		out.UnreadCount += r.UnreadCount
	}
	return live.Event{Name: KindUnread, Data: out}, nil
}
