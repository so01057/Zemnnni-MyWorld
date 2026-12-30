package inbox

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/so01057/Zemnnni-MyWorld/go-common/notifyevent"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

/* How many of a user's own notifications the tests' service keeps. */
const testKeep = 7

/* fakeStore records what the service asks for and answers with what the test set. */
type fakeStore struct {
	items     []Notification
	rooms     []Room
	listLimit int
	deleted   bool
	cutoff    time.Time
	calls     int
	/* What the store was last asked with. */
	before, upTo, deletedID string
	sinceID                 string
	sinceOverlap            time.Duration
	sinceLimit              int
	/* Insert answers with stored; Since with missed, or "not found" when lastGone. */
	notStored bool
	insertErr error
	missed    []Notification
	lastGone  bool
	unread    []RoomUnread
	unreadErr error
	/* The last event given to Insert, and what IDByKey answers ("" is none). */
	inserted  notifyevent.Event
	earlierID string
	/* Runs inside Insert, once the row counts as stored. */
	onInsert func()
	/* When set, Insert's wait for a connection, its statement, and TrimType. They get the ctx that bounds each. */
	connect, write, trimming func(context.Context) error
	/* The TrimType calls as "user service type keep", and what they answer. */
	trims   []string
	trimErr error
	/* When set, MarkRead, Delete and DeleteUser. It gets the ctx that bounds them. */
	changing func(context.Context) error
}

func (f *fakeStore) change(ctx context.Context) error {
	if f.changing != nil {
		return f.changing(ctx)
	}
	return ctx.Err()
}

func (f *fakeStore) Insert(ctx, write context.Context, _ string, e notifyevent.Event, _ time.Time) (bool, error) {
	f.calls++
	f.inserted = e
	if f.connect != nil {
		if err := f.connect(ctx); err != nil {
			return false, err
		}
	}
	if f.write != nil {
		if err := f.write(write); err != nil {
			return false, err
		}
	}
	if f.onInsert != nil {
		f.onInsert()
	}
	return !f.notStored, f.insertErr
}
func (f *fakeStore) IDByKey(context.Context, string, string, string) (string, bool, error) {
	return f.earlierID, f.earlierID != "", nil
}
func (f *fakeStore) Rooms(context.Context, string) ([]Room, error) { return f.rooms, nil }
func (f *fakeStore) List(_ context.Context, _, _, before string, limit int) ([]Notification, error) {
	f.calls++
	f.before = before
	f.listLimit = limit
	if len(f.items) > limit {
		return f.items[:limit], nil
	}
	return f.items, nil
}
func (f *fakeStore) MarkRead(ctx context.Context, _, _, upTo string, _ time.Time) error {
	f.calls++
	f.upTo = upTo
	return f.change(ctx)
}
func (f *fakeStore) Unread(context.Context, string, string) (int64, error) { return 0, nil }
func (f *fakeStore) Delete(ctx context.Context, _, id string) (bool, error) {
	f.calls++
	f.deletedID = id
	if err := f.change(ctx); err != nil {
		return false, err
	}
	return f.deleted, nil
}
func (f *fakeStore) TrimType(ctx context.Context, userID, service, typ string, keep int) (int64, error) {
	f.trims = append(f.trims, fmt.Sprint(userID, " ", service, " ", typ, " ", keep))
	if f.trimming != nil {
		return 0, f.trimming(ctx)
	}
	return 0, errors.Join(ctx.Err(), f.trimErr)
}
func (f *fakeStore) DeleteUser(ctx context.Context, _ string) (int64, error) {
	return 0, f.change(ctx)
}
func (f *fakeStore) One(_ context.Context, _, id string) (Notification, bool, error) {
	for _, n := range f.items {
		if n.ID == id {
			return n, true, nil
		}
	}
	return Notification{}, false, nil
}
func (f *fakeStore) Since(_ context.Context, _, lastID string, overlap time.Duration, limit int) ([]Notification, bool, error) {
	f.sinceID, f.sinceOverlap, f.sinceLimit = lastID, overlap, limit
	if len(f.missed) > limit {
		return f.missed[:limit], !f.lastGone, nil
	}
	return f.missed, !f.lastGone, nil
}
func (f *fakeStore) UnreadByRoom(context.Context, string) ([]RoomUnread, error) {
	return f.unread, f.unreadErr
}
func (f *fakeStore) DeleteBefore(_ context.Context, cutoff time.Time) (int64, error) {
	f.cutoff = cutoff
	return 0, nil
}

func TestNewIDFollowsOccurredAt(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	older := newID(now.Add(-2*time.Hour), now)
	newer := newID(now.Add(-time.Hour), now)
	if older >= newer {
		t.Fatalf("an earlier event must get a smaller id: %s, %s", older, newer)
	}
	future := ulid.MustParse(newID(now.Add(48*time.Hour), now))
	if got := future.Time(); got != uint64(now.UnixMilli()) {
		t.Fatalf("a time ahead of the clock must be cut to now: %d", got)
	}
	ancient := ulid.MustParse(newID(time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), now))
	if ancient.Time() != 0 {
		t.Fatalf("a time before 1970 must become 0: %d", ancient.Time())
	}
	far := newID(time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC), time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC))
	if !isID(far) {
		t.Fatalf("year 9999 must still make an id: %s", far)
	}
}

