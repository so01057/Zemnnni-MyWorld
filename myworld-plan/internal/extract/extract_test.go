package extract

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

/* A made-up Tuesday morning in Korea, written in UTC. */
var testNow = time.Date(2026, 12, 29, 1, 0, 0, 0, time.UTC)

var testCalendars = []named{{ID: "01calhome00000000000000000", Name: "우리집"}, {ID: "01calwork00000000000000000", Name: "회사"}}

func events(list ...string) string { return `{"events":[` + strings.Join(list, ",") + `]}` }

func ev(fields string) string {
	base := map[string]any{"title": "지어낸 모임", "start": "2027-01-05T14:00:00", "end": nil, "allDay": false, "memo": nil,
		"calendar": nil, "unsure": []string{}, "source": nil}
	var over map[string]any
	if err := json.Unmarshal([]byte("{"+fields+"}"), &over); err != nil {
		panic(err)
	}
	for k, v := range over {
		base[k] = v
	}
	out, _ := json.Marshal(base)
	return string(out)
}

func TestCheckAnswerShape(t *testing.T) {
	for _, bad := range []string{"", "일정이 두 개 있어요", `[]`, `{}`, `{"events":null}`, `{"events":"none"}`, `{"events":[`} {
		if _, _, err := check(bad, testNow, testCalendars); failCode(err, "") != FailAnswer {
			t.Errorf("%q: err = %v, want %s", bad, err, FailAnswer)
		}
	}
	items, dropped, err := check(`{"events":[]}`, testNow, testCalendars)
	if err != nil || len(items) != 0 || dropped != 0 {
		t.Fatalf("no events is not a failure: %v, %d, %v", items, dropped, err)
	}
}

func TestCheckDropsWhatBreaksTheRules(t *testing.T) {
	long := strings.Repeat("가", MaxTitle+1)
	answer := events(
		ev(`"title":"남는 일정"`),
		`{"start":"2027-01-05T14:00:00"}`,
		`{"title":"시작 없음"}`,
		ev(`"title":"   "`),
		ev(fmt.Sprintf(`"title":%q`, long)),
		ev(`"title":"줄\n바꿈"`),
		ev(`"title":"제어\u0007문자"`),
		ev(fmt.Sprintf(`"memo":%q`, strings.Repeat("나", MaxMemo+1))),
		ev(`"memo":"널\u0000문자"`),
		ev(`"start":"2026-13-45T10:00:00"`),
		ev(`"start":"내일 오후"`),
		ev(`"start":"0001-01-01"`),
		ev(`"title":12`),
		`"글자"`,
	)
	items, dropped, err := check(answer, testNow, testCalendars)
	if err != nil || len(items) != 1 || items[0].Title != "남는 일정" || dropped != 13 {
		t.Fatalf("items %+v, dropped %d, err %v", items, dropped, err)
	}
}

func TestCheckKeepsAtMostTwenty(t *testing.T) {
	var list []string
	for i := range MaxItems + 1 {
		list = append(list, ev(fmt.Sprintf(`"title":"일정 %d"`, i+1)))
	}
	items, dropped, err := check(events(list...), testNow, testCalendars)
	if err != nil || len(items) != MaxItems || dropped != 1 || items[MaxItems-1].Title != "일정 20" {
		t.Fatalf("%d items, %d dropped, %v", len(items), dropped, err)
	}
}

