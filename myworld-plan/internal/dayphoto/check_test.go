package dayphoto

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

/* withScans adds n more scans of one component to a JPEG of w x h. */
func withScans(photo []byte, w, h, n int, scan ...byte) []byte {
	out := bytes.Clone(photo[:len(photo)-2])
	for range n {
		out = binary.BigEndian.AppendUint16(append(out, 0xFF, 0xDA), uint16(len(scan)+2))
		out = append(append(out, scan...), make([]byte, w*h/16)...)
	}
	return append(out, 0xFF, 0xD9)
}

/* 스캔 수를 제한한다: too many scans are refused by inspect alone. */
func TestJPEGScans(t *testing.T) {
	const w, h = 64, 48
	color := []byte{0x22, 0x11, 0x11}
	progressive := plainJPEG(w, h, jpegKind{progressive: true, sampling: color})
	ac := []byte{1, 1, 0, 1, 63, 0}
	/* what an encoder writes: bands of each component, then their last bits, then the lowest DC bit */
	usual := withScans(progressive, w, h, 1, 1, 1, 0, 1, 5, 0)
	usual = withScans(usual, w, h, 1, 1, 3, 0, 1, 63, 0)
	usual = withScans(usual, w, h, 1, 1, 2, 0, 1, 63, 0)
	usual = withScans(usual, w, h, 1, 1, 1, 0, 6, 63, 0)
	for id := byte(1); id <= 3; id++ {
		usual = withScans(usual, w, h, 1, 1, id, 0, 1, 63, 0x10)
	}
	usual = withScans(usual, w, h, 1, 3, 1, 0, 2, 0, 3, 0, 0, 0, 0x10)
	/* a preview inside the metadata has scans of its own, which are not this picture's */
	preview := withScans(progressive, w, h, jpegMaxProgressiveScans, ac...)
	note := binary.BigEndian.AppendUint16([]byte{0xFF, 0xE1}, uint16(len(preview)+2))
	withPreview := append(append(bytes.Clone(usual[:2]), append(note, preview...)...), usual[2:]...)

	plain := plainJPEG(w, h, jpegKind{sampling: color})
	/* without the scan of all three components that jpegHead ends with */
	const scanHead = 14
	head := jpegHead(w, h, jpegKind{sampling: color})
	split := append(bytes.Clone(head[:len(head)-scanHead]), 0xFF, 0xD9)
	for id := byte(1); id <= 3; id++ {
		split = withScans(split, w, h, 1, 1, id, 0, 0, 63, 0)
	}
	gray := plainJPEG(w, h, jpegKind{sampling: []byte{0x11}})

	cases := []struct {
		name  string
		data  []byte
		scans int
		code  string
	}{
		{"usual progressive", usual, 9, ""},
		{"most scans", withScans(progressive, w, h, jpegMaxProgressiveScans-1, ac...), jpegMaxProgressiveScans, ""},
		{"one scan too many", withScans(progressive, w, h, jpegMaxProgressiveScans, ac...), jpegMaxProgressiveScans + 1, "PLAN049"},
		{"preview in the metadata", withPreview, 9, ""},
		{"another picture after the end", append(bytes.Clone(usual), preview...), 9, ""},
		{"plain", plain, 1, ""},
		{"plain, another picture after the end", append(bytes.Clone(plain), preview...), 1, ""},
		{"plain, one scan for each component", split, 3, ""},
		{"plain, one scan too many", withScans(split, w, h, 1, 1, 1, 0, 0, 63, 0), 4, "PLAN049"},
		{"gray", gray, 1, ""},
		{"gray, one scan too many", withScans(gray, w, h, 1, 1, 1, 0, 0, 63, 0), 2, "PLAN049"},
	}
	for _, c := range cases {
		if n := jpegScans(c.data); n != c.scans {
			t.Errorf("%s: %d scans, want %d", c.name, n, c.scans)
		}
		_, _, _, err := inspect(c.data)
		if c.code != "" {
			if code(err) != c.code {
				t.Errorf("%s: %v, want %s", c.name, err, c.code)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if _, err := Check(t.Context(), c.data); err != nil {
			t.Errorf("Check %s: %v", c.name, err)
		}
	}
}

/* 끊긴 요청은 차례를 얻지 않고 끝난다. */
func TestCheckStopsWaiting(t *testing.T) {
	photo := jpegOf(64, 48)
	ctx, cancel := context.WithCancel(t.Context())
	decodeSlot <- struct{}{}
	done := make(chan error, 1)
	go func() {
		_, err := Check(ctx, photo)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("did not wait for its turn: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("waiting: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("still waiting after its request ended")
	}
	<-decodeSlot
	/* the turn is free now, but the request is over; more than once, since select picks at random */
	for range 20 {
		if _, err := Check(ctx, photo); !errors.Is(err, context.Canceled) {
			t.Fatalf("free turn: %v", err)
		}
	}
	if _, err := Check(t.Context(), photo); err != nil {
		t.Errorf("the next upload: %v", err)
	}
}

/* The same through a real connection, with a body that ends some time after its file. */
func TestUploadEndsWithItsConnection(t *testing.T) {
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	part, err := mw.CreateFormFile("file", "a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(jpegOf(64, 48))
	_ = mw.Close()

	read, done := make(chan struct{}), make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _, err := readForm(w, r, Form{})
		close(read)
		if err == nil {
			_, err = Check(r.Context(), data)
		}
		done <- err
	}))
	defer srv.Close()
	decodeSlot <- struct{}{}
	defer func() { <-decodeSlot }()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	body, send := io.Pipe()
	go func() {
		_, _ = send.Write(form.Bytes())
		time.Sleep(50 * time.Millisecond)
		_, _ = send.Write([]byte("\r\n"))
		_ = send.Close()
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	go func() {
		<-read
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	if res, err := http.DefaultClient.Do(req); err == nil {
		_ = res.Body.Close()
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("upload: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting after its connection closed")
	}
}
