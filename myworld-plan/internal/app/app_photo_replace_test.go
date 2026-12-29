package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/*
 * brokenLink is the way to a database that can break right after a commit: once loseCommit is set, the
 * next commit reaches the database and its answer is lost. With goDown nothing gets through after that.
 * With noAnswer the link breaks without waiting for the commit to end, and no request to cancel it gets through.
 */
type brokenLink struct {
	loseCommit, goDown, down, noAnswer atomic.Bool
	mu                                 sync.Mutex
	left                               []net.Conn
}

var errLinkBroken = errors.New("made up broken link")

/* cancelRequest is how the message begins that asks Postgres to cancel a statement: its length and code. */
var cancelRequest = []byte{0, 0, 0, 16, 4, 210, 22, 46}

type linkConn struct {
	net.Conn
	link   *brokenLink
	losing atomic.Bool
}

func (c *linkConn) Write(b []byte) (int, error) {
	if c.link.down.Load() {
		return 0, errLinkBroken
	}
	if c.link.noAnswer.Load() && bytes.HasPrefix(b, cancelRequest) {
		return 0, errLinkBroken
	}
	if bytes.Contains(b, []byte("commit\x00")) && c.link.loseCommit.CompareAndSwap(true, false) {
		c.losing.Store(true)
	}
	return c.Conn.Write(b)
}

func (c *linkConn) Read(b []byte) (int, error) {
	if c.losing.Load() && c.link.noAnswer.Load() {
		return 0, errLinkBroken
	}
	n, err := c.Conn.Read(b)
	if err == nil && c.losing.Load() {
		c.link.down.Store(c.link.goDown.Load())
		_ = c.Conn.Close()
		return 0, errLinkBroken
	}
	return n, err
}

/* Close keeps the connection of a commit that is still running open, for the database to end it; through closes it. */
func (c *linkConn) Close() error {
	if !c.losing.Load() || !c.link.noAnswer.Load() {
		return c.Conn.Close()
	}
	c.link.mu.Lock()
	defer c.link.mu.Unlock()
	c.link.left = append(c.link.left, c.Conn)
	return nil
}

/* through opens another pool on pool's database, over the link. */
func (l *brokenLink) through(t *testing.T, ctx context.Context, pool *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	cfg := pool.Config()
	dial := cfg.ConnConfig.DialFunc
	cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if l.down.Load() {
			return nil, errLinkBroken
		}
		conn, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return &linkConn{Conn: conn, link: l}, nil
	}
	out, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		out.Close()
		l.mu.Lock()
		defer l.mu.Unlock()
		for _, conn := range l.left {
			_ = conn.Close()
		}
	})
	return out
}

/* gateKey is the advisory lock the made-up triggers wait for. */
const gateKey = 4242

/* closeGate makes transactions that reach the gate wait until the returned func is called. */
func closeGate(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (open func()) {
	t.Helper()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, gateKey); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	open = func() {
		once.Do(func() {
			if _, err := conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, gateKey); err != nil {
				t.Error(err)
			}
			conn.Release()
		})
	}
	t.Cleanup(open)
	return open
}