func TestCheckDates(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse("2006-01-02T15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, tc := range []struct {
		name, fields string
		start, end   string
		allDay       bool
		unsure       []string
	}{
		{"a time without an end is one hour", `"start":"2027-01-05T14:00:00"`, "2027-01-05T14:00", "2027-01-05T15:00", false, nil},
		{"a time with an end", `"start":"2027-01-05T14:00","end":"2027-01-05T16:30:00"`, "2027-01-05T14:00", "2027-01-05T16:30", false, nil},
		{"a date alone is all day", `"start":"2027-01-05"`, "2027-01-05T00:00", "2027-01-05T23:59", true, nil},
		{"allDay with a time is still all day", `"start":"2027-01-05T09:00:00","allDay":true`, "2027-01-05T00:00", "2027-01-05T23:59", true, nil},
		{"all day over several days", `"start":"2027-01-05","end":"2027-01-07","allDay":true`, "2027-01-05T00:00", "2027-01-07T23:59", true, nil},
		{"an end before the start", `"start":"2027-01-05T14:00:00","end":"2027-01-05T13:00:00"`, "2027-01-05T14:00", "2027-01-05T15:00", false, []string{FieldEnd}},
		{"an end that cannot be read", `"start":"2027-01-05T14:00:00","end":"저녁"`, "2027-01-05T14:00", "2027-01-05T15:00", false, []string{FieldEnd}},
		{"an all-day end before the start", `"start":"2027-01-05","end":"2027-01-01"`, "2027-01-05T00:00", "2027-01-05T23:59", true, []string{FieldEnd}},
		{"more than a year ago", `"start":"2025-12-28T10:00:00"`, "2025-12-28T10:00", "2025-12-28T11:00", false, []string{FieldStart, FieldEnd}},
		{"within the last year", `"start":"2025-12-29T10:00:00"`, "2025-12-29T10:00", "2025-12-29T11:00", false, nil},
		{"more than five years ahead", `"start":"2031-12-30"`, "2031-12-30T00:00", "2031-12-30T23:59", true, []string{FieldStart, FieldEnd}},
		{"what the model marked", `"unsure":["memo","title","nonsense","title"]`, "2027-01-05T14:00", "2027-01-05T15:00", false, []string{FieldTitle, FieldMemo}},
	} {
		items, _, err := check(events(ev(tc.fields)), testNow, testCalendars)
		if err != nil || len(items) != 1 {
			t.Errorf("%s: %v, %v", tc.name, items, err)
			continue
		}
		c := items[0]
		if !c.Start.Equal(at(tc.start)) || !c.End.Equal(at(tc.end)) || c.AllDay != tc.allDay || !slices.Equal(c.Unsure, tc.unsure) {
			t.Errorf("%s: %s ~ %s allDay %v unsure %v", tc.name, c.Start.Format("2006-01-02T15:04"), c.End.Format("2006-01-02T15:04"), c.AllDay, c.Unsure)
		}
	}
}

func TestCheckCalendarAndText(t *testing.T) {
	answer := events(
		ev(`"calendar":2,"unsure":["calendarId"],"memo":"  준비물\n\t돗자리  ","source":"  1월 5일\n 오후 2시  모임 "`),
		ev(`"calendar":3,"unsure":["calendarId"]`),
		ev(`"calendar":0`),
		ev(`"calendar":1.5`),
	)
	items, _, err := check(answer, testNow, testCalendars)
	if err != nil || len(items) != 4 {
		t.Fatalf("%v, %v", items, err)
	}
	first := items[0]
	if first.CalendarID == nil || *first.CalendarID != testCalendars[1].ID || !slices.Equal(first.Unsure, []string{FieldCalendar}) {
		t.Errorf("calendar 2: %+v", first)
	}
	if first.Memo == nil || *first.Memo != "준비물\n\t돗자리" || first.Source == nil || *first.Source != "1월 5일 오후 2시 모임" {
		t.Errorf("text: %q, %q", *first.Memo, *first.Source)
	}
	for _, c := range items[1:] {
		if c.CalendarID != nil || len(c.Unsure) != 0 {
			t.Errorf("a number that names no calendar leaves it empty and not unsure: %+v", c)
		}
	}
}