func TestListPaging(t *testing.T) {
	read := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	fs := &fakeStore{items: []Notification{{ID: "03"}, {ID: "02", ReadAt: &read}, {ID: "01"}}}
	s := NewService(fs, nil, testKeep)
	page, err := s.List(context.Background(), "u", "plan", "", "2")
	if err != nil {
		t.Fatal(err)
	}
	if fs.listLimit != 3 || len(page.Items) != 2 || !page.HasNext || page.NextBefore == nil || *page.NextBefore != "02" {
		t.Fatalf("first page = %+v (asked the store for %d)", page, fs.listLimit)
	}
	if page.Items[0].ReadYn != "N" || page.Items[1].ReadYn != "Y" {
		t.Fatalf("readYn = %s, %s", page.Items[0].ReadYn, page.Items[1].ReadYn)
	}
	page, _ = s.List(context.Background(), "u", "plan", "", "3")
	if len(page.Items) != 3 || page.HasNext || page.NextBefore != nil {
		t.Fatalf("last page = %+v", page)
	}
	if _, err = s.List(context.Background(), "u", "plan", "", ""); err != nil || fs.listLimit != DefaultLimit+1 {
		t.Fatalf("default limit asked for %d, %v", fs.listLimit, err)
	}
	if _, err = s.List(context.Background(), "u", "plan", "", "5000"); err != nil || fs.listLimit != MaxLimit+1 {
		t.Fatalf("a large limit asked for %d, %v", fs.listLimit, err)
	}
	fs.items = nil
	if page, _ = s.List(context.Background(), "u", "plan", "", ""); page.Items == nil {
		t.Fatal("an empty room must answer [] and not null")
	}
}

func TestBadInputNeverReachesTheStore(t *testing.T) {
	fs := &fakeStore{deleted: true}
	s := NewService(fs, nil, testKeep)
	ctx := context.Background()
	id := newID(time.Now(), time.Now())
	for name, err := range map[string]error{
		"limit 0":         second(s.List(ctx, "u", "plan", "", "0")),
		"limit text":      second(s.List(ctx, "u", "plan", "", "abc")),
		"before not ULID": second(s.List(ctx, "u", "plan", "nope", "")),
		"service shape":   second(s.List(ctx, "u", "Plan;", "", "")),
		"upTo empty":      second(s.Read(ctx, "u", "plan", "")),
		"upTo not ULID":   second(s.Read(ctx, "u", "plan", "x' OR 1=1")),
		"read service":    second(s.Read(ctx, "u", "", id)),
	} {
		if !errors.Is(err, response.ErrInvalidRequest) {
			t.Errorf("%s: err = %v, want COMMON400", name, err)
		}
	}
	if err := s.Delete(ctx, "u", "not-an-id"); !errors.Is(err, response.ErrNotFound) {
		t.Errorf("delete with a bad id = %v, want COMMON404", err)
	}
	if fs.calls != 0 {
		t.Fatalf("the store was called %d times with bad input", fs.calls)
	}
	fs.deleted = false
	if err := s.Delete(ctx, "u", id); !errors.Is(err, response.ErrNotFound) {
		t.Errorf("delete of nothing = %v, want COMMON404", err)
	}
}

func TestRoomsNewestFirstAndTotal(t *testing.T) {
	fs := &fakeStore{rooms: []Room{
		{Service: "invest", UnreadCount: 1, Last: Last{ID: "01"}},
		{Service: "plan", UnreadCount: 2, Last: Last{ID: "03"}},
		{Service: "blog", UnreadCount: 0, Last: Last{ID: "02"}},
	}}
	out, err := NewService(fs, nil, testKeep).Rooms(context.Background(), "u")
	if err != nil {
		t.Fatal(err)
	}
	if out.UnreadCount != 3 || out.Rooms[0].Service != "plan" || out.Rooms[1].Service != "blog" || out.Rooms[2].Service != "invest" {
		t.Fatalf("rooms = %+v", out)
	}
	if out, _ = NewService(&fakeStore{}, nil, testKeep).Rooms(context.Background(), "u"); out.Rooms == nil || out.UnreadCount != 0 {
		t.Fatalf("no rooms must answer [] and 0: %+v", out)
	}
}

func TestPurgeCutoff(t *testing.T) {
	fs := &fakeStore{}
	s := NewService(fs, nil, testKeep)
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	if _, err := s.Purge(context.Background(), 90); err != nil {
		t.Fatal(err)
	}
	if want := now.AddDate(0, 0, -90); !fs.cutoff.Equal(want) {
		t.Fatalf("cutoff = %s, want %s", fs.cutoff, want)
	}
}

func second[T any](_ T, err error) error { return err }
