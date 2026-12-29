package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/extract"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/* watchedStore counts what is stored, and lets a test do something just before a file is written. */
type watchedStore struct {
	objectstore.Store
	puts   atomic.Int64
	mu     sync.Mutex
	before func()
}

func (w *watchedStore) Put(ctx context.Context, key, contentType string, data []byte) error {
	w.puts.Add(1)
	w.mu.Lock()
	do := w.before
	w.before = nil
	w.mu.Unlock()
	if do != nil {
		do()
	}
	return w.Store.Put(ctx, key, contentType, data)
}

/* beforeNext runs do once, before the next file is written. */
func (w *watchedStore) beforeNext(do func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.before = do
}

/* extractWorld is the service on its own database with a fake Claude API and transcription service, and one allowed user with a calendar. */
type extractWorld struct {
	client
	ctx         context.Context
	pool        *pgxpool.Pool
	services    *Services
	claude, stt *fakeServer
	store       *watchedStore
	dir         string
	owner       authheader.User
	calendarID  string
}

func newExtractWorld(t *testing.T, name string, adjust func(*extract.Settings)) *extractWorld {
	t.Helper()
	ctx := context.Background()
	w := &extractWorld{ctx: ctx, pool: roomyDatabase(t, ctx, name), claude: &fakeServer{}, stt: &fakeServer{}, dir: t.TempDir(),
		owner: authheader.User{ID: "01itxwow000000000000000000", Role: authheader.RoleUser}}
	guard, err := Guard(w.pool)
	if err != nil {
		t.Fatal(err)
	}
	claudeSrv, sttSrv := httptest.NewServer(w.claude), httptest.NewServer(w.stt)
	t.Cleanup(claudeSrv.Close)
	t.Cleanup(sttSrv.Close)
	w.claude.answer(200, claudeSays())
	w.stt.answer(200, `{"text":"","duration":1}`)
	set := extract.Settings{UserIDs: []string{w.owner.ID}, APIKey: fmt.Sprintf("it-%d", time.Now().UnixNano()), BaseURL: claudeSrv.URL, STTURL: sttSrv.URL,
		DailyLimit: 1000}
	if adjust != nil {
		adjust(&set)
	}
	w.store = &watchedStore{Store: objectstore.NewLocal(w.dir)}
	w.services = Build(w.pool, platform.Config{StorageLocalDir: w.dir})
	w.services.Extract = extract.NewService(w.pool, w.store, w.services.Event, set)
	srv := httptest.NewServer(Router(w.services, guard))
	t.Cleanup(srv.Close)
	t.Cleanup(w.services.Extract.Wait)
	w.client = client{t: t, url: srv.URL}
	w.call(w.owner, "POST", "/api/v1/plan/membership/join", nil, 200)
	w.calendarID = data(w.call(w.owner, "POST", "/api/v1/plan/calendars", map[string]any{"calendarName": "지어낸 캘린더"}, 200))["id"].(string)
	return w
}

/* in is the world with failures reported to t, for a subtest. */
func (w *extractWorld) in(t *testing.T) *extractWorld {
	out := *w
	out.client.t = t
	return &out
}

func (w *extractWorld) count(q string, args ...any) int64 {
	w.t.Helper()
	n, err := platform.Count(w.ctx, w.pool, q, args...)
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *extractWorld) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.pool.Exec(w.ctx, q, args...); err != nil {
		w.t.Fatal(err)
	}
}