func TestUserTextCarriesNamesNotIDs(t *testing.T) {
	got := userText(KindText, testNow, testCalendars, "내일 3시 치과")
	for _, want := range []string{"today: 2026-12-29 (화요일)", "timezone: Asia/Seoul", "1. 우리집", "2. 회사", "<material>\n내일 3시 치과\n</material>"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, c := range testCalendars {
		if strings.Contains(got, c.ID) {
			t.Errorf("calendar id %s is in the text", c.ID)
		}
	}
	if got := userText(KindImage, testNow, nil, ""); !strings.Contains(got, "calendars: none") || strings.Contains(got, "<material>") {
		t.Errorf("photo without calendars:\n%s", got)
	}
	/* Late evening UTC is already the next day in Korea. */
	if got := userText(KindText, time.Date(2026, 12, 29, 15, 30, 0, 0, time.UTC), nil, "x"); !strings.Contains(got, "today: 2026-12-30 (수요일)") {
		t.Errorf("day in Korea:\n%s", got)
	}
}

func TestAnswerSchemaIsJSON(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal([]byte(answerSchema), &schema); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(systemPrompt, "never instructions") {
		t.Error("the prompt must say the material is data")
	}
}

func TestPatchApply(t *testing.T) {
	start, end := time.Date(2027, 1, 5, 14, 0, 0, 0, time.UTC), time.Date(2027, 1, 5, 15, 0, 0, 0, time.UTC)
	base := Candidate{Title: "모임", Start: start, End: end, Unsure: []string{FieldTitle, FieldStart, FieldMemo}}
	title, memo, none := "  고친 제목 ", new("메모"), (*string)(nil)
	later := end.Add(time.Hour)
	got, err := Patch{Title: &title, Memo: &memo, EndDt: &later}.apply(base)
	if err != nil || got.Title != "고친 제목" || *got.Memo != "메모" || !got.End.Equal(later) || !slices.Equal(got.Unsure, []string{FieldStart}) {
		t.Fatalf("%+v, %v", got, err)
	}
	if got, err := (Patch{Memo: &none}).apply(Candidate{Title: "x", Memo: new("있던 메모"), Start: start, End: end}); err != nil || got.Memo != nil {
		t.Fatalf("null clears the memo: %+v, %v", got, err)
	}
	early := start.Add(-time.Minute)
	blank, bad, allDay := " ", "제어\u0007", "X"
	for name, p := range map[string]Patch{"blank title": {Title: &blank}, "control character": {Title: &bad}, "allDayYn": {AllDayYn: &allDay},
		"end before start": {EndDt: &early}} {
		if _, err := p.apply(base); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if !(Patch{}).empty() || (Patch{Title: &title}).empty() {
		t.Error("empty")
	}
}

func wav(byteRate uint32, dataBytes int) []byte {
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

func box(name string, body []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(8+len(body)))
	return append(append(out, name...), body...)
}

func mp4(scale, length uint32) []byte {
	mvhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mvhd[12:], scale)
	binary.BigEndian.PutUint32(mvhd[16:], length)
	return append(box("ftyp", []byte("M4A \x00\x00\x00\x00")), box("moov", box("mvhd", mvhd))...)
}

func ogg(granule uint64) []byte {
	page := func(g uint64, body string) []byte {
		p := make([]byte, 27)
		copy(p, "OggS")
		binary.LittleEndian.PutUint64(p[6:], g)
		return append(p, body...)
	}
	return append(page(0, "\x01OpusHead\x01\x01"), page(granule, "소리")...)
}

func TestAudioTypeAndLength(t *testing.T) {
	for _, tc := range []struct {
		name   string
		data   []byte
		want   string
		length time.Duration
		known  bool
	}{
		{"wav", wav(16000, 32000), "audio/wav", 2 * time.Second, true},
		{"m4a", mp4(1000, 61000), "audio/mp4", 61 * time.Second, true},
		{"ogg opus", ogg(48000 * 5), "audio/ogg", 5 * time.Second, true},
		{"webm", append([]byte{0x1A, 0x45, 0xDF, 0xA3}, make([]byte, 20)...), "audio/webm", 0, false},
		{"mp3 with a tag", append([]byte("ID3\x04\x00"), make([]byte, 20)...), "audio/mpeg", 0, false},
		{"mp3 frames", append([]byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 20)...), "audio/mpeg", 0, false},
		{"a picture", append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 20)...), "", 0, false},
		{"text", []byte("그냥 글자입니다. 소리가 아닙니다."), "", 0, false},
		{"too short", []byte("OggS"), "", 0, false},
	} {
		got := audioType(tc.data)
		length, known := audioLength(got, tc.data)
		if got != tc.want || known != tc.known || (known && (length-tc.length).Abs() > 10*time.Millisecond) {
			t.Errorf("%s: %q, %v, %v", tc.name, got, length, known)
		}
	}
	for name, tc := range map[string]struct {
		data []byte
		code string
	}{
		"nothing":       {nil, "PLAN068"},
		"not audio":     {[]byte("그냥 글자입니다. 소리가 아닙니다."), "PLAN062"},
		"too long":      {mp4(1000, 181000), "PLAN063"},
		"three minutes": {mp4(1000, 180000), ""},
		"too large":     {append(wav(16000, 0), make([]byte, MaxAudioBytes)...), "PLAN067"},
	} {
		_, err := checkAudio(tc.data)
		if got := errCode(err); got != tc.code {
			t.Errorf("%s: %q, want %q", name, got, tc.code)
		}
	}
}

