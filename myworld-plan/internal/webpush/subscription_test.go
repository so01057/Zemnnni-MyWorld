package webpush

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestEndpointsCheck(t *testing.T) {
	const fcm = "https://fcm.googleapis.com/"
	for _, ok := range []string{
		"https://fcm.googleapis.com/fcm/send/abc:def",
		"https://fcm.googleapis.com/wp/abc",
		"https://fcm.googleapis.com:443/wp/abc",
		"https://FCM.GoogleAPIs.com/wp/abc",
		"https://jmt17.google.com/fcm/send/abc",
		"https://updates.push.services.mozilla.com/wpush/v2/abc",
		"https://wns2-pn1p.notify.windows.com/w/?token=abc%2bdef",
		"https://web.push.apple.com/abc",
		"https://a.b.push.apple.com/abc",
		fcm + strings.Repeat("a", 1000-len(fcm)),
	} {
		if err := (Endpoints{}).Check(ok); err != nil {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{
		"",
		"abc",
		"/wp/abc",
		"//fcm.googleapis.com/wp/abc",
		"https:fcm.googleapis.com/wp/abc",
		"https://",
		"http://fcm.googleapis.com/wp/abc",
		"ftp://fcm.googleapis.com/wp/abc",
		"https://fcm.googleapis.com:8443/wp/abc",
		"https://fcm.googleapis.com:80/wp/abc",
		"https://fcm.googleapis.com:/wp/abc",
		"https://fcm.googleapis.com:443:443/wp/abc",
		"https://user@fcm.googleapis.com/wp/abc",
		"https://user:pw@fcm.googleapis.com/wp/abc",
		"https://@fcm.googleapis.com/wp/abc",
		"https://fcm.googleapis.com@example.com/wp/abc",
		"https://fcm.googleapis.com/wp/abc#x",
		"https://fcm.googleapis.com/wp/abc#",
		"https://example.com#.push.apple.com",
		"https://fcm.googleapis.com./wp/abc",
		"https://web.push.apple.com./abc",
		"https://fcm.googleapis.com.example.com/wp/abc",
		"https://web.push.apple.com.example.com/abc",
		"https://example.com/fcm.googleapis.com",
		"https://example.com/?h=web.push.apple.com",
		"https://example.com\\.push.apple.com/abc",
		"https://sub.fcm.googleapis.com/wp/abc",
		"https://xfcm.googleapis.com/wp/abc",
		"https://googleapis.com/wp/abc",
		"https://google.com/fcm/send/abc",
		"https://www.google.com/fcm/send/abc",
		"https://jmt18.google.com/fcm/send/abc",
		"https://a.jmt17.google.com/fcm/send/abc",
		"https://jmt17.google.com.example.com/fcm/send/abc",
		"https://push.apple.com/abc",
		"https://.push.apple.com/abc",
		"https://a..push.apple.com/abc",
		"https://webpush.apple.com/abc",
		"https://xpush.apple.com/abc",
		"https://xnotify.windows.com/abc",
		"https://127.0.0.1/abc",
		"https://10.0.0.1:443/abc",
		"https://[::1]/abc",
		"https://2130706433/abc",
		"https://localhost/abc",
		"https://plan.default.svc.cluster.local/abc",
		" https://fcm.googleapis.com/wp/abc",
		"https://fcm.googleapis.com/wp/a\x00c",
		"https://fcm.googleapis.com/wp/a\r\nc",
		fcm + strings.Repeat("a", 1001-len(fcm)),
	} {
		if err := (Endpoints{}).Check(bad); !errors.Is(err, ErrEndpoint) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestExtraOriginsAreExact(t *testing.T) {
	e, err := NewEndpoints("http://127.0.0.1:9000", "http://LocalHost:9001")
	if err != nil {
		t.Fatal(err)
	}
	for raw, want := range map[string]bool{
		"http://127.0.0.1:9000/abc":   true,
		"http://localhost:9001/abc":   true,
		"https://web.push.apple.com/": true,
		"http://127.0.0.1:9001/abc":   false,
		"https://127.0.0.1:9000/abc":  false,
		"http://u@127.0.0.1:9000/abc": false,
		"http://127.0.0.1:9000/abc#x": false,
		"http://fcm.googleapis.com/x": false,
	} {
		if got := e.Check(raw) == nil; got != want {
			t.Errorf("%q allowed = %v, want %v", raw, got, want)
		}
	}
	for _, bad := range []string{"", "localhost", "localhost:9000", "http://", "http://a/", "http://a/b", "http://u@a", "ftp://a", "*"} {
		if _, err := NewEndpoints(bad); err == nil {
			t.Errorf("origin %q accepted", bad)
		}
	}
}

func TestCheckKeys(t *testing.T) {
	ua, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, secret := ua.PublicKey().Bytes(), bytes.Repeat([]byte{7}, 16)
	raw, std := base64.RawURLEncoding.EncodeToString, base64.StdEncoding.EncodeToString
	if err := CheckKeys(raw(point), raw(secret)); err != nil {
		t.Fatalf("browser format: %v", err)
	}
	if err := CheckKeys(std(point), std(secret)); err != nil {
		t.Fatalf("padded standard alphabet: %v", err)
	}
	offCurve := append([]byte{}, point...)
	offCurve[64] ^= 1
	compressed := append([]byte{2}, point[1:33]...)
	for name, k := range map[string][2]string{
		"empty p256dh":     {"", raw(secret)},
		"empty auth":       {raw(point), ""},
		"not base64":       {"한글!", raw(secret)},
		"auth not base64":  {raw(point), "a b*"},
		"off the curve":    {raw(offCurve), raw(secret)},
		"compressed point": {raw(compressed), raw(secret)},
		"64 bytes":         {raw(point[:64]), raw(secret)},
		"66 bytes":         {raw(append(append([]byte{}, point...), 0)), raw(secret)},
		"auth 15 bytes":    {raw(point), raw(secret[:15])},
		"auth 17 bytes":    {raw(point), raw(append(append([]byte{}, secret...), 0))},
		"long line breaks": {raw(point) + strings.Repeat("\n", 600), raw(secret)},
		"auth line breaks": {raw(point), raw(secret) + strings.Repeat("\n", 300)},
	} {
		if err := CheckKeys(k[0], k[1]); !errors.Is(err, ErrKeys) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