/* files counts the stored sources. */
func (w *extractWorld) files() int {
	n := 0
	_ = filepath.WalkDir(filepath.Join(w.dir, "plan", "extractions"), func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

/* text uploads made-up text and returns the extraction's id. */
func (w *extractWorld) text() string {
	w.t.Helper()
	return data(w.submit(w.owner, "text", nil, "지어낸 글", "", 202))["id"].(string)
}

/* ready is a text upload that ended with one candidate for each title, in the user's calendar. */
func (w *extractWorld) ready(titles ...string) (id string, items []string) {
	w.t.Helper()
	var events []string
	for _, title := range titles {
		events = append(events, found(map[string]any{"title": title, "memo": "지어낸 메모", "calendar": 1, "unsure": []string{"title"}, "source": "지어낸 근거"}))
	}
	w.claude.answer(200, claudeSays(events...))
	id = w.text()
	for _, i := range itemsOf(w.settled(w.owner, id)) {
		items = append(items, i["id"].(string))
	}
	if len(items) != len(titles) {
		w.t.Fatalf("%d candidates, want %d", len(items), len(titles))
	}
	return id, items
}

func (w *extractWorld) path(id string, more ...string) string {
	return strings.Join(append([]string{extractions, id}, more...), "/")
}

type posted struct {
	status   int
	id, code string
}

/* together sends n uploads at the same time; form fills the i-th. */
func (w *extractWorld) together(n int, form func(i int, mw *multipart.Writer)) []posted {
	out := make([]posted, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		form(i, mw)
		_ = mw.Close()
		req, _ := http.NewRequest("POST", w.url+extractions, &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set(authheader.HeaderUserID, w.owner.ID)
		req.Header.Set(authheader.HeaderUserRole, w.owner.Role)
		wg.Go(func() {
			<-start
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			raw, _ := io.ReadAll(resp.Body)
			var got struct {
				Code string `json:"code"`
				Data struct {
					ID string `json:"id"`
				} `json:"data"`
			}
			_ = json.Unmarshal(raw, &got)
			out[i] = posted{status: resp.StatusCode, id: got.Data.ID, code: got.Code}
		})
	}
	close(start)
	wg.Wait()
	return out
}

/* gate holds a fake server's answers until open is called; more than one call may wait. */
func gate(reply string) (answer func() (int, string), open func()) {
	hold := make(chan struct{})
	var once sync.Once
	return func() (int, string) {
			select {
			case <-hold:
			case <-time.After(20 * time.Second):
			}
			return 200, reply
		}, func() {
			once.Do(func() { close(hold) })
		}
}

// TestIntegrationExtractionLimit: a retry counts against the day's limit like a first try, and an
// upload past the limit is refused before anything is stored.
func TestIntegrationExtractionLimit(t *testing.T) {
	w := newExtractWorld(t, "myworld_plan_it_extract_limit", func(s *extract.Settings) { s.DailyLimit = 2 })
	w.claude.answer(500, `{}`)
	id := w.text()
	w.settled(w.owner, id)
	w.call(w.owner, "POST", w.path(id, "retry"), nil, 202)
	w.settled(w.owner, id)

	files, calls := w.store.puts.Load(), w.claude.count()
	w.code(w.owner, "POST", w.path(id, "retry"), nil, 429, "PLAN058")
	if got := data(w.call(w.owner, "GET", w.path(id), nil, 200)); got["status"] != "FAILED" || got["retryYn"] != "Y" {
		t.Errorf("a refused retry changed the extraction: %v", got)
	}
	for kind, file := range map[string][]byte{"text": nil, "image": testImage("jpeg", 40, 30)} {
		if out := w.submit(w.owner, kind, file, "지어낸 글", "", 429); out["code"] != "PLAN058" {
			t.Errorf("%s past the limit: %v", kind, out)
		}
	}
	if w.store.puts.Load() != files || w.claude.count() != calls {
		t.Error("a refused upload was stored or asked about")
	}

	/* A run counts on its own day, not on the day of the upload. */
	w.exec(`UPDATE pl_event_extractions SET run_dts[1] = run_dts[1] - interval '1 day' WHERE id = $1`, id)
	w.call(w.owner, "POST", w.path(id, "retry"), nil, 202)
	w.settled(w.owner, id)
	w.submit(w.owner, "text", nil, "지어낸 글", "", 429)

	/* The limit is reached while an upload is being stored: it is refused, and leaves no row or file. */
	w.exec(`UPDATE pl_event_extractions SET run_dts[2] = run_dts[2] - interval '1 day' WHERE id = $1`, id)
	rows, stored := w.count(`SELECT count(*) FROM pl_event_extractions`), w.files()
	w.store.beforeNext(func() {
		_, _ = w.pool.Exec(w.ctx, `UPDATE pl_event_extractions SET run_dts[2] = run_dts[2] + interval '1 day' WHERE id = $1`, id)
	})
	if out := w.submit(w.owner, "text", nil, "지어낸 글", "", 429); out["code"] != "PLAN058" {
		t.Errorf("limit reached meanwhile: %v", out)
	}
	if w.count(`SELECT count(*) FROM pl_event_extractions`) != rows || w.files() != stored {
		t.Error("an upload refused while it was stored left a row or a file")
	}
}

// TestIntegrationExtractionUploads: uploads sent at once. The same upload key gives one extraction
// to all of them, other uploads take turns, and the key of a discarded one is not found.
func TestIntegrationExtractionUploads(t *testing.T) {
	w := newExtractWorld(t, "myworld_plan_it_extract_uploads", nil)
	photo := testImage("jpeg", 1200, 900)

	t.Run("one key", func(t *testing.T) {
		w := w.in(t)
		for round := range 5 {
			key := fmt.Sprintf("same-%d", round)
			reply, open := gate(claudeSays(found(nil)))
			w.claude.set(reply)
			before := w.files()
			made, again, ids := 0, 0, map[string]bool{}
			for _, p := range w.together(8, func(_ int, mw *multipart.Writer) {
				_ = mw.WriteField("kind", "image")
				fw, _ := mw.CreateFormFile("file", "a.jpg")
				_, _ = fw.Write(photo)
				_ = mw.WriteField("uploadKey", key)
			}) {
				switch p.status {
				case 202:
					made++
				case 200:
					again++
				default:
					t.Errorf("round %d: %+v", round, p)
				}
				ids[p.id] = true
			}
			if made != 1 || again != 7 || len(ids) != 1 {
				t.Errorf("round %d: %d made, %d returned, %d extractions", round, made, again, len(ids))
			}
			if n := w.count(`SELECT count(*) FROM pl_event_extractions WHERE upload_key = $1`, key); n != 1 || w.files() != before+1 {
				t.Errorf("round %d: %d rows, %d new files", round, n, w.files()-before)
			}
			open()
			for id := range ids {
				w.settled(w.owner, id)
			}
		}
	})

	t.Run("a discarded key", func(t *testing.T) {
		w := w.in(t)
		const key = "gone-1"
		w.claude.answer(200, claudeSays(found(nil)))
		id := data(w.submit(w.owner, "text", nil, "지어낸 글", key, 202))["id"].(string)
		w.settled(w.owner, id)
		w.call(w.owner, "DELETE", w.path(id), nil, 200)
		files, calls := w.store.puts.Load(), w.claude.count()
		out := w.submit(w.owner, "text", nil, "지어낸 글", key, 404)
		if raw, _ := json.Marshal(out); out["code"] != "PLAN059" || strings.Contains(string(raw), "지어낸") {
			t.Errorf("the key of a discarded extraction: %s", raw)
		}
		if w.store.puts.Load() != files || w.claude.count() != calls || w.count(`SELECT count(*) FROM pl_event_extractions WHERE upload_key = $1`, key) != 1 {
			t.Error("the key of a discarded extraction made something new")
		}
	})

	t.Run("different uploads", func(t *testing.T) {
		w := w.in(t)
		for range 3 {
			reply, open := gate(claudeSays())
			w.claude.set(reply)
			made, busy, id := 0, 0, ""
			for _, p := range w.together(8, func(_ int, mw *multipart.Writer) {
				_ = mw.WriteField("kind", "text")
				_ = mw.WriteField("text", "지어낸 글")
			}) {
				switch {
				case p.status == 202:
					made++
					id = p.id
				case p.status == 409 && p.code == "PLAN057":
					busy++
				default:
					t.Errorf("%+v", p)
				}
			}
			if made != 1 || busy != 7 {
				t.Errorf("%d made, %d told to wait", made, busy)
			}
			open()
			if id != "" {
				w.settled(w.owner, id)
			}
		}
	})

	/* The row is written under the user's lock: whoever holds it has settled what is counted. */
	t.Run("takes the user's lock", func(t *testing.T) {
		w := w.in(t)
		w.claude.answer(200, claudeSays())
		tx, err := w.pool.Begin(w.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(w.ctx) }()
		locked := make(chan error, 1)
		w.store.beforeNext(func() { locked <- w.services.Extract.LockUser(w.ctx, tx, w.owner.ID) })
		before := w.count(`SELECT count(*) FROM pl_event_extractions`)
		done := make(chan []posted, 1)
		go func() {
			done <- w.together(1, func(_ int, mw *multipart.Writer) {
				_ = mw.WriteField("kind", "text")
				_ = mw.WriteField("text", "지어낸 글")
			})
		}()
		if err := <-locked; err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return lockWaiters(w.ctx, w.pool) == 1 }, "the upload waits for the user's lock")
		if w.count(`SELECT count(*) FROM pl_event_extractions`) != before {
			t.Error("a row was written without the lock")
		}
		if err := tx.Commit(w.ctx); err != nil {
			t.Fatal(err)
		}
		if got := <-done; got[0].status != 202 {
			t.Errorf("after the lock was free: %+v", got)
		}
	})
}

/* The columns that hold what a candidate said, and the text of an extraction. */
const (
	itemEmpty = `memo IS NULL AND source_line IS NULL AND start_dt IS NULL AND end_dt IS NULL AND all_day_yn IS NULL
		AND calendar_id IS NULL AND color IS NULL AND unsure_fields = ''`
	noText = `SELECT count(*) FROM pl_event_extractions WHERE id = $1 AND transcript IS NULL AND source_yn = 'N'`
)

// TestIntegrationExtractionClears: what is saved or discarded leaves the tables and the storage at
// once, not after thirty days.
func TestIntegrationExtractionClears(t *testing.T) {
	w := newExtractWorld(t, "myworld_plan_it_extract_clears", nil)

	t.Run("candidates", func(t *testing.T) {
		w := w.in(t)
		id, items := w.ready("버릴 것", "저장할 것")
		w.call(w.owner, "DELETE", w.path(id, "items", items[0]), nil, 200)
		if w.count(`SELECT count(*) FROM pl_event_extraction_items WHERE id = $1 AND status = 'DISCARDED' AND title IS NULL AND event_id IS NULL AND `+itemEmpty, items[0]) != 1 {
			t.Error("a discarded candidate keeps what it said")
		}
		if w.count(noText, id) != 0 || w.files() != 1 {
			t.Error("the text and source went while a candidate was open")
		}
		saved := data(w.call(w.owner, "POST", w.path(id, "items", items[1], "save"), nil, 200))
		if saved["memo"] != "지어낸 메모" || saved["calendarId"] != w.calendarID {
			t.Errorf("the event is whole: %v", saved)
		}
		if w.count(`SELECT count(*) FROM pl_event_extraction_items WHERE id = $1 AND status = 'SAVED' AND title = '저장할 것' AND event_id = $2 AND `+itemEmpty,
			items[1], saved["id"]) != 1 {
			t.Error("a saved candidate keeps more than its title and event")
		}
		if w.count(noText, id) != 1 || w.files() != 0 {
			t.Error("the text or source stays after the last candidate was settled")
		}
		got := data(w.call(w.owner, "GET", w.path(id), nil, 200))
		shown := itemsOf(got)
		if got["transcript"] != nil || got["status"] != "READY" || len(shown) != 2 {
			t.Fatalf("settled %v", got)
		}
		for _, field := range []string{"memo", "startDt", "endDt", "allDayYn", "calendarId", "color", "sourceLine"} {
			for _, i := range shown {
				if v, sent := i[field]; !sent || v != nil {
					t.Errorf("%s of a %v candidate = %v, want null", field, i["status"], v)
				}
			}
		}
		if shown[0]["title"] != nil || shown[0]["eventId"] != nil || shown[1]["title"] != "저장할 것" || shown[1]["eventId"] != saved["id"] {
			t.Errorf("candidates shown %v", shown)
		}
	})

	t.Run("no candidate", func(t *testing.T) {
		w := w.in(t)
		w.claude.answer(200, claudeSays())
		id := w.text()
		if got := w.settled(w.owner, id); got["status"] != "READY" || got["transcript"] != nil || w.count(noText, id) != 1 || w.files() != 0 {
			t.Errorf("nothing was found, so nothing is kept: %v", got)
		}
	})

	/* gone checks a discarded extraction: only its counted row is left. */
	gone := func(w *extractWorld, id string) {
		w.t.Helper()
		if w.count(`SELECT count(*) FROM pl_event_extraction_items WHERE extraction_id = $1`, id) != 0 || w.count(noText, id) != 1 || w.files() != 0 {
			w.t.Error("a discarded extraction keeps candidates, text or its source")
		}
		if w.count(`SELECT count(*) FROM pl_event_extractions WHERE id = $1 AND user_id = $2 AND kind <> '' AND cardinality(run_dts) = 1`, id, w.owner.ID) != 1 {
			w.t.Error("the row that is counted is gone")
		}
	}

	t.Run("whole extraction", func(t *testing.T) {
		w := w.in(t)
		id, items := w.ready("저장한 것", "열린 것")
		saved := data(w.call(w.owner, "POST", w.path(id, "items", items[0], "save"), nil, 200))["id"]
		w.call(w.owner, "DELETE", w.path(id), nil, 200)
		gone(w, id)
		if w.count(`SELECT count(*) FROM pl_events WHERE id = $1`, saved) != 1 {
			t.Error("the event went with the extraction")
		}
		w.claude.answer(500, `{}`)
		failed := w.text()
		w.settled(w.owner, failed)
		w.call(w.owner, "DELETE", w.path(failed), nil, 200)
		gone(w, failed)
	})

	for _, tc := range []struct {
		name  string
		reply func() (int, string)
	}{
		{"while the model works", nil},
		{"while the model fails", func() (int, string) { return 500, `{}` }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := w.in(t)
			reply, open := gate(claudeSays(found(nil)))
			defer open()
			w.stt.answer(200, `{"text":"지어낸 말","duration":2}`)
			calls := w.claude.count()
			w.claude.set(func() (int, string) {
				status, body := reply()
				if tc.reply != nil {
					return tc.reply()
				}
				return status, body
			})
			id := data(w.submit(w.owner, "audio", testWAV(16000, 64), "", "", 202))["id"].(string)
			waitFor(t, func() bool { return w.claude.count() == calls+1 }, "the model is asked")
			w.call(w.owner, "DELETE", w.path(id), nil, 200)
			gone(w, id)
			open()
			w.services.Extract.Wait()
			gone(w, id)
			if w.count(`SELECT count(*) FROM pl_event_extractions WHERE id = $1 AND status <> 'PENDING'`, id) != 1 {
				t.Error("the work did not end")
			}
		})
	}

	t.Run("while it is transcribed", func(t *testing.T) {
		w := w.in(t)
		reply, open := gate(`{"text":"지어낸 말","duration":2}`)
		defer open()
		w.stt.set(reply)
		heard, asked := w.stt.count(), w.claude.count()
		id := data(w.submit(w.owner, "audio", testWAV(16000, 64), "", "", 202))["id"].(string)
		waitFor(t, func() bool { return w.stt.count() == heard+1 }, "the memo is transcribed")
		w.call(w.owner, "DELETE", w.path(id), nil, 200)
		open()
		w.services.Extract.Wait()
		gone(w, id)
		if w.claude.count() != asked {
			t.Error("a discarded memo was sent to the model")
		}
	})
}