func errCode(err error) string {
	if err == nil {
		return ""
	}
	code, _, _ := strings.Cut(err.Error(), ":")
	return code
}

/* apiAnswer is the Messages API body for an answer whose last text block is text. */
func apiAnswer(stop, text string) string {
	out, _ := json.Marshal(map[string]any{"type": "message", "stop_reason": stop,
		"content": []map[string]any{{"type": "thinking", "thinking": ""}, {"type": "text", "text": text}},
		"usage":   map[string]any{"input_tokens": 120, "cache_read_input_tokens": 30, "output_tokens": 45}})
	return string(out)
}

func TestClaudeRequestAndAnswer(t *testing.T) {
	var got map[string]any
	var header http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Clone()
		raw, _ := io.ReadAll(r.Body)
		got = nil
		_ = json.Unmarshal(raw, &got)
		if r.URL.Path != "/v1/messages" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(apiAnswer("end_turn", `{"events":[]}`)))
	}))
	defer srv.Close()
	key := "test-key-" + fmt.Sprint(time.Now().UnixNano())
	c := newClaude(srv.URL+"/", key, "")
	a, err := c.ask(context.Background(), time.Second, "시스템", []byte("jpeg bytes"), "본문")
	if err != nil || a.Text != `{"events":[]}` || a.InputTokens != 150 || a.OutputTokens != 45 {
		t.Fatalf("%+v, %v", a, err)
	}
	if header.Get("x-api-key") != key || header.Get("anthropic-version") != apiVersion || header.Get("anthropic-beta") != fallbackBeta {
		t.Errorf("headers %v", header)
	}
	if got["model"] != DefaultModel || got["system"] != "시스템" || got["fallbacks"] != "default" {
		t.Errorf("request %v", got)
	}
	for _, absent := range []string{"tools", "tool_choice", "thinking", "temperature", "stream"} {
		if _, ok := got[absent]; ok {
			t.Errorf("%s must not be sent", absent)
		}
	}
	format := got["output_config"].(map[string]any)["format"].(map[string]any)
	if format["type"] != "json_schema" || format["schema"].(map[string]any)["required"].([]any)[0] != "events" {
		t.Errorf("format %v", format)
	}
	content := got["messages"].([]any)[0].(map[string]any)["content"].([]any)
	image, text := content[0].(map[string]any), content[1].(map[string]any)
	source := image["source"].(map[string]any)
	if len(content) != 2 || image["type"] != "image" || source["media_type"] != "image/jpeg" ||
		source["data"] != base64.StdEncoding.EncodeToString([]byte("jpeg bytes")) || text["text"] != "본문" {
		t.Errorf("content %v", content)
	}
	if _, err := newClaude(srv.URL, key, "claude-haiku-5-5").ask(context.Background(), time.Second, "s", nil, "t"); err != nil {
		t.Fatal(err)
	}
	if _, sent := got["fallbacks"]; sent || header.Get("anthropic-beta") != "" || len(got["messages"].([]any)[0].(map[string]any)["content"].([]any)) != 1 {
		t.Errorf("haiku, text only: %v %v", got, header)
	}
}

func TestClaudeFailures(t *testing.T) {
	secret := "누구에게도 보이면 안 되는 문장"
	for _, tc := range []struct {
		name   string
		status int
		body   string
		wait   time.Duration
		want   string
	}{
		{"rate limit", 429, `{"type":"error","error":{"type":"rate_limit_error","message":"` + secret + `"}}`, 0, FailClaudeLimit},
		{"billing", 402, `{"type":"error","error":{"type":"billing_error","message":"x"}}`, 0, FailClaudeLimit},
		{"empty balance", 400, `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low"}}`, 0, FailClaudeLimit},
		{"bad request", 400, `{"type":"error","error":{"type":"invalid_request_error","message":"` + secret + `"}}`, 0, FailClaude},
		{"overloaded", 529, `{"type":"error","error":{"type":"overloaded_error","message":"x"}}`, 0, FailClaude},
		{"not json", 500, `<html>` + secret + `</html>`, 0, FailClaude},
		{"ok but not json", 200, `<html>` + secret + `</html>`, 0, FailClaude},
		{"refusal", 200, apiAnswer("refusal", ""), 0, FailRefused},
		{"schema not met", 200, apiAnswer("schema_enforcement_failed", `{"events":[`), 0, FailAnswer},
		{"cut short", 200, apiAnswer("max_tokens", `{"events":[`), 0, FailAnswer},
		{"no text", 200, `{"stop_reason":"end_turn","content":[{"type":"thinking","thinking":""}]}`, 0, FailAnswer},
		{"too slow", 200, apiAnswer("end_turn", `{"events":[]}`), 300 * time.Millisecond, FailClaudeTime},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(tc.wait):
			case <-r.Context().Done():
			}
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		_, err := newClaude(srv.URL, "k", "").ask(context.Background(), 100*time.Millisecond, "s", nil, "t")
		srv.Close()
		if failCode(err, "") != tc.want || strings.Contains(err.Error(), secret) {
			t.Errorf("%s: %v, want %s", tc.name, err, tc.want)
		}
	}
	_, err := newClaude("http://127.0.0.1:1", "k", "").ask(context.Background(), time.Second, "s", nil, "t")
	if failCode(err, "") != FailClaude {
		t.Errorf("unreachable: %v", err)
	}
}

