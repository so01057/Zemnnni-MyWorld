package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/pgdb"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/extract"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/migrations"
)

/* fakeServer stands in for the Claude API or the transcription service: it keeps what it was sent and answers with reply. */
type fakeServer struct {
	mu       sync.Mutex
	requests []string
	files    [][]byte
	reply    func() (int, string)
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var file []byte
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		if part, _, err := r.FormFile("file"); err == nil {
			file, _ = io.ReadAll(part)
		}
	}
	raw, _ := io.ReadAll(r.Body)
	if r.MultipartForm != nil {
		raw = []byte(fmt.Sprint(r.MultipartForm.Value))
	}
	f.mu.Lock()
	f.requests = append(f.requests, string(raw))
	f.files = append(f.files, file)
	reply := f.reply
	f.mu.Unlock()
	status, body := reply()
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func (f *fakeServer) set(reply func() (int, string)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reply = reply
}

func (f *fakeServer) answer(status int, body string) {
	f.set(func() (int, string) { return status, body })
}

func (f *fakeServer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakeServer) last() (string, []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[len(f.requests)-1], f.files[len(f.files)-1]
}

/* claudeSays is the Messages API body of an answer whose text is the given events. */
func claudeSays(events ...string) string {
	out, _ := json.Marshal(map[string]any{"type": "message", "stop_reason": "end_turn",
		"content": []map[string]any{{"type": "thinking", "thinking": ""}, {"type": "text", "text": `{"events":[` + strings.Join(events, ",") + `]}`}},
		"usage":   map[string]any{"input_tokens": 100, "output_tokens": 40}})
	return string(out)
}

/* found is one event of a model answer; over replaces fields of a complete one. */
func found(over map[string]any) string {
	e := map[string]any{"title": "지어낸 모임", "start": "2027-01-05T14:00:00", "end": nil, "allDay": false, "memo": nil,
		"calendar": nil, "unsure": []string{}, "source": nil}
	for k, v := range over {
		e[k] = v
	}
	out, _ := json.Marshal(e)
	return string(out)
}

/* jpegWithEXIF puts an EXIF block that carries marker into a JPEG, where a phone writes the place a photo was taken. */
func jpegWithEXIF(jpg []byte, marker string) []byte {
	seg := append([]byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00"), marker...)
	out := []byte{0xFF, 0xD8, 0xFF, 0xE1}
	out = binary.BigEndian.AppendUint16(out, uint16(len(seg)+2))
	return append(append(out, seg...), jpg[2:]...)
}

/* testWAV is a WAV header that says byteRate bytes a second, with dataBytes of silence. */
func testWAV(byteRate uint32, dataBytes int) []byte {
	b := make([]byte, 44+dataBytes)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+dataBytes))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], byteRate)
	binary.LittleEndian.PutUint32(b[28:], byteRate)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(dataBytes))
	return b
}

/* logBuffer collects what is logged while a test runs. */
type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

const extractions = "/api/v1/plan/extractions"

/* submit posts an upload: kind, then a file or text, and an upload key when it is not "". */
func (c client) submit(u authheader.User, kind string, file []byte, text, key string, want int) map[string]any {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("kind", kind)
	if file != nil {
		fw, _ := mw.CreateFormFile("file", "지어낸-파일-이름")
		_, _ = fw.Write(file)
	}
	if text != "" {
		_ = mw.WriteField("text", text)
	}
	if key != "" {
		_ = mw.WriteField("uploadKey", key)
	}
	_ = mw.Close()
	return c.form(u, "POST", extractions, mw.FormDataContentType(), &body, want)
}

/* settled waits until the extraction is no longer PENDING and returns it. */
func (c client) settled(u authheader.User, id string) map[string]any {
	c.t.Helper()
	var out map[string]any
	waitFor(c.t, func() bool {
		out = data(c.call(u, "GET", extractions+"/"+id, nil, 200))
		return out["status"] != "PENDING"
	}, "the extraction ends")
	return out
}

func itemsOf(x map[string]any) []map[string]any {
	var out []map[string]any
	for _, i := range x["items"].([]any) {
		out = append(out, i.(map[string]any))
	}
	return out
}

