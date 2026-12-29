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
	"strings"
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
 */
type brokenLink struct{ loseCommit, goDown, down atomic.Bool }

var errLinkBroken = errors.New("made up broken link")

type linkConn struct {
	net.Conn
	link   *brokenLink
	losing atomic.Bool
}

func (c *linkConn) Write(b []byte) (int, error) {
	if c.link.down.Load() {
		return 0, errLinkBroken
	}
	if bytes.Contains(b, []byte("commit\x00")) && c.link.loseCommit.CompareAndSwap(true, false) {
		c.losing.Store(true)
	}
	return c.Conn.Write(b)
}

func (c *linkConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if err == nil && c.losing.Load() {
		c.link.down.Store(c.link.goDown.Load())
		_ = c.Conn.Close()
		return 0, errLinkBroken
	}
	return n, err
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
	t.Cleanup(out.Close)
	return out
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
	setup.call(owner, "POST", "/api/v1/plan/membership/join", nil, 200)
	exec := func(t *testing.T, sql string) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, `CREATE FUNCTION it_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'made up failure'; END $$`)
	exec(t, `CREATE FUNCTION it_die() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_terminate_backend(pg_backend_pid()); PERFORM pg_sleep(1); RETURN NULL; END $$`)

	first, mine, others := testImage("png", 20, 10), testImage("png", 30, 40), testImage("png", 50, 60)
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
				status(t, "the other replace", setup.send(owner, replaceWith(path, others)), 200)
				if _, err := admin.Exec(ctx, tc.trigger); err != nil {
					t.Error(err)
				}
			})
			status(t, "replace", setup.send(owner, replaceWith(path, mine)), 500)
			shows(t, day, others)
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
			status(t, "the other replace", setup.send(owner, replaceWith(path, others)), 200)
		})
		status(t, "replace", setup.send(owner, replaceWith(path, mine)), 200)
		shows(t, day, mine)
		if got := files(calendarPath); len(got) != 2 {
			t.Errorf("files %v", got)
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