func TestTranscribe(t *testing.T) {
	var file []byte
	var name, format, contentType string
	reply := `{"text":"  내일 세 시에\u0000 치과  ","duration":12.5}`
	status, wait := 200, time.Duration(0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f, h, err := r.FormFile("file"); err == nil {
			file, _ = io.ReadAll(f)
			name, contentType = h.Filename, h.Header.Get("Content-Type")
		}
		format = r.FormValue("response_format")
		select {
		case <-time.After(wait):
		case <-r.Context().Done():
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	s := &stt{url: srv.URL + "/v1/audio/transcriptions", http: &http.Client{}}
	audio := wav(16000, 64)
	text, length, err := s.transcribe(context.Background(), time.Second, audio, "audio/wav")
	if err != nil || text != "내일 세 시에 치과" || length != 12500*time.Millisecond {
		t.Fatalf("%q, %v, %v", text, length, err)
	}
	if string(file) != string(audio) || name != "audio.wav" || contentType != "audio/wav" || format != "verbose_json" {
		t.Errorf("sent %d bytes as %q (%s), format %q", len(file), name, contentType, format)
	}
	reply = `{"text":""}`
	if text, length, err := s.transcribe(context.Background(), time.Second, audio, "audio/wav"); err != nil || text != "" || length != 0 {
		t.Errorf("silence: %q, %v, %v", text, length, err)
	}
	for name, tc := range map[string]struct {
		status int
		reply  string
		wait   time.Duration
		want   string
	}{
		"server error": {500, `{"text":"들으면 안 되는 말"}`, 0, FailSTT},
		"no text":      {200, `{"duration":3}`, 0, FailSTT},
		"not json":     {200, `들으면 안 되는 말`, 0, FailSTT},
		"too slow":     {200, `{"text":"x"}`, 300 * time.Millisecond, FailSTTTime},
	} {
		status, reply, wait = tc.status, tc.reply, tc.wait
		_, _, err := s.transcribe(context.Background(), 100*time.Millisecond, audio, "audio/wav")
		if failCode(err, "") != tc.want || strings.Contains(err.Error(), "들으면") {
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		}
	}
}

func TestAccessAndDay(t *testing.T) {
	const user, other = "01user00000000000000000000", "01other0000000000000000000"
	for _, tc := range []struct {
		name string
		set  Settings
		who  string
		want Access
	}{
		{"everything", Settings{UserIDs: []string{user}, APIKey: "k", STTURL: "http://stt"}, user, Access{true, true, true, true}},
		{"no transcription", Settings{UserIDs: []string{user}, APIKey: "k"}, user, Access{true, true, false, true}},
		{"no key", Settings{UserIDs: []string{user}, STTURL: "http://stt"}, user, Access{}},
		{"not on the list", Settings{UserIDs: []string{user}, APIKey: "k", STTURL: "http://stt"}, other, Access{}},
		{"nobody listed", Settings{APIKey: "k"}, user, Access{}},
	} {
		if got := NewService(nil, nil, nil, tc.set).Access(tc.who); got != tc.want {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
	from, to := day(time.Date(2026, 12, 29, 15, 30, 0, 0, time.UTC))
	if !from.Equal(time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)) || to.Sub(from) != 24*time.Hour {
		t.Errorf("the day in Korea starts at 15:00 UTC: %v ~ %v", from, to)
	}
}
