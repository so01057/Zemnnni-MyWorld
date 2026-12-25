package webpush

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

/* RFC 8291 Appendix A public test values (not secrets of any deployment). */
const rfcAppendixA16 = "BTBZMqHH6r4Tts7J_aSIgg"

func b64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := decode(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

/* RFC 8291 Appendix A: the worked example must come out byte for byte. */
func TestEncryptMatchesRFC8291Example(t *testing.T) {
	asPrivate, err := ecdh.P256().NewPrivateKey(b64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	sub := Subscription{
		P256dh: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
		Auth:   rfcAppendixA16,
	}
	got, err := encrypt(sub, []byte("When I grow up, I want to be a watermelon"), b64(t, "DGv6ra1nlYgDCS1FRnbzlw"), asPrivate)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if enc := base64.RawURLEncoding.EncodeToString(got); enc != want {
		t.Fatalf("aes128gcm body\n got %s\nwant %s", enc, want)
	}
}

/* The browser side: decrypt with the user agent's private key and get the payload back. */
func TestEncryptDecryptsWithUserAgentKey(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	sub := Subscription{P256dh: base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()), Auth: base64.StdEncoding.EncodeToString(auth)}
	payload := []byte(`{"title":"내일 일정","body":"내일 일정: 회의","url":"/?eventId=x"}`)
	body, err := Encrypt(sub, payload)
	if err != nil {
		t.Fatal(err)
	}
	salt, rs, idlen := body[:16], binary.BigEndian.Uint32(body[16:20]), int(body[20])
	if rs != 4096 || idlen != 65 {
		t.Fatalf("header rs=%d idlen=%d", rs, idlen)
	}
	asPublicRaw := body[21 : 21+idlen]
	asPublic, err := ecdh.P256().NewPublicKey(asPublicRaw)
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := ua.ECDH(asPublic)
	info := append(append([]byte("WebPush: info\x00"), ua.PublicKey().Bytes()...), asPublicRaw...)
	ikm, _ := hkdf.Key(sha256.New, secret, auth, string(info), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != string(payload)+"\x02" {
		t.Fatalf("plain = %q", plain)
	}
}

func TestParseKeysRejectsMismatchedPair(t *testing.T) {
	a, _ := ecdh.P256().GenerateKey(rand.Reader)
	b, _ := ecdh.P256().GenerateKey(rand.Reader)
	pub := base64.RawURLEncoding.EncodeToString(a.PublicKey().Bytes())
	if _, err := ParseKeys(pub, base64.RawURLEncoding.EncodeToString(a.Bytes())); err != nil {
		t.Fatalf("matching pair: %v", err)
	}
	if _, err := ParseKeys(pub, base64.RawURLEncoding.EncodeToString(b.Bytes())); err == nil {
		t.Fatal("a private key from another pair must be refused")
	}
}

/* The request carries the encrypted body and a VAPID JWT the public key verifies. */
func TestSendSignsWithVapid(t *testing.T) {
	server, _ := ecdh.P256().GenerateKey(rand.Reader)
	keys, err := ParseKeys(base64.RawURLEncoding.EncodeToString(server.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(server.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	var got *http.Request
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(http.StatusCreated)
	}))
	defer ts.Close()

	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	sub := Subscription{Endpoint: ts.URL + "/push/abc", P256dh: base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()), Auth: rfcAppendixA16}
	endpoints, err := NewEndpoints(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	status, err := NewSender(keys, "mailto:admin@example.com", endpoints).Send(context.Background(), sub, []byte(`{}`))
	if err != nil || status != http.StatusCreated {
		t.Fatalf("status %d err %v", status, err)
	}
	if got.Header.Get("Content-Encoding") != "aes128gcm" || got.Header.Get("TTL") != "2419200" {
		t.Fatalf("headers %v", got.Header)
	}
	auth := got.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "vapid t=") || !strings.HasSuffix(auth, ", k="+keys.PublicKey) {
		t.Fatalf("authorization %q", auth)
	}
	jwt := strings.TrimSuffix(strings.TrimPrefix(auth, "vapid t="), ", k="+keys.PublicKey)
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("jwt %q", jwt)
	}
	var claims map[string]any
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	_ = json.Unmarshal(raw, &claims)
	if claims["aud"] != ts.URL || claims["sub"] != "mailto:admin@example.com" {
		t.Fatalf("claims %v", claims)
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(&keys.private.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("JWT signature does not verify")
	}
}
