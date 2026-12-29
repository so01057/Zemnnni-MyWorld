package extract

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
	"unicode"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
)

// Limits of a voice memo.
const (
	MaxAudioBytes     = 10 << 20
	MaxAudioMegabytes = MaxAudioBytes >> 20
	MaxAudio          = 3 * time.Minute
	/* maxTranscript bounds what the transcription may return; three minutes of speech is far less. */
	maxTranscript = 8000
	/* maxSTTBytes bounds the response body read from the transcription service. */
	maxSTTBytes = 1 << 20
)

/*
audioType tells the container from the bytes the file starts with, never from its name or the
client's header: WebM (what browsers record), Ogg, MP4 and M4A, MP3, WAV. "" is anything else.
*/
func audioType(data []byte) string {
	switch {
	case len(data) < 12:
		return ""
	case bytes.HasPrefix(data, []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return "audio/webm"
	case bytes.HasPrefix(data, []byte("OggS")):
		return "audio/ogg"
	case string(data[4:8]) == "ftyp":
		return "audio/mp4"
	case bytes.HasPrefix(data, []byte("RIFF")) && string(data[8:12]) == "WAVE":
		return "audio/wav"
	case bytes.HasPrefix(data, []byte("ID3")), data[0] == 0xFF && data[1]&0xE0 == 0xE0 && data[1]&0x06 != 0:
		return "audio/mpeg"
	}
	return ""
}

/* audioName is a file name for the transcription service, which may pick its decoder by extension. */
func audioName(contentType string) string {
	ext := map[string]string{"audio/webm": "webm", "audio/ogg": "ogg", "audio/mp4": "m4a", "audio/wav": "wav", "audio/mpeg": "mp3"}[contentType]
	return "audio." + ext
}

/*
checkAudio refuses a missing file, one over MaxAudioBytes, a type audioType does not know, and one
whose own header says it runs longer than MaxAudio. It returns the type.
*/
func checkAudio(data []byte) (string, error) {
	if len(data) == 0 {
		return "", planerr.New(planerr.ExtractFileRequired)
	}
	if len(data) > MaxAudioBytes {
		return "", planerr.New(planerr.ExtractAudioTooLarge, MaxAudioMegabytes)
	}
	ct := audioType(data)
	if ct == "" {
		return "", planerr.New(planerr.ExtractAudioTypeInvalid)
	}
	if d, ok := audioLength(ct, data); ok && d > MaxAudio {
		return "", planerr.New(planerr.ExtractAudioTooLong, int(MaxAudio/time.Minute))
	}
	return ct, nil
}

/*
audioLength reads how long the audio runs where the container says so in a place that is cheap to
find: WAV (data size over byte rate), MP4 (the movie header) and Ogg (the last page's position).
A browser's WebM recording carries no length and an MP3 has none without walking its frames, so
those are not known here; the length the transcription service reports is checked for every type.
*/
func audioLength(contentType string, data []byte) (time.Duration, bool) {
	switch contentType {
	case "audio/wav":
		return wavLength(data)
	case "audio/mp4":
		return mp4Length(data)
	case "audio/ogg":
		return oggLength(data)
	}
	return 0, false
}

/* longest is the most lasting answers: far past MaxAudio, and far from what a Duration can hold. */
const longest = 24 * time.Hour

/* lasting is how long units take at perSecond (more than zero), at most longest, whatever number a header claims. */
func lasting(units, perSecond float64) time.Duration {
	seconds := units / perSecond
	if seconds >= longest.Seconds() {
		return longest
	}
	return time.Duration(seconds * float64(time.Second))
}

func wavLength(data []byte) (time.Duration, bool) {
	var byteRate uint32
	for i := 12; i+8 <= len(data); {
		id, size := string(data[i:i+4]), int(binary.LittleEndian.Uint32(data[i+4:]))
		body := i + 8
		switch id {
		case "fmt ":
			if body+12 > len(data) {
				return 0, false
			}
			byteRate = binary.LittleEndian.Uint32(data[body+8:])
		case "data":
			if byteRate == 0 {
				return 0, false
			}
			/* A recorder that streamed the file may have left the size at its placeholder. */
			if size <= 0 || body+size > len(data) {
				size = len(data) - body
			}
			return lasting(float64(size), float64(byteRate)), true
		}
		if size < 0 {
			return 0, false
		}
		i = body + size + size&1
	}
	return 0, false
}

/* mp4Length finds moov > mvhd among the top-level boxes and divides its duration by its timescale. */
func mp4Length(data []byte) (time.Duration, bool) {
	moov, ok := mp4Box(data, "moov")
	if !ok {
		return 0, false
	}
	mvhd, ok := mp4Box(moov, "mvhd")
	if !ok || len(mvhd) < 20 {
		return 0, false
	}
	var scale, length uint64
	/* A duration of all ones says the writer did not know it. */
	unknown := uint64(math.MaxUint32)
	if mvhd[0] == 1 {
		if len(mvhd) < 32 {
			return 0, false
		}
		scale, length = uint64(binary.BigEndian.Uint32(mvhd[20:])), binary.BigEndian.Uint64(mvhd[24:])
		unknown = math.MaxUint64
	} else {
		scale, length = uint64(binary.BigEndian.Uint32(mvhd[12:])), uint64(binary.BigEndian.Uint32(mvhd[16:]))
	}
	if scale == 0 || length == unknown {
		return 0, false
	}
	return lasting(float64(length), float64(scale)), true
}

/* mp4Box returns the body of the first box named name among the boxes laid end to end in data. */
func mp4Box(data []byte, name string) ([]byte, bool) {
	for i := 0; i+8 <= len(data); {
		size, head := uint64(binary.BigEndian.Uint32(data[i:])), 8
		switch size {
		case 0:
			size = uint64(len(data) - i)
		case 1:
			if i+16 > len(data) {
				return nil, false
			}
			size, head = binary.BigEndian.Uint64(data[i+8:]), 16
		}
		if size < uint64(head) || size > uint64(len(data)-i) {
			return nil, false
		}
		if string(data[i+4:i+8]) == name {
			return data[i+head : i+int(size)], true
		}
		i += int(size)
	}
	return nil, false
}

/*
oggLength divides the last page's granule position by the sample rate: Opus always counts at
48 kHz, Vorbis says its rate in the first packet.
*/
func oggLength(data []byte) (time.Duration, bool) {
	var rate float64
	head := data[:min(len(data), 256)]
	if bytes.Contains(head, []byte("OpusHead")) {
		rate = 48000
	} else if i := bytes.Index(head, []byte("\x01vorbis")); i >= 0 && i+16 <= len(head) {
		rate = float64(binary.LittleEndian.Uint32(head[i+12:]))
	}
	last := bytes.LastIndex(data, []byte("OggS"))
	if rate <= 0 || last < 0 || last+14 > len(data) {
		return 0, false
	}
	granule := binary.LittleEndian.Uint64(data[last+6:])
	/* All ones: no packet ends on this page, so it has no position. */
	if granule == math.MaxUint64 {
		return 0, false
	}
	return lasting(float64(granule), rate), true
}

/*
stt asks the transcription service inside the cluster for the words of a voice memo; the audio
never leaves the cluster. url is the whole address of its transcription endpoint, which takes what
OpenAI-style Whisper servers take: a multipart POST with the audio as "file" and
response_format=verbose_json, answered by JSON with "text" and "duration" (seconds).
*/
type stt struct {
	url  string
	http *http.Client
}

func newSTT(url string) *stt { return &stt{url: url, http: outbound()} }

/*
transcribe returns the text and how long the service says the audio runs (0 when it does not say).
It stops after limit. The error is a failure: FailSTTTime or FailSTT, with nothing of what the
service answered.
*/
func (s *stt) transcribe(ctx context.Context, limit time.Duration, data []byte, contentType string) (string, time.Duration, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part := textproto.MIMEHeader{}
	part.Set("Content-Disposition", `form-data; name="file"; filename="`+audioName(contentType)+`"`)
	part.Set("Content-Type", contentType)
	fw, err := mw.CreatePart(part)
	if err == nil {
		_, err = fw.Write(data)
	}
	if err == nil {
		err = mw.WriteField("response_format", "verbose_json")
	}
	if err == nil {
		err = mw.Close()
	}
	if err != nil {
		return "", 0, failure(FailSTT)
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, &body)
	if err != nil {
		return "", 0, failure(FailSTT)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := s.http.Do(req)
	if err != nil {
		return "", 0, callFailure(ctx, FailSTTTime, FailSTT)
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(io.LimitReader(resp.Body, maxSTTBytes))
	if err != nil {
		return "", 0, callFailure(ctx, FailSTTTime, FailSTT)
	}
	var out struct {
		Text     *string `json:"text"`
		Duration float64 `json:"duration"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(got, &out) != nil || out.Text == nil {
		return "", 0, failure(FailSTT)
	}
	length := time.Duration(0)
	if out.Duration > 0 {
		length = lasting(out.Duration, 1)
	}
	return cleanTranscript(*out.Text), length, nil
}

/*
cleanTranscript makes the service's text storable and bounded: valid UTF-8, no control characters
but line breaks, at most maxTranscript characters. The service ends every segment with a line break
and may start it with a space, so each line is trimmed and blank ones go; only blanks is "".
*/
func cleanTranscript(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	var lines []string
	for line := range strings.SplitSeq(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	s = strings.Join(lines, "\n")
	if r := []rune(s); len(r) > maxTranscript {
		s = string(r[:maxTranscript])
	}
	return s
}
