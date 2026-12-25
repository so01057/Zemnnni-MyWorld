package webpush

import (
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// ErrEndpoint and ErrKeys say what is wrong with a subscription without quoting its values.
var (
	ErrEndpoint = errors.New("구독 주소가 허용된 푸시 서비스의 주소가 아니다")
	ErrKeys     = errors.New("구독 키의 형식이 맞지 않는다")
)

/* pushHosts are the browsers' push services. "*." stands for one or more subdomain labels. To support a new browser add its host here, from the vendor's own documentation. */
var pushHosts = []string{
	"fcm.googleapis.com",
	"jmt17.google.com",
	"*.push.services.mozilla.com",
	"*.notify.windows.com",
	"*.push.apple.com",
}

const (
	maxEndpointLen = 1000
	p256dhBytes    = 65
	authBytes      = 16
)

var hostName = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)

// Endpoints decides which subscription endpoints are accepted and sent to. The zero value
// accepts the browsers' push services only.
type Endpoints struct{ extra map[string]bool }

// NewEndpoints also accepts the given origins (scheme://host[:port], http allowed), for a fake
// push server in local tests. Production passes none.
func NewEndpoints(extraOrigins ...string) (Endpoints, error) {
	e := Endpoints{extra: map[string]bool{}}
	for _, o := range extraOrigins {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || !strings.EqualFold(origin(u), o) {
			return Endpoints{}, fmt.Errorf("origin(scheme://host[:port])이 아니다: %q", o)
		}
		e.extra[origin(u)] = true
	}
	return e, nil
}

// Check returns ErrEndpoint unless raw is an https URL of an allowed push service.
func (e Endpoints) Check(raw string) error {
	if len(raw) > maxEndpointLen || strings.Contains(raw, "#") {
		return ErrEndpoint
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return ErrEndpoint
	}
	if e.extra[origin(u)] {
		return nil
	}
	host := strings.TrimSuffix(strings.ToLower(u.Host), ":443")
	if u.Scheme != "https" || !hostName.MatchString(host) {
		return ErrEndpoint
	}
	for _, allowed := range pushHosts {
		parent, wildcard := strings.CutPrefix(allowed, "*")
		if host == allowed || wildcard && strings.HasSuffix(host, parent) {
			return nil
		}
	}
	return ErrEndpoint
}

func origin(u *url.URL) string { return u.Scheme + "://" + strings.ToLower(u.Host) }

// CheckKeys returns ErrKeys unless p256dh is an uncompressed P-256 point and auth is 16 bytes.
func CheckKeys(p256dh, auth string) error {
	point, err := decodeExact(p256dh, p256dhBytes)
	if err != nil {
		return err
	}
	if _, err := ecdh.P256().NewPublicKey(point); err != nil {
		return ErrKeys
	}
	_, err = decodeExact(auth, authBytes)
	return err
}

/* The length limit comes first because the base64 decoder skips line breaks, so a value of any length could decode to n bytes. */
func decodeExact(s string, n int) ([]byte, error) {
	if len(s) > base64.StdEncoding.EncodedLen(n) {
		return nil, ErrKeys
	}
	b, err := decode(s)
	if err != nil || len(b) != n {
		return nil, ErrKeys
	}
	return b, nil
}