/* waitsForLock reports whether a transaction waits at the gate (atGate) or for another advisory lock, which is a date's. */
func waitsForLock(ctx context.Context, pool *pgxpool.Pool, atGate bool) bool {
	var waiting bool
	_ = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_database d ON d.oid = l.database
		WHERE d.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted AND (l.classid = 0 AND l.objid = $1) = $2)`, gateKey, atGate).Scan(&waiting)
	return waiting
}

// TestIntegrationPhotoReplace covers replaces of one photo that fail or overlap with another change:
// the photo always shows one whole image, original and thumbnail, and no other file stays.
func TestIntegrationPhotoReplace(t *testing.T) {
	ctx := context.Background()
	admin := roomyDatabase(t, ctx, "myworld_plan_it_replace")
	guard, err := Guard(admin)
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeS3{files: map[string][]byte{}}
	storage := httptest.NewServer(store)
	defer storage.Close()
	serve := func(t *testing.T, pool *pgxpool.Pool) client {
		srv := httptest.NewServer(Router(Build(pool, platform.Config{StorageEndpoint: storage.URL, StorageRegion: "local", StorageBucket: "photos"}), guard))
		t.Cleanup(srv.Close)
		return client{t: t, url: srv.URL}
	}
	/* servePicking is serve whose replaces take their new versions from picks, in the order they ask. */
	servePicking := func(t *testing.T, picks ...int) (c client, left func() int) {
		services := Build(admin, platform.Config{StorageEndpoint: storage.URL, StorageRegion: "local", StorageBucket: "photos"})
		var mu sync.Mutex
		services.DayPhoto.PickVersions(func(version int) int {
			mu.Lock()
			defer mu.Unlock()
			if len(picks) == 0 {
				t.Error("a replace asked for one version more")
				return version + 1
			}
			next := picks[0]
			picks = picks[1:]
			return next
		})
		srv := httptest.NewServer(Router(services, guard))
		t.Cleanup(srv.Close)
		return client{t: t, url: srv.URL}, func() int {
			mu.Lock()
			defer mu.Unlock()
			return len(picks)
		}
	}
	owner := authheader.User{ID: "01itrpow000000000000000000", Role: authheader.RoleUser}
	setup := serve(t, admin)
	setup.call(owner, "POST", "/api/v1/plan/membership/join", nil, 200)
	exec := func(t *testing.T, sql string) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, `CREATE FUNCTION it_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'made up failure'; END $$`)
	exec(t, `CREATE FUNCTION it_die() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_terminate_backend(pg_backend_pid()); PERFORM pg_sleep(1); RETURN NULL; END $$`)

	first, mine, theirs := testImage("png", 20, 10), testImage("png", 30, 40), testImage("png", 50, 60)
	/* newPhoto uploads the first image in a new calendar; day is the path of the day's list. */
	newPhoto := func(t *testing.T) (calendarPath, day, path string) {
		c := client{t: t, url: setup.url}
		calID := data(c.call(owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "바꾸기"}, 200))["id"].(string)
		calendarPath = "/api/v1/plan/calendars/" + calID
		day = calendarPath + "/days/2026-12-14/photos"
		return calendarPath, day, calendarPath + "/photos/" + data(c.upload(owner, "POST", day, first, 200))["id"].(string)
	}
	replaceWith := func(path string, data []byte) request {
		contentType, body := photoForm(data)
		return request{method: "PUT", path: path, contentType: contentType, body: body}
	}
	/* files is the stored keys of the calendar. */
	files := func(calendarPath string) []string {
		calID := calendarPath[strings.LastIndex(calendarPath, "/")+1:]
		return slices.DeleteFunc(store.keys(), func(key string) bool { return !strings.Contains(key, calID) })
	}
	/* shows checks that the day has one photo and that both of its files are of the image. */
	shows := func(t *testing.T, day string, want []byte) {
		t.Helper()
		c := client{t: t, url: setup.url}
		photos := list(c.call(owner, "GET", day, nil, 200))
		if len(photos) != 1 {
			t.Fatalf("photos %v", photos)
		}
		p := photos[0].(map[string]any)
		if resp, got := c.raw(owner, p["imageUrl"].(string)); resp.StatusCode != 200 || !bytes.Equal(got, want) {
			t.Errorf("original: %d, %d bytes, want %d", resp.StatusCode, len(got), len(want))
		}
		wantSize, _, err := image.DecodeConfig(bytes.NewReader(want))
		if err != nil {
			t.Fatal(err)
		}
		resp, got := c.raw(owner, p["thumbnailUrl"].(string))
		size, _, err := image.DecodeConfig(bytes.NewReader(got))
		if resp.StatusCode != 200 || err != nil || size.Width*wantSize.Height != size.Height*wantSize.Width {
			t.Errorf("thumbnail: %d, %dx%d of an image %dx%d, %v", resp.StatusCode, size.Width, size.Height, wantSize.Width, wantSize.Height, err)
		}
	}
	/* whileStoring runs do once, when the next image has its original stored and not its thumbnail. */
	whileStoring := func(t *testing.T, do func()) {
		t.Cleanup(func() { store.set(nil) })
		store.set(func(*http.Request, string) bool {
			store.set(nil)
			do()
			return true
		})
	}
	status := func(t *testing.T, what string, got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %d, want %d", what, got, want)
		}
	}

	const dropTrigger = `DROP TRIGGER IF EXISTS it_fail ON pl_day_photo_logs`
	for _, tc := range []struct{ name, trigger string }{
		{"connection dies", `CREATE TRIGGER it_fail BEFORE INSERT ON pl_day_photo_logs FOR EACH ROW EXECUTE FUNCTION it_die()`},
		{"commit fails", `CREATE CONSTRAINT TRIGGER it_fail AFTER INSERT ON pl_day_photo_logs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION it_fail()`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(func() { exec(t, dropTrigger) })
			calendarPath, day, path := newPhoto(t)
			before := files(calendarPath)
			exec(t, tc.trigger)
			status(t, "replace", setup.send(owner, replaceWith(path, mine)), 500)
			shows(t, day, first)
			if got := files(calendarPath); !slices.Equal(got, before) {
				t.Errorf("files %v, want %v", got, before)
			}
		})
		t.Run(tc.name+" after another replace", func(t *testing.T) {
			t.Cleanup(func() { exec(t, dropTrigger) })
			calendarPath, day, path := newPhoto(t)
			whileStoring(t, func() {
				status(t, "the other replace", setup.send(owner, replaceWith(path, theirs)), 200)
				if _, err := admin.Exec(ctx, tc.trigger); err != nil {
					t.Error(err)
				}
			})
			status(t, "replace", setup.send(owner, replaceWith(path, mine)), 500)
			shows(t, day, theirs)
			if got := files(calendarPath); len(got) != 2 {
				t.Errorf("files %v", got)
			}
		})
	}

	t.Run("commit went through without an answer", func(t *testing.T) {
		link := &brokenLink{}
		c := serve(t, link.through(t, ctx, admin))
		calendarPath, day, path := newPhoto(t)
		link.loseCommit.Store(true)
		status(t, "replace", c.send(owner, replaceWith(path, mine)), 500)
		if link.loseCommit.Load() {
			t.Fatal("no commit was lost")
		}
		shows(t, day, mine)
		if got := files(calendarPath); len(got) != 2 {
			t.Errorf("files %v", got)
		}
	})

	t.Run("the row cannot be read afterwards", func(t *testing.T) {
		link := &brokenLink{}
		c := serve(t, link.through(t, ctx, admin))
		calendarPath, day, path := newPhoto(t)
		before := files(calendarPath)
		link.goDown.Store(true)
		link.loseCommit.Store(true)
		status(t, "replace", c.send(owner, replaceWith(path, mine)), 500)
		if !link.down.Load() {
			t.Fatal("no commit was lost")
		}
		shows(t, day, mine)
		got := files(calendarPath)
		if len(got) != 4 || !slices.Contains(got, before[0]) || !slices.Contains(got, before[1]) {
			t.Errorf("files %v, want %v and two more", got, before)
		}
	})

	t.Run("another replace while storing", func(t *testing.T) {
		calendarPath, day, path := newPhoto(t)
		whileStoring(t, func() {
			status(t, "the other replace", setup.send(owner, replaceWith(path, theirs)), 200)
		})
		status(t, "replace", setup.send(owner, replaceWith(path, mine)), 200)
		shows(t, day, mine)
		if got := files(calendarPath); len(got) != 2 {
			t.Errorf("files %v", got)
		}
	})

	/* The version only goes up when replaces overlap, whatever versions they picked. */
	for _, tc := range []struct {
		name    string
		picks   []int
		others  int
		want    int
		version string
	}{
		{"another replace with the same version", []int{5, 5, 9}, 1, 200, "?v=9"},
		{"another replace with a later version", []int{5, 7, 9}, 1, 200, "?v=9"},
		{"another replace on every try", []int{5, 5, 6, 6, 7, 7, 8, 8}, 4, 503, "?v=8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, left := servePicking(t, tc.picks...)
			calendarPath, day, path := newPhoto(t)
			/* Another replace goes through each time this one has stored its original. */
			var others atomic.Int32
			var busy atomic.Bool
			t.Cleanup(func() { store.set(nil) })
			store.set(func(_ *http.Request, key string) bool {
				if strings.HasSuffix(key, "/original") && busy.CompareAndSwap(false, true) {
					if others.Add(1) <= int32(tc.others) {
						status(t, "the other replace", c.send(owner, replaceWith(path, theirs)), 200)
					}
					busy.Store(false)
				}
				return true
			})
			contentType, body := photoForm(mine)
			answer := c.form(owner, "PUT", path, contentType, strings.NewReader(body), tc.want)
			store.set(nil)
			if n := left(); n != 0 {
				t.Errorf("%d versions were not asked for", n)
			}
			photos := list(c.call(owner, "GET", day, nil, 200))
			if len(photos) != 1 {
				t.Fatalf("photos %v", photos)
			}
			p := photos[0].(map[string]any)
			if url := p["imageUrl"].(string); !strings.HasSuffix(url, tc.version) {
				t.Errorf("image %s, want %s", url, tc.version)
			}
			if tc.want == 200 {
				shows(t, day, mine)
			} else {
				if answer["code"] != "PLAN055" {
					t.Errorf("answer %v", answer)
				}
				for _, url := range []string{p["imageUrl"].(string), p["thumbnailUrl"].(string)} {
					if resp, _ := c.raw(owner, url); resp.StatusCode != 200 {
						t.Errorf("%s: %d", url, resp.StatusCode)
					}
				}
			}
			if got := files(calendarPath); len(got) != 2 {
				t.Errorf("files %v", got)
			}
		})
	}

	t.Run("commit fails while another replace waits", func(t *testing.T) {
		t.Cleanup(func() {
			exec(t, dropTrigger)
			exec(t, `DROP FUNCTION IF EXISTS it_fail_first`)
			exec(t, `DROP SEQUENCE IF EXISTS it_first`)
		})
		c, _ := servePicking(t, 5, 7)
		calendarPath, day, path := newPhoto(t)
		exec(t, `CREATE SEQUENCE it_first`)
		exec(t, `CREATE FUNCTION it_fail_first() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF nextval('it_first') = 1 THEN PERFORM pg_advisory_xact_lock(`+strconv.Itoa(gateKey)+`); RAISE EXCEPTION 'made up failure'; END IF;
			RETURN NULL; END $$`)
		exec(t, `CREATE CONSTRAINT TRIGGER it_fail AFTER INSERT ON pl_day_photo_logs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION it_fail_first()`)
		open := closeGate(t, ctx, admin)
		first, second := make(chan int, 1), make(chan int, 1)
		go func() { first <- c.send(owner, replaceWith(path, mine)) }()
		waitFor(t, func() bool { return waitsForLock(ctx, admin, true) }, "the replace commits")
		go func() { second <- c.send(owner, replaceWith(path, theirs)) }()
		waitFor(t, func() bool { return waitsForLock(ctx, admin, false) }, "the other replace waits for the date")
		open()
		status(t, "replace", <-first, 500)
		status(t, "the other replace", <-second, 200)
		shows(t, day, theirs)
		if got := files(calendarPath); len(got) != 2 {
			t.Errorf("files %v", got)
		}
	})

	t.Run("connection lost while the commit runs", func(t *testing.T) {
		t.Cleanup(func() {
			exec(t, dropTrigger)
			exec(t, `DROP FUNCTION IF EXISTS it_wait`)
		})
		link := &brokenLink{}
		c := serve(t, link.through(t, ctx, admin))
		calendarPath, day, path := newPhoto(t)
		exec(t, `CREATE FUNCTION it_wait() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_advisory_xact_lock(`+strconv.Itoa(gateKey)+`); RETURN NULL; END $$`)
		exec(t, `CREATE CONSTRAINT TRIGGER it_fail AFTER INSERT ON pl_day_photo_logs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION it_wait()`)
		open := closeGate(t, ctx, admin)
		link.noAnswer.Store(true)
		link.loseCommit.Store(true)
		answered := make(chan int, 1)
		go func() { answered <- c.send(owner, replaceWith(path, mine)) }()
		/* The replace has to wait for its transaction to end before it looks at the row. */
		waitFor(t, func() bool {
			select {
			case got := <-answered:
				t.Errorf("replace answered %d while its commit was running", got)
				answered <- got
				return true
			default:
				return waitsForLock(ctx, admin, false)
			}
		}, "the replace waits for the date")
		open()
		status(t, "replace", <-answered, 500)
		shows(t, day, mine)
		if got := files(calendarPath); len(got) != 2 {
			t.Errorf("files %v", got)
		}
	})

	t.Run("cover moved while storing", func(t *testing.T) {
		_, day, _ := newPhoto(t)
		c := client{t: t, url: setup.url}
		second := data(c.upload(owner, "POST", day, first, 200))
		if second["coverYn"] != "N" {
			t.Fatalf("second photo %v", second)
		}
		whileStoring(t, func() {
			c.call(owner, "PUT", strings.TrimSuffix(day, "/photos")+"/cover", map[string]any{"photoId": second["id"]}, 200)
		})
		contentType, body := photoForm(mine)
		path := day[:strings.Index(day, "/days/")] + "/photos/" + second["id"].(string)
		if got := data(c.form(owner, "PUT", path, contentType, strings.NewReader(body), 200)); got["coverYn"] != "Y" {
			t.Errorf("replaced photo %v", got)
		}
	})

	t.Run("calendar deleted while the replace waits for it", func(t *testing.T) {
		calendarPath, _, path := newPhoto(t)
		before := files(calendarPath)
		calID := calendarPath[strings.LastIndex(calendarPath, "/")+1:]
		status(t, "replace", setup.behindPurge(ctx, admin, calID, owner, replaceWith(path, mine)), 404)
		if got := files(calendarPath); !slices.Equal(got, before) {
			t.Errorf("files %v, want %v", got, before)
		}
	})

	t.Run("photo deleted while storing", func(t *testing.T) {
		calendarPath, _, path := newPhoto(t)
		whileStoring(t, func() {
			status(t, "delete", setup.send(owner, request{method: "DELETE", path: path}), 200)
		})
		status(t, "replace", setup.send(owner, replaceWith(path, mine)), 404)
		if got := files(calendarPath); len(got) != 0 {
			t.Errorf("files %v", got)
		}
	})

	t.Run("calendar deleted while storing", func(t *testing.T) {
		calendarPath, _, path := newPhoto(t)
		whileStoring(t, func() {
			status(t, "delete", setup.send(owner, request{method: "DELETE", path: calendarPath}), 200)
		})
		status(t, "replace", setup.send(owner, replaceWith(path, mine)), 403)
		if got := files(calendarPath); len(got) != 0 {
			t.Errorf("files %v", got)
		}
	})

	t.Run("files are stored before the transaction", func(t *testing.T) {
		c := serve(t, resized(t, ctx, admin, 1))
		_, day, path := newPhoto(t)
		whileStoring(t, func() {
			read := make(chan int, 1)
			go func() { read <- c.send(owner, request{method: "GET", path: day}) }()
			select {
			case got := <-read:
				status(t, "a read meanwhile", got, 200)
			case <-time.After(10 * time.Second):
				t.Error("a read waited for the files to be stored")
			}
		})
		status(t, "replace", c.send(owner, replaceWith(path, mine)), 200)
		shows(t, day, mine)
	})
}
