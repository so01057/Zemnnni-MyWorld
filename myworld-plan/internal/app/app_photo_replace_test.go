package app

import (
	"bytes"
	"context"
	"errors"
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
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/dayphoto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/migrations"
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
	owner := authheader.User{ID: "01itrpow000000000000000000", Role: authheader.RoleUser}
	setup := serve(t, admin)
	member := authheader.User{ID: "01itrpmb000000000000000000", Role: authheader.RoleUser}
	setup.call(owner, "POST", "/api/v1/plan/membership/join", nil, 200)
	setup.call(member, "POST", "/api/v1/plan/membership/join", nil, 200)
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
		checked, err := dayphoto.Check(ctx, want)
		if err != nil {
			t.Fatal(err)
		}
		if resp, got := c.raw(owner, p["thumbnailUrl"].(string)); resp.StatusCode != 200 || !bytes.Equal(got, checked.Thumbnail) {
			t.Errorf("thumbnail: %d, %d bytes, want %d", resp.StatusCode, len(got), len(checked.Thumbnail))
		}
	}
	/* version is the image version the day's one photo has. */
	version := func(t *testing.T, day string) int {
		t.Helper()
		url := list(client{t: t, url: setup.url}.call(owner, "GET", day, nil, 200))[0].(map[string]any)["imageUrl"].(string)
		v, err := strconv.Atoi(url[strings.Index(url, "?v=")+3:])
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	/* joins makes the user a member of the calendar. */
	joins := func(t *testing.T, calendarPath string, u authheader.User) {
		t.Helper()
		c := client{t: t, url: setup.url}
		detail := data(c.call(owner, "GET", calendarPath, nil, 200))
		c.call(u, "POST", "/api/v1/plan/calendars/join", map[string]any{"inviteCode": detail["inviteCode"]}, 200)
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

	/* One replace fails at some step while another one of the photo goes through: the photo shows the
	   other one's image, whole, and nothing of the failed one stays. */
	for _, part := range []string{"/original", "/thumbnail"} {
		t.Run("storing"+part+" fails after another replace", func(t *testing.T) {
			calendarPath, day, path := newPhoto(t)
			var failed atomic.Bool
			t.Cleanup(func() { store.set(nil) })
			store.set(func(_ *http.Request, key string) bool {
				if !strings.HasSuffix(key, part) || !failed.CompareAndSwap(false, true) {
					return true
				}
				status(t, "the other replace", setup.send(owner, replaceWith(path, theirs)), 200)
				return false
			})
			status(t, "replace", setup.send(owner, replaceWith(path, mine)), 500)
			shows(t, day, theirs)
			if got := files(calendarPath); len(got) != 2 {
				t.Errorf("files %v", got)
			}
		})
		t.Run("storing"+part+" fails during another replace", func(t *testing.T) {
			calendarPath, day, path := newPhoto(t)
			var started, failing atomic.Bool
			t.Cleanup(func() { store.set(nil) })
			store.set(func(_ *http.Request, key string) bool {
				if failing.Load() {
					return !strings.HasSuffix(key, part)
				}
				if strings.HasSuffix(key, "/original") && started.CompareAndSwap(false, true) {
					failing.Store(true)
					status(t, "the failing replace", setup.send(owner, replaceWith(path, theirs)), 500)
					failing.Store(false)
				}
				return true
			})
			status(t, "replace", setup.send(owner, replaceWith(path, mine)), 200)
			shows(t, day, mine)
			if got := files(calendarPath); len(got) != 2 {
				t.Errorf("files %v", got)
			}
		})
	}

	t.Run("member removed after another replace", func(t *testing.T) {
		calendarPath, day, path := newPhoto(t)
		joins(t, calendarPath, member)
		whileStoring(t, func() {
			status(t, "the other replace", setup.send(owner, replaceWith(path, theirs)), 200)
			status(t, "removing the member", setup.send(owner, request{method: "DELETE", path: calendarPath + "/members/" + member.ID}), 200)
		})
		status(t, "replace", setup.send(member, replaceWith(path, mine)), 403)
		shows(t, day, theirs)
		if got := files(calendarPath); len(got) != 2 {
			t.Errorf("files %v", got)
		}
	})

	/* gateFirstLog makes the first replace that writes its history row wait at the gate, with the date's lock. */
	gateFirstLog := func(t *testing.T) (open func()) {
		t.Helper()
		t.Cleanup(func() {
			exec(t, dropTrigger)
			exec(t, `DROP FUNCTION IF EXISTS it_gate_first`)
			exec(t, `DROP SEQUENCE IF EXISTS it_first`)
		})
		exec(t, `CREATE SEQUENCE it_first`)
		exec(t, `CREATE FUNCTION it_gate_first() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF nextval('it_first') = 1 THEN PERFORM pg_advisory_xact_lock(`+strconv.Itoa(gateKey)+`); END IF;
			RETURN NULL; END $$`)
		exec(t, `CREATE TRIGGER it_fail AFTER INSERT ON pl_day_photo_logs FOR EACH ROW EXECUTE FUNCTION it_gate_first()`)
		return closeGate(t, ctx, admin)
	}

	t.Run("connection dies while waiting for the date", func(t *testing.T) {
		calendarPath, day, path := newPhoto(t)
		open := gateFirstLog(t)
		first, second := make(chan int, 1), make(chan int, 1)
		go func() { first <- setup.send(owner, replaceWith(path, theirs)) }()
		waitFor(t, func() bool { return waitsForLock(ctx, admin, true) }, "the other replace has the date")
		go func() { second <- setup.send(owner, replaceWith(path, mine)) }()
		waitFor(t, func() bool { return waitsForLock(ctx, admin, false) }, "the replace waits for the date")
		exec(t, `SELECT pg_terminate_backend(l.pid) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
			WHERE d.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted AND NOT (l.classid = 0 AND l.objid = `+strconv.Itoa(gateKey)+`)`)
		status(t, "replace", <-second, 500)
		open()
		status(t, "the other replace", <-first, 200)
		shows(t, day, theirs)
		if got := files(calendarPath); len(got) != 2 {
			t.Errorf("files %v", got)
		}
	})

	t.Run("commit went through without an answer and another replace followed", func(t *testing.T) {
		link := &brokenLink{}
		c := serve(t, link.through(t, ctx, admin))
		calendarPath, day, path := newPhoto(t)
		open := gateFirstLog(t)
		link.loseCommit.Store(true)
		first, second := make(chan int, 1), make(chan int, 1)
		go func() { first <- c.send(owner, replaceWith(path, mine)) }()
		waitFor(t, func() bool { return waitsForLock(ctx, admin, true) }, "the replace has the date")
		go func() { second <- setup.send(owner, replaceWith(path, theirs)) }()
		waitFor(t, func() bool { return waitsForLock(ctx, admin, false) }, "the other replace waits for the date")
		open()
		status(t, "replace", <-first, 500)
		status(t, "the other replace", <-second, 200)
		shows(t, day, theirs)
		if v := version(t, day); v != 3 {
			t.Errorf("version %d after two commits", v)
		}
		if got := files(calendarPath); len(got) != 2 {
			t.Errorf("files %v", got)
		}
	})

	t.Run("six members replace it over and over", func(t *testing.T) {
		const members, times = 6, 8
		calendarPath, day, path := newPhoto(t)
		photoID := path[strings.LastIndex(path, "/")+1:]
		images := make([][]byte, members)
		var wg sync.WaitGroup
		for i := range members {
			u := authheader.User{ID: "01itrpm" + strconv.Itoa(i) + "000000000000000000", Role: authheader.RoleUser}
			setup.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
			joins(t, calendarPath, u)
			images[i] = testImage("png", 20+10*i, 30)
			wg.Go(func() {
				for range times {
					status(t, "replace", setup.send(u, replaceWith(path, images[i])), 200)
				}
			})
		}
		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()
		last := 1
		for running := true; running; {
			select {
			case <-done:
				running = false
			case <-time.After(2 * time.Millisecond):
			}
			var now int
			if err := admin.QueryRow(ctx, `SELECT image_version FROM pl_day_photos WHERE id = $1`, photoID).Scan(&now); err != nil {
				t.Error(err)
			}
			if now < last {
				t.Errorf("version %d after %d", now, last)
			}
			last = now
		}
		if last != 1+members*times {
			t.Errorf("version %d after %d replaces", last, members*times)
		}
		_, got := setup.raw(owner, path+"/original")
		i := slices.IndexFunc(images, func(img []byte) bool { return bytes.Equal(img, got) })
		if i < 0 {
			t.Fatalf("the original is nobody's image, %d bytes", len(got))
		}
		shows(t, day, images[i])
		if got := files(calendarPath); len(got) != 2 {
			t.Errorf("files %v", got)
		}
	})

	/* A server from before image_folder raises only the version and stores in that version's folder. */
	t.Run("rows of the server before image_folder", func(t *testing.T) {
		calendarPath, day, path := newPhoto(t)
		photoID := path[strings.LastIndex(path, "/")+1:]
		folder := func() (name *string, of *int) {
			t.Helper()
			if err := admin.QueryRow(ctx, `SELECT image_folder, image_folder_version FROM pl_day_photos WHERE id = $1`, photoID).Scan(&name, &of); err != nil {
				t.Fatal(err)
			}
			return name, of
		}
		if name, of := folder(); name != nil || of != nil {
			t.Fatalf("an uploaded photo has folder %v of %v", name, of)
		}
		uploaded := files(calendarPath)
		photoFolder, isUpload := strings.CutSuffix(uploaded[0], "v1/original")
		if !isUpload {
			t.Fatalf("uploaded files %v", uploaded)
		}
		shows(t, day, first)
		status(t, "replace of the old row", setup.send(owner, replaceWith(path, mine)), 200)
		shows(t, day, mine)
		name, of := folder()
		if name == nil || of == nil || *of != 2 {
			t.Fatalf("replaced photo has folder %v of %v", name, of)
		}
		if got := files(calendarPath); !slices.Equal(got, []string{photoFolder + *name + "/original", photoFolder + *name + "/thumbnail"}) {
			t.Fatalf("files %v", got)
		}

		checked, err := dayphoto.Check(ctx, theirs)
		if err != nil {
			t.Fatal(err)
		}
		store.mu.Lock()
		store.files[photoFolder+"v3/original"], store.files[photoFolder+"v3/thumbnail"] = theirs, checked.Thumbnail
		store.mu.Unlock()
		if _, err := admin.Exec(ctx, `UPDATE pl_day_photos SET image_version = 3 WHERE id = $1`, photoID); err != nil {
			t.Fatal(err)
		}
		shows(t, day, theirs)

		status(t, "replace after the old server's", setup.send(owner, replaceWith(path, mine)), 200)
		shows(t, day, mine)
		if v := version(t, day); v != 4 {
			t.Errorf("version %d, want 4", v)
		}
		if got := files(calendarPath); len(got) != 4 || slices.ContainsFunc(got, func(key string) bool { return strings.Contains(key, "/v3/") }) {
			t.Errorf("files %v, want the new folder and the one the old server left", got)
		}
		status(t, "delete", setup.send(owner, request{method: "DELETE", path: path}), 200)
		if got := files(calendarPath); len(got) != 0 {
			t.Errorf("files %v after the photo is gone", got)
		}
	})

	t.Run("calendar of a replaced photo deleted", func(t *testing.T) {
		calendarPath, _, path := newPhoto(t)
		status(t, "replace", setup.send(owner, replaceWith(path, mine)), 200)
		status(t, "delete", setup.send(owner, request{method: "DELETE", path: calendarPath}), 200)
		if got := files(calendarPath); len(got) != 0 {
			t.Errorf("files %v", got)
		}
	})

	t.Run("commit fails while another replace waits", func(t *testing.T) {
		t.Cleanup(func() {
			exec(t, dropTrigger)
			exec(t, `DROP FUNCTION IF EXISTS it_fail_first`)
			exec(t, `DROP SEQUENCE IF EXISTS it_first`)
		})
		c := client{t: t, url: setup.url}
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

// TestIntegrationImageFolderMigration runs 00010 up, down and up again: it only adds and drops its
// two columns, and rows from before it have neither set.
func TestIntegrationImageFolderMigration(t *testing.T) {
	ctx := context.Background()
	const before = 9
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_image_folder_mig")
	if err := pgdb.Migrate(ctx, pool, migrationsUpTo(t, before), VersionTable); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO pl_calendars (id, calendar_name, color, owner_id, invite_code, use_yn) VALUES ('01ifcal0000000000000000000', '지어낸 캘린더', '#000', '01ifusr0000000000000000000', 'IFMIGTST', 'Y')`,
		`INSERT INTO pl_day_photos (id, calendar_id, photo_date, uploader_id, content_type, byte_size, width, height, image_version, cover_yn, create_dt)
			SELECT '01ifpho' || n, '01ifcal0000000000000000000', '2026-12-14', '01ifusr0000000000000000000', 'image/png', 1, 1, 1, n, 'N', now() FROM generate_series(1, 2) n`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	/* check counts the new columns, and the rows that must stay as they were. */
	check := func(when string, want int) {
		t.Helper()
		var columns, rows int
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'pl_day_photos'
				AND column_name IN ('image_folder', 'image_folder_version') AND is_nullable = 'YES' AND column_default IS NULL),
			(SELECT count(*) FROM pl_day_photos WHERE id = '01ifpho' || image_version)`).Scan(&columns, &rows); err != nil {
			t.Fatal(err)
		}
		if columns != want || rows != 2 {
			t.Fatalf("%s: %d columns, %d rows", when, columns, rows)
		}
	}
	up := func(when string) {
		t.Helper()
		if err := Prepare(ctx, pool); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		check(when, 2)
		var set int
		if err := pool.QueryRow(ctx, `SELECT count(image_folder) + count(image_folder_version) FROM pl_day_photos`).Scan(&set); err != nil || set != 0 {
			t.Fatalf("%s: %d values set in old rows, %v", when, set, err)
		}
	}
	check("before", 0)
	up("up")
	if _, err := pool.Exec(ctx, `UPDATE pl_day_photos SET image_folder = 'r' || id, image_folder_version = image_version`); err != nil {
		t.Fatal(err)
	}
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName(VersionTable))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, before); err != nil {
		t.Fatal(err)
	}
	check("down", 0)
	up("up again")
}