// TestIntegrationExtractionWork: a candidate is reached through its own extraction only, a try that
// ends late changes nothing, and a try that breaks is a failure of that extraction alone.
func TestIntegrationExtractionWork(t *testing.T) {
	var broken atomic.Bool
	w := newExtractWorld(t, "myworld_plan_it_extract_work", func(s *extract.Settings) {
		s.Now = func() time.Time {
			if broken.Load() {
				panic("지어낸 고장")
			}
			return time.Now()
		}
	})

	t.Run("another extraction's candidate", func(t *testing.T) {
		w := w.in(t)
		one, _ := w.ready("하나")
		two, items := w.ready("둘")
		w.code(w.owner, "PATCH", w.path(one, "items", items[0]), map[string]any{"title": "바뀌면 안 됨"}, 404, "PLAN060")
		w.code(w.owner, "POST", w.path(one, "items", items[0], "save"), nil, 404, "PLAN060")
		w.code(w.owner, "DELETE", w.path(one, "items", items[0]), nil, 404, "PLAN060")
		if got := itemsOf(data(w.call(w.owner, "GET", w.path(two), nil, 200))); got[0]["title"] != "둘" || got[0]["status"] != "OPEN" {
			t.Errorf("reached through another extraction: %v", got)
		}
		w.call(w.owner, "DELETE", w.path(one), nil, 200)
		w.call(w.owner, "DELETE", w.path(two), nil, 200)
	})

	for name, late := range map[string]func() (int, string){
		"a late answer":  func() (int, string) { return 200, claudeSays(found(map[string]any{"title": "옛 결과"})) },
		"a late failure": func() (int, string) { return 500, `{}` },
	} {
		t.Run(name, func(t *testing.T) {
			w := w.in(t)
			hold, openOld := gate("")
			defer openOld()
			ended := make(chan struct{})
			w.claude.set(func() (int, string) {
				defer close(ended)
				hold()
				return late()
			})
			calls := w.claude.count()
			id := w.text()
			waitFor(t, func() bool { return w.claude.count() == calls+1 }, "the first try asks")
			w.exec(`UPDATE pl_event_extractions SET started_dt = started_dt - interval '11 minutes' WHERE id = $1`, id)
			if n, err := w.services.Extract.FailStale(w.ctx); err != nil || n != 1 {
				t.Fatalf("abandoned %d, %v", n, err)
			}
			reply, open := gate(claudeSays(found(map[string]any{"title": "새 결과"})))
			defer open()
			w.claude.set(reply)
			w.call(w.owner, "POST", w.path(id, "retry"), nil, 202)
			waitFor(t, func() bool { return w.claude.count() == calls+2 }, "the second try asks")
			openOld()
			<-ended
			/* The old try has its answer now; it writes within moments if it writes at all. */
			for range 15 {
				time.Sleep(20 * time.Millisecond)
				if got := data(w.call(w.owner, "GET", w.path(id), nil, 200)); got["status"] != "PENDING" || len(itemsOf(got)) != 0 {
					t.Fatalf("the old try wrote its result: %v", got)
				}
			}
			open()
			if got := itemsOf(w.settled(w.owner, id)); len(got) != 1 || got[0]["title"] != "새 결과" {
				t.Errorf("after the second try: %v", got)
			}
			w.call(w.owner, "DELETE", w.path(id), nil, 200)
		})
	}

	t.Run("a try that breaks", func(t *testing.T) {
		w := w.in(t)
		/* The voice memo is heard, then the clock breaks. */
		w.stt.set(func() (int, string) { broken.Store(true); return 200, `{"text":"지어낸 말","duration":2}` })
		defer broken.Store(false)
		var last string
		for range extract.Running + 1 {
			broken.Store(false)
			last = data(w.submit(w.owner, "audio", testWAV(16000, 64), "", "", 202))["id"].(string)
			if got := w.settled(w.owner, last); got["status"] != "FAILED" || got["failCode"] != "CLAUDE_FAILED" || got["retryYn"] != "Y" {
				t.Fatalf("broken try: %v", got)
			}
		}
		broken.Store(false)
		w.stt.answer(200, `{"text":"지어낸 말","duration":2}`)
		w.claude.answer(200, claudeSays(found(nil)))
		w.call(w.owner, "POST", w.path(last, "retry"), nil, 202)
		if got := w.settled(w.owner, last); got["status"] != "READY" || len(itemsOf(got)) != 1 {
			t.Errorf("the next try: %v", got)
		}
	})
}

