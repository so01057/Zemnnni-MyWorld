// Package webpush sends Web Push messages with the standard library only: the payload is
// encrypted as RFC 8291 "aes128gcm" content and the request is signed with a VAPID (RFC 8292)
// ES256 JWT. The Java service used nl.martijndwars:web-push with BouncyCastle for the same
// thing; keys are the same base64url strings, so existing subscriptions keep working.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// TTL is how long the push service keeps an undelivered message: 28 days, the Java library's
// default.
const TTL = 28 * 24 * time.Hour

const recordSize = 4096

// Keys are the server's VAPID key pair.
type Keys struct {
	public  []byte // uncompressed P-256 point, 65 bytes
	private *ecdsa.PrivateKey
	// PublicKey is the base64url public key the browser subscribes with.
	PublicKey string
}

// ParseKeys reads the base64url (or standard base64) VAPID keys: the public key is the 65-byte
// uncompressed point, the private key the 32-byte scalar.
func ParseKeys(publicKey, privateKey string) (*Keys, error) {
	pub, err := decode(publicKey)
	if err != nil {
		return nil, fmt.Errorf("VAPID public key: %w", err)
	}
	raw, err := decode(privateKey)
	if err != nil {
		return nil, fmt.Errorf("VAPID private key: %w", err)
	}
	ecdhKey, err := ecdh.P256().NewPrivateKey(leftPad(raw, 32))
	if err != nil {
		return nil, fmt.Errorf("VAPID private key: %w", err)
	}
	derived := ecdhKey.PublicKey().Bytes()
	if !bytes.Equal(derived, pub) {
		return nil, errors.New("VAPID 공개 키와 비밀 키가 한 쌍이 아니다")
	}
	priv := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(pub[1:33]), Y: new(big.Int).SetBytes(pub[33:65])},
		D:         new(big.Int).SetBytes(raw),
	}
	return &Keys{public: pub, private: priv, PublicKey: base64.RawURLEncoding.EncodeToString(pub)}, nil
}

// Subscription is what the browser's PushManager.subscribe returned.
type Subscription struct {
	Endpoint string
	P256dh   string
	Auth     string
}

// Sender posts messages to push services.
type Sender struct {
	keys      *Keys
	subject   string
	endpoints Endpoints
	client    *http.Client
	now       func() time.Time
}

// NewSender builds a sender that posts only to endpoints and never follows a redirect. subject
// is the VAPID contact, a mailto: or https: URL.
func NewSender(keys *Keys, subject string, endpoints Endpoints) *Sender {
	client := &http.Client{Timeout: 10 * time.Second, Transport: noRedirect{http.DefaultTransport}}
	return &Sender{keys: keys, subject: subject, endpoints: endpoints, client: client, now: time.Now}
}

/* noRedirect drops the Location header, so the client returns a 3xx as it is. CheckRedirect would run only after the client has parsed Location. */
type noRedirect struct{ next http.RoundTripper }

func (t noRedirect) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(r)
	if err == nil {
		resp.Header.Del("Location")
	}
	return resp, err
}

// Send encrypts payload for sub and posts it. It returns the push service's status code;
// 404 and 410 mean the subscription is gone. An endpoint that is not allowed is ErrEndpoint and
// nothing is sent.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte) (int, error) {
	if err := s.endpoints.Check(sub.Endpoint); err != nil {
		return 0, err
	}
	body, err := Encrypt(sub, payload)
	if err != nil {
		return 0, err
	}
	u, err := url.Parse(sub.Endpoint)
	if err != nil {
		return 0, ErrEndpoint
	}
	jwt, err := s.vapidJWT(u.Scheme + "://" + u.Host)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("TTL", strconv.Itoa(int(TTL/time.Second)))
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Authorization", "vapid t="+jwt+", k="+s.keys.PublicKey)
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode, nil
}

/* RFC 8292: ES256 JWT with the push service origin as audience, valid for 12 hours. */
func (s *Sender) vapidJWT(audience string) (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, err := json.Marshal(map[string]any{"aud": audience, "exp": s.now().Add(12 * time.Hour).Unix(), "sub": s.subject})
	if err != nil {
		return "", err
	}
	signing := header + "." + base64.RawURLEncoding.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	r, sig, err := ecdsa.Sign(rand.Reader, s.keys.private, sum[:])
	if err != nil {
		return "", err
	}
	raw := append(leftPad(r.Bytes(), 32), leftPad(sig.Bytes(), 32)...)
	return signing + "." + base64.RawURLEncoding.EncodeToString(raw), nil
}

// Encrypt builds the aes128gcm body for one subscription (RFC 8291 section 3.4): a fresh
// ephemeral key and salt per message, one record holding the payload and the 0x02 delimiter.
func Encrypt(sub Subscription, payload []byte) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	ephemeral, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return encrypt(sub, payload, salt, ephemeral)
}

func encrypt(sub Subscription, payload, salt []byte, ephemeral *ecdh.PrivateKey) ([]byte, error) {
	uaPublicRaw, err := decode(sub.P256dh)
	if err != nil {
		return nil, fmt.Errorf("p256dh: %w", err)
	}
	authSecret, err := decode(sub.Auth)
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}
	uaPublic, err := ecdh.P256().NewPublicKey(uaPublicRaw)
	if err != nil {
		return nil, fmt.Errorf("p256dh: %w", err)
	}
	ecdhSecret, err := ephemeral.ECDH(uaPublic)
	if err != nil {
		return nil, err
	}
	asPublic := ephemeral.PublicKey().Bytes()

	keyInfo := append(append([]byte("WebPush: info\x00"), uaPublicRaw...), asPublic...)
	ikm, err := hkdf.Key(sha256.New, ecdhSecret, authSecret, string(keyInfo), 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(payload)+1+gcm.Overhead() > recordSize {
		return nil, errors.New("payload 가 한 레코드(4096바이트)보다 크다")
	}
	plain := append(append([]byte{}, payload...), 0x02)

	header := make([]byte, 0, 16+4+1+len(asPublic))
	header = append(header, salt...)
	header = binary.BigEndian.AppendUint32(header, recordSize)
	header = append(header, byte(len(asPublic)))
	header = append(header, asPublic...)
	return gcm.Seal(header, nonce, plain, nil), nil
}

/* Keys arrive as base64url without padding from browsers; accept padding and the standard alphabet too. */
func decode(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.NewReplacer("+", "-", "/", "_").Replace(strings.TrimRight(s, "="))
	return base64.RawURLEncoding.DecodeString(s)
}

func leftPad(b []byte, n int) []byte {
	if len(b) >= n {
		return b
	}
	return append(make([]byte, n-len(b)), b...)
}