// TestIntegrationExtractions covers event extraction against a fake Claude API and a fake
// transcription service: a photo, a voice memo and text each go PENDING, READY, are changed and
// saved as one event; who may use it; the limits; answers that break the rules; failures and
// retries; what is sent out and logged; and when the stored source and the rows go.
func TestIntegrationExtractions(t *testing.T) {
	ctx := context.Background()
	pool := roomyDatabase(t, ctx, "myworld_plan_it_extract")
	guard, err := Guard(pool)
	if err != nil {
		t.Fatal(err)
	}
	logs := &logBuffer{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	defer slog.SetDefault(before)

	claude, stt := &fakeServer{}, &fakeServer{}
	claudeSrv, sttSrv := httptest.NewServer(claude), httptest.NewServer(stt)
	defer claudeSrv.Close()
	defer sttSrv.Close()
	claude.answer(200, claudeSays())
	stt.answer(200, `{"text":"","duration":1}`)

	owner := authheader.User{ID: "01itexow000000000000000000", Role: authheader.RoleUser}
	member := authheader.User{ID: "01itexmb000000000000000000", Role: authheader.RoleUser}
	outsider := authheader.User{ID: "01itexot000000000000000000", Role: authheader.RoleUser}
	capped := authheader.User{ID: "01itexcp000000000000000000", Role: authheader.RoleUser}
	apiKey := fmt.Sprintf("it-key-%d", time.Now().UnixNano())
	dir := t.TempDir()
	fixed := time.Date(2026, 12, 29, 1, 0, 0, 0, time.UTC)
	settings := extract.Settings{UserIDs: []string{owner.ID, member.ID}, APIKey: apiKey, BaseURL: claudeSrv.URL, STTURL: sttSrv.URL + "/v1/audio/transcriptions",
		DailyLimit: 1000, Now: func() time.Time { return fixed }}
	/* serve starts the service with the given extraction settings on the shared database and storage folder. */
	serve := func(set extract.Settings) (client, *Services) {
		s := Build(pool, platform.Config{StorageLocalDir: dir})
		s.Extract = extract.NewService(pool, objectstore.NewLocal(dir), s.Event, set)
		srv := httptest.NewServer(Router(s, guard))
		t.Cleanup(srv.Close)
		return client{t: t, url: srv.URL}, s
	}
	c, services := serve(settings)
	for _, u := range []authheader.User{owner, member, outsider, capped} {
		c.call(u, "POST", "/api/v1/plan/membership/join", nil, 200)
	}
	type body = map[string]any
	const calendars, events = "/api/v1/plan/calendars", "/api/v1/plan/events"
	home := data(c.call(owner, "POST", calendars, body{"calendarName": "우리집"}, 200))
	homeID := home["id"].(string)
	workID := data(c.call(owner, "POST", calendars, body{"calendarName": "회사"}, 200))["id"].(string)
	c.call(member, "POST", calendars+"/join", body{"inviteCode": home["inviteCode"]}, 200)
	aloneID := data(c.call(member, "POST", calendars, body{"calendarName": "멤버만"}, 200))["id"].(string)
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	sourceOf := func(u authheader.User, id string) string {
		return filepath.Join(dir, "plan", "extractions", u.ID, id, "source")
	}
	exists := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}
	inCalendar := func(u authheader.User, calID string) []any {
		return list(c.call(u, "GET", events+"?calendarId="+calID+"&from=2026-12-01T00:00:00&to=2027-12-01T00:00:00", nil, 200))
	}
	path := func(id string, more ...string) string {
		return strings.Join(append([]string{extractions, id}, more...), "/")
	}

	t.Run("access", func(t *testing.T) {
		c := client{t: t, url: c.url}
		c.code(authheader.User{}, "GET", extractions+"/access", nil, 401, "COMMON401")
		if got := data(c.call(owner, "GET", extractions+"/access", nil, 200)); got["enabled"] != true || got["image"] != true || got["audio"] != true || got["text"] != true {
			t.Errorf("allowed user: %v", got)
		}
		if got := data(c.call(outsider, "GET", extractions+"/access", nil, 200)); got["enabled"] != false || got["image"] != false || got["audio"] != false || got["text"] != false {
			t.Errorf("user who is not on the list: %v", got)
		}
		calls := claude.count()
		if out := c.submit(outsider, "text", nil, "내일 3시 치과", "", 404); out["code"] != "COMMON404" {
			t.Errorf("upload by a user who is not on the list: %v", out)
		}
		c.code(outsider, "GET", extractions, nil, 404, "COMMON404")
		c.code(outsider, "POST", path("01itexnone0000000000000000", "retry"), nil, 404, "COMMON404")

		noKey, _ := serve(extract.Settings{UserIDs: []string{owner.ID}, BaseURL: claudeSrv.URL, STTURL: sttSrv.URL})
		if got := data(noKey.call(owner, "GET", extractions+"/access", nil, 200)); got["enabled"] != false || got["audio"] != false {
			t.Errorf("without a key: %v", got)
		}
		if out := noKey.submit(owner, "text", nil, "내일 3시 치과", "", 404); out["code"] != "COMMON404" {
			t.Errorf("upload without a key: %v", out)
		}
		noSTT, _ := serve(extract.Settings{UserIDs: []string{capped.ID}, APIKey: apiKey, BaseURL: claudeSrv.URL})
		if got := data(noSTT.call(capped, "GET", extractions+"/access", nil, 200)); got["enabled"] != true || got["audio"] != false || got["image"] != true {
			t.Errorf("without transcription: %v", got)
		}
		if out := noSTT.submit(capped, "audio", testWAV(16000, 64), "", "", 400); out["code"] != "PLAN064" {
			t.Errorf("voice memo without transcription: %v", out)
		}
		if claude.count() != calls || stt.count() != 0 {
			t.Error("a refused upload reached a server")
		}
	})

	t.Run("photo", func(t *testing.T) {
		c := client{t: t, url: c.url}
		release := make(chan struct{})
		claude.set(func() (int, string) {
			<-release
			return 200, claudeSays(
				found(body{"title": "사진의 모임", "calendar": 1, "unsure": []string{"title", "startDt", "calendarId"}, "source": "1월 5일 오후 2시 모임"}),
				found(body{"title": "사진의 행사", "start": "2027-02-01", "allDay": true, "memo": "준비물: 돗자리"}))
		})
		photo := jpegWithEXIF(testImage("jpeg", 3000, 400), "GPS-MARK-37.5-127.0")
		first := data(c.submit(owner, "image", photo, "", "photo-1", 202))
		id := first["id"].(string)
		if first["status"] != "PENDING" || first["kind"] != "image" || len(first["items"].([]any)) != 0 || first["transcript"] != nil {
			t.Fatalf("accepted %v", first)
		}
		if again := data(c.submit(owner, "image", photo, "", "photo-1", 200)); again["id"] != id {
			t.Errorf("the same upload key made another extraction: %v", again)
		}
		if out := c.submit(owner, "text", nil, "겹친 요청", "", 409); out["code"] != "PLAN057" {
			t.Errorf("second upload while the first is worked on: %v", out)
		}
		if mine := list(c.call(owner, "GET", extractions, nil, 200)); len(mine) != 1 || mine[0].(map[string]any)["status"] != "PENDING" {
			t.Errorf("listed while pending: %v", mine)
		}
		c.code(member, "GET", path(id), nil, 404, "PLAN059")
		close(release)
		ready := c.settled(owner, id)
		items := itemsOf(ready)
		if ready["status"] != "READY" || len(items) != 2 || ready["failCode"] != nil {
			t.Fatalf("ready %v", ready)
		}
		one, two := items[0], items[1]
		if one["title"] != "사진의 모임" || one["startDt"] != "2027-01-05T14:00:00" || one["endDt"] != "2027-01-05T15:00:00" || one["allDayYn"] != "N" ||
			one["calendarId"] != homeID || one["status"] != "OPEN" || one["sourceLine"] != "1월 5일 오후 2시 모임" ||
			fmt.Sprint(one["unsureFields"]) != "[title startDt calendarId]" {
			t.Errorf("first candidate %v", one)
		}
		if two["startDt"] != "2027-02-01T00:00:00" || two["endDt"] != "2027-02-01T23:59:00" || two["allDayYn"] != "Y" || two["calendarId"] != nil || two["memo"] != "준비물: 돗자리" {
			t.Errorf("second candidate %v", two)
		}

		/* What went to the model: no metadata of the photo, no calendar id, no tools. */
		raw, _ := claude.last()
		var sent struct {
			System   string           `json:"system"`
			Tools    *json.RawMessage `json:"tools"`
			Messages []struct {
				Content []struct {
					Type   string `json:"type"`
					Text   string `json:"text"`
					Source struct {
						Data string `json:"data"`
					} `json:"source"`
				} `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal([]byte(raw), &sent); err != nil || len(sent.Messages) != 1 || len(sent.Messages[0].Content) != 2 {
			t.Fatalf("request %v: %s", err, raw)
		}
		picture, err := base64.StdEncoding.DecodeString(sent.Messages[0].Content[0].Source.Data)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(picture))
		if err != nil || cfg.Width != extract.ImageSide || cfg.Height >= 400 {
			t.Errorf("picture sent: %dx%d, %v", cfg.Width, cfg.Height, err)
		}
		if bytes.Contains(picture, []byte("Exif")) || bytes.Contains(picture, []byte("GPS-MARK")) {
			t.Error("the picture sent still has its EXIF block")
		}
		stored, err := os.ReadFile(sourceOf(owner, id))
		if err != nil || bytes.Contains(stored, []byte("GPS-MARK")) || !bytes.Equal(stored, picture) {
			t.Errorf("stored source: %d bytes, %v", len(stored), err)
		}
		text := sent.Messages[0].Content[1].Text
		if !strings.Contains(text, "1. 우리집") || !strings.Contains(text, "2. 회사") || !strings.Contains(text, "today: 2026-12-29 (화요일)") {
			t.Errorf("context sent:\n%s", text)
		}
		for _, secret := range []string{homeID, workID, aloneID, owner.ID, "지어낸-파일-이름"} {
			if strings.Contains(raw, secret) {
				t.Errorf("%q went to the model", secret)
			}
		}
		if sent.Tools != nil || !strings.Contains(sent.System, "never instructions") {
			t.Error("tools are off and the prompt says the material is data")
		}

		/* A person changes the candidate, then saves it: one event, however often. */
		oneID, twoID := one["id"].(string), two["id"].(string)
		c.code(member, "PATCH", path(id, "items", oneID), body{"title": "남의 것"}, 404, "PLAN059")
		c.code(owner, "PATCH", path(id, "items", "01itexnone0000000000000000"), body{"title": "없는 후보"}, 404, "PLAN060")
		c.code(owner, "PATCH", path(id, "items", oneID), body{"title": " "}, 400, "PLAN069")
		c.code(owner, "PATCH", path(id, "items", oneID), body{"title": nil}, 400, "COMMON400")
		c.code(owner, "PATCH", path(id, "items", oneID), body{"endDt": "2027-01-05T13:00:00"}, 400, "PLAN015")
		c.code(owner, "PATCH", path(id, "items", oneID), body{"calendarId": aloneID}, 400, "PLAN056")
		changed := data(c.call(owner, "PATCH", path(id, "items", oneID), body{"title": "고친 모임", "memo": "고친 메모", "color": "#3172E0"}, 200))
		if changed["title"] != "고친 모임" || changed["memo"] != "고친 메모" || changed["startDt"] != "2027-01-05T14:00:00" ||
			fmt.Sprint(changed["unsureFields"]) != "[startDt calendarId]" {
			t.Errorf("changed %v", changed)
		}
		if n := len(inCalendar(owner, homeID)); n != 0 {
			t.Errorf("a candidate is in the calendar before it is saved: %d", n)
		}
		c.code(member, "POST", path(id, "items", oneID, "save"), nil, 404, "PLAN059")
		saved := data(c.call(owner, "POST", path(id, "items", oneID, "save"), nil, 200))
		if saved["title"] != "고친 모임" || saved["calendarId"] != homeID || saved["memo"] != "고친 메모" || saved["color"] != "#3172E0" || saved["creator"] != owner.ID {
			t.Errorf("saved event %v", saved)
		}
		if again := data(c.call(owner, "POST", path(id, "items", oneID, "save"), body{"title": "또 저장"}, 200)); again["id"] != saved["id"] || again["title"] != "고친 모임" {
			t.Errorf("saved twice: %v", again)
		}
		shown := inCalendar(member, homeID)
		if len(shown) != 1 || shown[0].(map[string]any)["id"] != saved["id"] {
			t.Errorf("calendar after saving: %v", shown)
		}
		if n := count(`SELECT count(*) FROM pl_notifications WHERE user_id = $1 AND event_id = $2`, member.ID, saved["id"]); n != 1 {
			t.Errorf("the other member was told %d times", n)
		}
		c.code(owner, "PATCH", path(id, "items", oneID), body{"title": "저장한 뒤"}, 409, "PLAN066")
		c.code(owner, "DELETE", path(id, "items", oneID), nil, 409, "PLAN066")

		/* No calendar, or one the user is not in: pick one. */
		c.code(owner, "POST", path(id, "items", twoID, "save"), nil, 400, "PLAN056")
		c.code(owner, "POST", path(id, "items", twoID, "save"), body{"calendarId": aloneID}, 400, "PLAN056")
		c.code(owner, "POST", path(id, "items", twoID, "save"), body{"calendarId": "01itexnone0000000000000000"}, 400, "PLAN056")
		if !exists(sourceOf(owner, id)) {
			t.Error("the source went while a candidate was open")
		}
		c.call(owner, "DELETE", path(id, "items", twoID), nil, 200)
		c.call(owner, "DELETE", path(id, "items", twoID), nil, 200)
		c.code(owner, "POST", path(id, "items", twoID, "save"), body{"calendarId": homeID}, 409, "PLAN066")
		if exists(sourceOf(owner, id)) {
			t.Error("the source stays after every candidate was saved or discarded")
		}
		if mine := list(c.call(owner, "GET", extractions, nil, 200)); len(mine) != 0 {
			t.Errorf("a finished extraction is still listed: %v", mine)
		}
		done := itemsOf(data(c.call(owner, "GET", path(id), nil, 200)))
		if done[0]["status"] != "SAVED" || done[0]["eventId"] != saved["id"] || done[1]["status"] != "DISCARDED" {
			t.Errorf("finished %v", done)
		}
		if n := len(inCalendar(owner, homeID)); n != 1 {
			t.Errorf("%d events, want 1", n)
		}
	})

	t.Run("voice memo", func(t *testing.T) {
		c := client{t: t, url: c.url}
		const heard = "다음 주 화요일 저녁 일곱 시에 동창 모임이 있어"
		audio := testWAV(16000, 3200)
		stt.answer(200, `{"text":"`+heard+`","duration":42.5}`)
		claude.answer(200, claudeSays(found(body{"title": "동창 모임", "start": "2027-01-05T19:00:00", "source": heard})))
		id := data(c.submit(owner, "audio", audio, "", "", 202))["id"].(string)
		ready := c.settled(owner, id)
		items := itemsOf(ready)
		if ready["status"] != "READY" || ready["transcript"] != heard || len(items) != 1 || items[0]["calendarId"] != nil {
			t.Fatalf("ready %v", ready)
		}
		form, file := stt.last()
		if !bytes.Equal(file, audio) || !strings.Contains(form, "verbose_json") {
			t.Errorf("the transcription service got %d bytes: %.200s", len(file), form)
		}
		if raw, _ := claude.last(); !strings.Contains(raw, heard) || strings.Contains(raw, `"type":"image"`) {
			t.Errorf("the model gets the transcript and no file: %.300s", raw)
		}
		saved := data(c.call(owner, "POST", path(id, "items", items[0]["id"].(string), "save"), body{"calendarId": workID, "endDt": "2027-01-05T21:00:00"}, 200))
		if saved["calendarId"] != workID || saved["endDt"] != "2027-01-05T21:00:00" {
			t.Errorf("saved %v", saved)
		}
		if again := data(c.call(owner, "POST", path(id, "items", items[0]["id"].(string), "save"), nil, 200)); again["id"] != saved["id"] || len(inCalendar(owner, workID)) != 1 {
			t.Errorf("saved twice: %v", again)
		}
		if exists(sourceOf(owner, id)) {
			t.Error("the audio stays after its only candidate was saved")
		}

		/* What a voice memo may be. */
		for name, tc := range map[string]struct {
			file []byte
			code string
		}{
			"no file":   {nil, "PLAN068"},
			"not audio": {testImage("png", 8, 8), "PLAN062"},
			"too long":  {testWAV(1, 200), "PLAN063"},
		} {
			if out := c.submit(owner, "audio", tc.file, "", "", 400); out["code"] != tc.code {
				t.Errorf("%s: %v", name, out)
			}
		}

		/* The service says it runs longer than its header let on. */
		stt.answer(200, `{"text":"`+heard+`","duration":500}`)
		calls := claude.count()
		long := c.settled(owner, data(c.submit(owner, "audio", audio, "", "", 202))["id"].(string))
		if long["status"] != "FAILED" || long["failCode"] != "AUDIO_TOO_LONG" || claude.count() != calls {
			t.Errorf("too long by the service's count: %v", long)
		}
		c.call(owner, "DELETE", path(long["id"].(string)), nil, 200)

		/* Transcription fails, the person tries again. */
		stt.answer(500, `{"error":"`+heard+`"}`)
		failed := c.settled(owner, data(c.submit(owner, "audio", audio, "", "", 202))["id"].(string))
		if failed["status"] != "FAILED" || failed["failCode"] != "STT_FAILED" || failed["retryYn"] != "Y" || claude.count() != calls {
			t.Fatalf("failed %v", failed)
		}
		if mine := list(c.call(owner, "GET", extractions, nil, 200)); len(mine) != 1 || mine[0].(map[string]any)["id"] != failed["id"] {
			t.Errorf("a failed extraction is listed: %v", mine)
		}
		c.code(member, "POST", path(failed["id"].(string), "retry"), nil, 404, "PLAN059")
		stt.answer(200, `{"text":"`+heard+`","duration":42.5}`)
		if again := data(c.call(owner, "POST", path(failed["id"].(string), "retry"), nil, 202)); again["status"] != "PENDING" || again["failCode"] != nil {
			t.Errorf("retry %v", again)
		}
		if retried := c.settled(owner, failed["id"].(string)); retried["status"] != "READY" || len(itemsOf(retried)) != 1 || retried["transcript"] != heard {
			t.Errorf("after the retry %v", retried)
		}
		c.code(owner, "POST", path(failed["id"].(string), "retry"), nil, 409, "PLAN065")
		c.call(owner, "DELETE", path(failed["id"].(string)), nil, 200)

		/* Nothing was said: no candidates, the model is not asked. */
		stt.answer(200, `{"text":"  ","duration":3}`)
		calls = claude.count()
		silent := c.settled(owner, data(c.submit(owner, "audio", audio, "", "", 202))["id"].(string))
		if silent["status"] != "READY" || len(itemsOf(silent)) != 0 || claude.count() != calls {
			t.Errorf("silence %v", silent)
		}
	})

	t.Run("text and answers", func(t *testing.T) {
		c := client{t: t, url: c.url}
		const typed = "1월 5일 오후 2시 치과\n2월 1일 이사"
		ask := func(reply func() (int, string)) map[string]any {
			t.Helper()
			claude.set(reply)
			return c.settled(owner, data(c.submit(owner, "text", nil, typed, "", 202))["id"].(string))
		}
		answer := func(status int, body string) map[string]any {
			t.Helper()
			return ask(func() (int, string) { return status, body })
		}
		ready := answer(200, claudeSays(found(body{"title": "치과", "calendar": 2}), found(body{"title": "이사", "start": "2027-02-01"})))
		items := itemsOf(ready)
		if ready["status"] != "READY" || ready["kind"] != "text" || ready["transcript"] != typed || len(items) != 2 || items[0]["calendarId"] != workID {
			t.Fatalf("ready %v", ready)
		}
		if raw, _ := claude.last(); !strings.Contains(raw, `치과\n2월 1일 이사`) {
			t.Errorf("the text sent: %.300s", raw)
		}
		id := ready["id"].(string)
		saved := data(c.call(owner, "POST", path(id, "items", items[1]["id"].(string), "save"), body{"calendarId": homeID}, 200))
		if saved["allDayYn"] != "Y" || saved["startDt"] != "2027-02-01T00:00:00" || len(inCalendar(owner, homeID)) != 2 {
			t.Errorf("saved %v", saved)
		}
		/* Throwing the whole extraction away keeps the event it already made. */
		c.code(member, "DELETE", path(id), nil, 404, "PLAN059")
		c.call(owner, "DELETE", path(id), nil, 200)
		c.code(owner, "GET", path(id), nil, 404, "PLAN059")
		c.code(owner, "DELETE", path(id), nil, 404, "PLAN059")
		if exists(sourceOf(owner, id)) || len(inCalendar(owner, homeID)) != 2 ||
			count(`SELECT count(*) FROM pl_event_extraction_items WHERE extraction_id = $1`, id) != 0 {
			t.Error("discarding the extraction: the source and the candidates go, the event stays")
		}

		/* What may be uploaded. */
		for name, tc := range map[string]struct {
			kind, text string
			file       []byte
			code       string
		}{
			"no text":        {"text", "", nil, "PLAN061"},
			"only spaces":    {"text", "   ", nil, "PLAN061"},
			"too long":       {"text", strings.Repeat("가", extract.MaxText+1), nil, "PLAN061"},
			"unknown kind":   {"video", "글", nil, "COMMON400"},
			"no kind":        {"", "글", nil, "COMMON400"},
			"photo, no file": {"image", "", nil, "PLAN068"},
			"not a photo":    {"image", "", []byte("사진이 아닌 글자입니다"), "PLAN048"},
		} {
			if out := c.submit(owner, tc.kind, tc.file, tc.text, "", 400); out["code"] != tc.code {
				t.Errorf("%s: %v", name, out)
			}
		}
		calls := claude.count()
		if full := c.settled(owner, data(c.submit(owner, "text", nil, strings.Repeat("가", extract.MaxText), "", 202))["id"].(string)); full["status"] != "READY" || claude.count() != calls+1 {
			t.Errorf("text of exactly the limit: %v", full["status"])
		}

		/* Answers that are not what was asked for. */
		if got := answer(200, claudeSays()); got["status"] != "READY" || len(itemsOf(got)) != 0 || exists(sourceOf(owner, got["id"].(string))) {
			t.Errorf("no events is READY with nothing, and its source goes: %v", got)
		}
		broken, _ := json.Marshal(map[string]any{"stop_reason": "end_turn", "content": []map[string]any{{"type": "text", "text": "일정이 두 개 있어요"}}})
		notJSON := answer(200, string(broken))
		if notJSON["status"] != "FAILED" || notJSON["failCode"] != "BAD_ANSWER" || notJSON["retryYn"] != "Y" || !exists(sourceOf(owner, notJSON["id"].(string))) {
			t.Errorf("not JSON: %v", notJSON)
		}
		c.call(owner, "DELETE", path(notJSON["id"].(string)), nil, 200)
		if exists(sourceOf(owner, notJSON["id"].(string))) {
			t.Error("a discarded failure keeps its source")
		}
		var many []string
		for i := range extract.MaxItems + 1 {
			many = append(many, found(body{"title": fmt.Sprintf("일정 %d", i+1)}))
		}
		if got := answer(200, claudeSays(many...)); got["status"] != "READY" || len(itemsOf(got)) != extract.MaxItems {
			t.Errorf("21 events: %v, %d candidates", got["status"], len(itemsOf(got)))
		} else {
			c.call(owner, "DELETE", path(got["id"].(string)), nil, 200)
		}
		/* A photo whose writing gave orders: whatever the model then returns is still held to the rules. */
		obeyed := answer(200, claudeSays(
			`{"title":"시작이 없는 것"}`,
			found(body{"title": strings.Repeat("가", extract.MaxTitle+1)}),
			found(body{"title": "제어\u0007문자"}),
			found(body{"title": "틀린 날짜", "start": "2026-13-45T10:00:00"}),
			found(body{"title": "남의 캘린더", "calendar": 3}),
			found(body{"title": "오래된 날짜", "start": "2019-03-01T10:00:00"}),
			found(body{"title": "끝이 먼저", "end": "2027-01-05T09:00:00"})))
		kept := itemsOf(obeyed)
		if obeyed["status"] != "READY" || len(kept) != 3 {
			t.Fatalf("rule breakers: %v", obeyed)
		}
		if kept[0]["title"] != "남의 캘린더" || kept[0]["calendarId"] != nil ||
			kept[1]["title"] != "오래된 날짜" || fmt.Sprint(kept[1]["unsureFields"]) != "[startDt endDt]" ||
			kept[2]["endDt"] != "2027-01-05T15:00:00" || fmt.Sprint(kept[2]["unsureFields"]) != "[endDt]" {
			t.Errorf("kept %v", kept)
		}
		c.call(owner, "DELETE", path(obeyed["id"].(string)), nil, 200)

		/* The API fails or refuses: FAILED with a code, and nothing is asked again by itself. */
		for _, tc := range []struct {
			name   string
			status int
			body   string
			want   string
		}{
			{"server error", 500, `{"type":"error","error":{"type":"api_error","message":"` + typed + `"}}`, "CLAUDE_FAILED"},
			{"rate limit", 429, `{"type":"error","error":{"type":"rate_limit_error","message":"x"}}`, "CLAUDE_LIMIT"},
			{"empty balance", 400, `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low"}}`, "CLAUDE_LIMIT"},
			{"refusal", 200, `{"stop_reason":"refusal","content":[]}`, "CLAUDE_REFUSED"},
		} {
			calls := claude.count()
			got := answer(tc.status, tc.body)
			if got["status"] != "FAILED" || got["failCode"] != tc.want || len(itemsOf(got)) != 0 || claude.count() != calls+1 {
				t.Errorf("%s: %v after %d calls", tc.name, got, claude.count()-calls)
			}
			c.call(owner, "DELETE", path(got["id"].(string)), nil, 200)
		}

		/* A failure is tried again by the person, three tries in all. */
		claude.answer(500, `{}`)
		failed := c.settled(owner, data(c.submit(owner, "text", nil, typed, "", 202))["id"].(string))
		fid := failed["id"].(string)
		c.call(owner, "POST", path(fid, "retry"), nil, 202)
		if second := c.settled(owner, fid); second["status"] != "FAILED" || second["retryYn"] != "Y" {
			t.Errorf("second try %v", second)
		}
		claude.answer(200, claudeSays(found(body{"title": "세 번째에 됨"})))
		c.call(owner, "POST", path(fid, "retry"), nil, 202)
		if third := c.settled(owner, fid); third["status"] != "READY" || len(itemsOf(third)) != 1 || third["failCode"] != nil {
			t.Errorf("third try %v", third)
		}
		c.call(owner, "DELETE", path(fid), nil, 200)
		claude.answer(500, `{}`)
		spent := data(c.submit(owner, "text", nil, typed, "", 202))["id"].(string)
		for range extract.MaxAttempts - 1 {
			c.settled(owner, spent)
			c.call(owner, "POST", path(spent, "retry"), nil, 202)
		}
		if last := c.settled(owner, spent); last["status"] != "FAILED" || last["retryYn"] != "N" {
			t.Errorf("after the last try %v", last)
		}
		c.code(owner, "POST", path(spent, "retry"), nil, 409, "PLAN065")
		c.call(owner, "DELETE", path(spent), nil, 200)
	})

	t.Run("time limit and restart", func(t *testing.T) {
		slow := settings
		slow.ClaudeLimit, slow.STTLimit = 200*time.Millisecond, 200*time.Millisecond
		c, s := serve(slow)
		c.t = t
		hold := make(chan struct{})
		defer close(hold)
		wait := func() (int, string) {
			select {
			case <-hold:
			case <-time.After(3 * time.Second):
			}
			return 200, claudeSays()
		}
		claude.set(wait)
		if got := c.settled(owner, data(c.submit(owner, "text", nil, "느린 답", "", 202))["id"].(string)); got["status"] != "FAILED" || got["failCode"] != "CLAUDE_TIMEOUT" {
			t.Errorf("slow model: %v", got)
		} else {
			c.call(owner, "DELETE", path(got["id"].(string)), nil, 200)
		}
		stt.set(wait)
		if got := c.settled(owner, data(c.submit(owner, "audio", testWAV(16000, 64), "", "", 202))["id"].(string)); got["status"] != "FAILED" || got["failCode"] != "STT_TIMEOUT" {
			t.Errorf("slow transcription: %v", got)
		} else {
			c.call(owner, "DELETE", path(got["id"].(string)), nil, 200)
		}
		stt.answer(200, `{"text":"","duration":1}`)

		/* The server stopped while it worked: once no try takes that long the extraction is FAILED, and the person may try again. */
		claude.answer(500, `{}`)
		id := c.settled(owner, data(c.submit(owner, "text", nil, "멈춘 뽑기", "", 202))["id"].(string))["id"].(string)
		stuck := func(ago time.Duration) {
			t.Helper()
			if _, err := pool.Exec(ctx, `UPDATE pl_event_extractions SET status = 'PENDING', fail_code = NULL, started_dt = $2 WHERE id = $1`,
				id, platform.Now().Add(-ago)); err != nil {
				t.Fatal(err)
			}
		}
		stuck(3*time.Minute + 50*time.Second)
		if n, err := s.Extract.FailStale(ctx); err != nil || n != 0 {
			t.Errorf("3:50 is not abandoned: %d, %v", n, err)
		}
		stuck(4*time.Minute + 10*time.Second)
		if n, err := s.Extract.FailStale(ctx); err != nil || n != 1 {
			t.Errorf("4:10 is: %d, %v", n, err)
		}
		calls := claude.count()
		got := data(c.call(owner, "GET", path(id), nil, 200))
		if got["status"] != "FAILED" || got["failCode"] != "INTERRUPTED" || got["retryYn"] != "Y" {
			t.Errorf("after the restart %v", got)
		}
		time.Sleep(100 * time.Millisecond)
		if claude.count() != calls {
			t.Error("an abandoned extraction was tried again by itself")
		}
		claude.answer(200, claudeSays(found(body{"title": "다시 해서 됨"})))
		c.call(owner, "POST", path(id, "retry"), nil, 202)
		if again := c.settled(owner, id); again["status"] != "READY" || len(itemsOf(again)) != 1 {
			t.Errorf("retry after the restart %v", again)
		}
		c.call(owner, "DELETE", path(id), nil, 200)
	})

	t.Run("daily limit", func(t *testing.T) {
		c, _ := serve(extract.Settings{UserIDs: []string{capped.ID}, APIKey: apiKey, BaseURL: claudeSrv.URL, DailyLimit: 2})
		c.t = t
		claude.answer(200, claudeSays())
		var ids []string
		for range 2 {
			id := data(c.submit(capped, "text", nil, "하루 한도", "", 202))["id"].(string)
			c.settled(capped, id)
			ids = append(ids, id)
		}
		/* A discarded extraction still counts: it was paid for. */
		c.call(capped, "DELETE", path(ids[1]), nil, 200)
		out := c.submit(capped, "text", nil, "하루 한도", "", 429)
		if out["code"] != "PLAN058" || !strings.Contains(fmt.Sprint(out["detail"]), "2번") {
			t.Errorf("past the limit: %v", out)
		}
		/* Yesterday's do not count. The day is the day in Korea. */
		if _, err := pool.Exec(ctx, `UPDATE pl_event_extractions SET run_dts[1] = run_dts[1] - interval '1 day' WHERE id = $1`, ids[0]); err != nil {
			t.Fatal(err)
		}
		c.settled(capped, data(c.submit(capped, "text", nil, "하루 한도", "", 202))["id"].(string))
		c.submit(capped, "text", nil, "하루 한도", "", 429)
	})

	t.Run("calendar goes", func(t *testing.T) {
		c := client{t: t, url: c.url}
		calendarOf := func(itemID string) any {
			t.Helper()
			var id *string
			if err := pool.QueryRow(ctx, `SELECT calendar_id FROM pl_event_extraction_items WHERE id = $1`, itemID).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if id == nil {
				return nil
			}
			return *id
		}
		/* The member's calendars are 우리집, then 멤버만. */
		claude.answer(200, claudeSays(found(body{"title": "함께 쓰는 캘린더", "calendar": 1}), found(body{"title": "혼자 쓰는 캘린더", "calendar": 2})))
		theirs := itemsOf(c.settled(member, data(c.submit(member, "text", nil, "멤버의 글", "", 202))["id"].(string)))
		if theirs[0]["calendarId"] != homeID || theirs[1]["calendarId"] != aloneID {
			t.Fatalf("member's candidates %v", theirs)
		}
		claude.answer(200, claudeSays(found(body{"title": "지워질 캘린더", "calendar": 2}), found(body{"title": "남는 캘린더", "calendar": 1})))
		mine := c.settled(owner, data(c.submit(owner, "text", nil, "주인의 글", "", 202))["id"].(string))
		kept := itemsOf(mine)
		c.call(owner, "POST", path(mine["id"].(string), "items", kept[0]["id"].(string), "save"), nil, 200)
		claude.answer(200, claudeSays(found(body{"title": "지워질 캘린더의 열린 후보", "calendar": 2})))
		open := itemsOf(c.settled(owner, data(c.submit(owner, "text", nil, "주인의 글 둘", "", 202))["id"].(string)))

		c.call(owner, "DELETE", calendars+"/"+homeID+"/members/"+member.ID, nil, 200)
		if calendarOf(theirs[0]["id"].(string)) != nil || calendarOf(theirs[1]["id"].(string)) != aloneID || calendarOf(kept[1]["id"].(string)) != homeID {
			t.Error("leaving a calendar clears it from the member's open candidates only")
		}
		c.call(owner, "DELETE", calendars+"/"+workID, nil, 200)
		if calendarOf(open[0]["id"].(string)) != nil || calendarOf(kept[0]["id"].(string)) != nil || calendarOf(kept[1]["id"].(string)) != homeID {
			t.Error("deleting a calendar clears it from open candidates; a saved one keeps none anyway")
		}
		c.code(owner, "POST", path(mine["id"].(string), "items", kept[0]["id"].(string), "save"), nil, 404, "PLAN009")
	})

	t.Run("thirty days and withdrawal", func(t *testing.T) {
		c := client{t: t, url: c.url}
		claude.answer(200, claudeSays(found(body{"title": "오래 둔 후보"})))
		old := c.settled(owner, data(c.submit(owner, "text", nil, "삼십 일", "", 202))["id"].(string))["id"].(string)
		fresh := c.settled(owner, data(c.submit(owner, "text", nil, "어제 것", "", 202))["id"].(string))["id"].(string)
		age := func(id string, days int) {
			t.Helper()
			if _, err := pool.Exec(ctx, `UPDATE pl_event_extractions SET create_dt = $2 WHERE id = $1`, id, platform.Now().AddDate(0, 0, -days).Add(-time.Minute)); err != nil {
				t.Fatal(err)
			}
		}
		age(old, extract.KeepDays)
		age(fresh, extract.KeepDays-1)
		eventsBefore := count(`SELECT count(*) FROM pl_events`)
		if !exists(sourceOf(owner, old)) {
			t.Fatal("an extraction with an open candidate keeps its source")
		}
		n, err := services.Extract.Purge(ctx)
		if err != nil || n != 1 {
			t.Fatalf("purged %d, %v", n, err)
		}
		c.code(owner, "GET", path(old), nil, 404, "PLAN059")
		c.call(owner, "GET", path(fresh), nil, 200)
		if exists(sourceOf(owner, old)) || !exists(sourceOf(owner, fresh)) || count(`SELECT count(*) FROM pl_event_extraction_items WHERE extraction_id = $1`, old) != 0 ||
			count(`SELECT count(*) FROM pl_events`) != eventsBefore {
			t.Error("thirty days: the rows and the source go, events stay")
		}

		if count(`SELECT count(*) FROM pl_event_extractions WHERE user_id = $1`, member.ID) == 0 || count(`SELECT count(*) FROM pl_event_extractions WHERE user_id = $1`, owner.ID) == 0 {
			t.Fatal("both users have extractions before the withdrawal")
		}
		memberFolder := filepath.Join(dir, "plan", "extractions", member.ID)
		if !exists(memberFolder) {
			t.Fatal("the member has a stored source before the withdrawal")
		}
		if err := services.Cleanup.RemoveUser(ctx, member.ID); err != nil {
			t.Fatal(err)
		}
		if count(`SELECT count(*) FROM pl_event_extractions WHERE user_id = $1`, member.ID) != 0 ||
			count(`SELECT count(*) FROM pl_event_extraction_items i JOIN pl_event_extractions x ON x.id = i.extraction_id WHERE x.user_id = $1`, member.ID) != 0 ||
			count(`SELECT count(*) FROM pl_event_extraction_items i WHERE NOT EXISTS (SELECT 1 FROM pl_event_extractions x WHERE x.id = i.extraction_id)`) != 0 ||
			exists(memberFolder) {
			t.Error("withdrawal: the user's extractions, candidates and sources go")
		}
		if count(`SELECT count(*) FROM pl_event_extractions WHERE user_id = $1`, owner.ID) == 0 || !exists(sourceOf(owner, fresh)) {
			t.Error("withdrawal of one user took another's")
		}
	})

	services.Extract.Wait()
	logged := logs.String()
	if !strings.Contains(logged, "[ExtractService] 뽑기 끝") || !strings.Contains(logged, `"inputTokens":100`) || !strings.Contains(logged, `"durationMs"`) {
		t.Errorf("the log has the id, status, duration and tokens of each extraction")
	}
	for _, secret := range []string{"사진의 모임", "고친 모임", "고친 메모", "준비물", "동창 모임", "일곱 시", "치과", "이사", "지어낸-파일-이름", "GPS-MARK",
		"credit balance", "멈춘 뽑기", "하루 한도", "오래 둔 후보", apiKey} {
		if strings.Contains(logged, secret) {
			t.Errorf("%q is in the log", secret)
		}
	}
}

// TestIntegrationExtractionMigration runs 00009 up, down and up again: down drops both tables and
// leaves the events candidates were saved as.
func TestIntegrationExtractionMigration(t *testing.T) {
	ctx := context.Background()
	const before = 8
	pool := freshDatabase(t, ctx, adminURL(t), "myworld_plan_it_extract_mig")
	if err := pgdb.Migrate(ctx, pool, migrationsUpTo(t, before), VersionTable); err != nil {
		t.Fatal(err)
	}
	tables := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema()
			AND table_name IN ('pl_event_extractions', 'pl_event_extraction_items')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	fill := func() {
		t.Helper()
		for _, q := range []string{
			`INSERT INTO pl_event_extractions (id, user_id, kind, status, byte_size, started_dt, create_dt) VALUES ('01exmig0000000000000000000', '01exusr0000000000000000000', 'text', 'READY', 3, now(), now())`,
			`INSERT INTO pl_event_extraction_items (id, extraction_id, seq, title, start_dt, end_dt, all_day_yn, create_dt)
				VALUES ('01exitm0000000000000000000', '01exmig0000000000000000000', 1, '지어낸 후보', now(), now(), 'N', now())`,
		} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO pl_events (id, calendar_id, title, start_dt, end_dt, all_day_yn) VALUES ('01exevt0000000000000000000', '01excal0000000000000000000', '지어낸 일정', now(), now(), 'N')`); err != nil {
		t.Fatal(err)
	}
	if tables() != 0 {
		t.Fatal("the tables exist before 00009")
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if tables() != 2 {
		t.Fatal("up makes both tables")
	}
	fill()
	for name, q := range map[string]string{
		"a second pending extraction of one user": `INSERT INTO pl_event_extractions (id, user_id, kind, status, byte_size, started_dt, create_dt)
			SELECT '01exdup000000000000000000' || n, '01exusr0000000000000000001', 'text', 'PENDING', 1, now(), now() FROM generate_series(1, 2) n`,
		"an unknown kind": `INSERT INTO pl_event_extractions (id, user_id, kind, status, byte_size, started_dt, create_dt) VALUES ('01exbad0000000000000000000', 'u', 'video', 'READY', 1, now(), now())`,
		"an open candidate without a title": `INSERT INTO pl_event_extraction_items (id, extraction_id, seq, start_dt, end_dt, all_day_yn, create_dt)
			VALUES ('01exnot0000000000000000000', '01exmig0000000000000000000', 2, now(), now(), 'N', now())`,
		"a discarded candidate with a title": `INSERT INTO pl_event_extraction_items (id, extraction_id, seq, status, title, create_dt)
			VALUES ('01exdis0000000000000000000', '01exmig0000000000000000000', 2, 'DISCARDED', 'x', now())`,
		"a saved candidate with a memo": `INSERT INTO pl_event_extraction_items (id, extraction_id, seq, status, title, event_id, memo, create_dt)
			VALUES ('01exsav0000000000000000000', '01exmig0000000000000000000', 2, 'SAVED', 'x', '01exevt0000000000000000000', 'x', now())`,
		"a candidate without its extraction": `INSERT INTO pl_event_extraction_items (id, extraction_id, seq, title, start_dt, end_dt, all_day_yn, create_dt)
			VALUES ('01exorp0000000000000000000', '01exnone000000000000000000', 1, 'x', now(), now(), 'N', now())`,
	} {
		if _, err := pool.Exec(ctx, q); err == nil {
			t.Errorf("%s was stored", name)
		}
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
	var kept int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pl_events`).Scan(&kept); err != nil || tables() != 0 || kept != 1 {
		t.Fatalf("down: %d tables, %d events, %v", tables(), kept, err)
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if tables() != 2 {
		t.Fatal("up again makes both tables")
	}
	fill()
}