// TestIntegrationExtractionLockOrder: the withdrawal cleanup takes the locks in the order saving a
// candidate does. While a save holds the extraction, the cleanup waits for it and holds no calendar.
func TestIntegrationExtractionLockOrder(t *testing.T) {
	w := newExtractWorld(t, "myworld_plan_it_extract_locks", nil)
	id, _ := w.ready("저장하는 중")
	tx, err := w.pool.Begin(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(w.ctx) }()
	if _, err := tx.Exec(w.ctx, `SELECT id FROM pl_event_extractions WHERE id = $1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- w.services.Cleanup.RemoveUser(w.ctx, w.owner.ID) }()
	waitFor(t, func() bool { return lockWaiters(w.ctx, w.pool) == 1 }, "the cleanup waits for the extraction")
	if _, err := tx.Exec(w.ctx, `SELECT id FROM pl_calendars WHERE id = $1 FOR UPDATE NOWAIT`, w.calendarID); err != nil {
		t.Fatalf("the cleanup holds the calendar already: %v", err)
	}
	if err := tx.Commit(w.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if w.count(`SELECT count(*) FROM pl_event_extractions`) != 0 || w.count(`SELECT count(*) FROM pl_event_extraction_items`) != 0 || w.files() != 0 {
		t.Error("the withdrawal left something of the extractions")
	}
}
