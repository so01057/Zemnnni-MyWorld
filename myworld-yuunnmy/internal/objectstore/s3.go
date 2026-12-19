package objectstore

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// S3 talks to S3-compatible storage with path-style URLs (endpoint/bucket/key), signed with
// AWS Signature Version 4. Only the calls the services use are here, so the service needs
// no SDK.
type S3 struct {
	endpoint *url.URL
	region   string
	bucket   string
	access   string
	secret   string
	client   *http.Client
	stream   *http.Client
	now      func() time.Time
}

// NewS3 builds the client. A malformed endpoint fails on the first call.
func NewS3(endpoint, region, bucket, access, secret string) *S3 {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		u = &url.URL{Scheme: "http", Host: "invalid.invalid"}
	}
	/* A stream may take longer than a minute to read, so only the wait for its headers is bounded. */
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 60 * time.Second
	return &S3{endpoint: u, region: region, bucket: bucket, access: access, secret: secret,
		client: &http.Client{Timeout: 60 * time.Second}, stream: &http.Client{Transport: tr}, now: time.Now}
}

func (s *S3) Put(ctx context.Context, key, contentType string, data []byte) error {
	if !validKey(key) {
		return errBadKey
	}
	resp, err := s.do(ctx, http.MethodPut, key, nil, data, contentType)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return expect(resp, http.StatusOK)
}

func (s *S3) Get(ctx context.Context, key string) ([]byte, error) {
	if !validKey(key) {
		return nil, errBadKey
	}
	resp, err := s.do(ctx, http.MethodGet, key, nil, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if err := expect(resp, http.StatusOK); err != nil {
		return nil, err
	}
	return io.ReadAll(resp.Body)
}

func (s *S3) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	if !validKey(key) {
		return nil, 0, errBadKey
	}
	resp, err := s.send(ctx, s.stream, http.MethodGet, key, nil, nil, "")
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, 0, ErrNotFound
	}
	if err := expect(resp, http.StatusOK); err != nil {
		resp.Body.Close()
		return nil, 0, err
	}
	return resp.Body, resp.ContentLength, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	if !validKey(key) {
		return errBadKey
	}
	resp, err := s.do(ctx, http.MethodDelete, key, nil, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return expect(resp, http.StatusNoContent, http.StatusOK)
}

type listResult struct {
	Contents []struct {
		Key string `xml:"Key"`
	} `xml:"Contents"`
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
}

// DeletePrefix lists the keys page by page (ListObjectsV2) and deletes them one by one.
func (s *S3) DeletePrefix(ctx context.Context, prefix string) error {
	if !validKey(prefix) {
		return errBadKey
	}
	token := ""
	for {
		q := url.Values{"list-type": {"2"}, "prefix": {prefix}}
		if token != "" {
			q.Set("continuation-token", token)
		}
		resp, err := s.do(ctx, http.MethodGet, "", q, nil, "")
		if err != nil {
			return err
		}
		var page listResult
		err = expect(resp, http.StatusOK)
		if err == nil {
			err = xml.NewDecoder(resp.Body).Decode(&page)
		}
		resp.Body.Close()
		if err != nil {
			return err
		}
		for _, c := range page.Contents {
			if err := s.Delete(ctx, c.Key); err != nil {
				return err
			}
		}
		if !page.IsTruncated || page.NextContinuationToken == "" {
			return nil
		}
		token = page.NextContinuationToken
	}
}

func (s *S3) do(ctx context.Context, method, key string, query url.Values, body []byte, contentType string) (*http.Response, error) {
	return s.send(ctx, s.client, method, key, query, body, contentType)
}

func (s *S3) send(ctx context.Context, client *http.Client, method, key string, query url.Values, body []byte, contentType string) (*http.Response, error) {
	raw := "/" + s.bucket
	if key != "" {
		raw += "/" + key
	}
	path := uriEncode(raw, false)
	u := *s.endpoint
	u.Path, u.RawPath, u.RawQuery = raw, path, canonicalQuery(query)
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body == nil {
		req.Body, req.ContentLength = http.NoBody, 0
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	sum := sha256.Sum256(body)
	sign(req, path, hex.EncodeToString(sum[:]), s.access, s.secret, s.region, s.now().UTC())
	return client.Do(req)
}

func expect(resp *http.Response, ok ...int) error {
	for _, c := range ok {
		if resp.StatusCode == c {
			return nil
		}
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("objectstore: %s %s = %d: %s", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, strings.TrimSpace(string(msg)))
}

/*
 * sign adds the SigV4 headers (x-amz-date, x-amz-content-sha256, Authorization) for the s3
 * service. path is the canonical (already encoded) URI. Every header set so far is signed,
 * plus host.
 */
func sign(req *http.Request, path, payloadHash, access, secret, region string, now time.Time) {
	amzDate := now.Format("20060102T150405Z")
	day := now.Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	headers := map[string]string{"host": req.URL.Host}
	for k, v := range req.Header {
		headers[strings.ToLower(k)] = strings.TrimSpace(strings.Join(v, ","))
	}
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var canonHeaders strings.Builder
	for _, k := range names {
		canonHeaders.WriteString(k + ":" + headers[k] + "\n")
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{req.Method, path, req.URL.RawQuery, canonHeaders.String(), signed, payloadHash}, "\n")

	scope := day + "/" + region + "/s3/aws4_request"
	hashed := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(hashed[:])
	key := hmacSHA256([]byte("AWS4"+secret), day)
	key = hmacSHA256(key, region)
	key = hmacSHA256(key, "s3")
	key = hmacSHA256(key, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(key, toSign))
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", access, scope, signed, signature))
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

/* Query parameters sorted by name, both sides URI-encoded: the canonical form SigV4 signs. */
func canonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		for _, v := range q[k] {
			parts = append(parts, uriEncode(k, true)+"="+uriEncode(v, true))
		}
	}
	return strings.Join(parts, "&")
}

/* SigV4 URI encoding: everything but A-Z a-z 0-9 - _ . ~ is %XX; "/" too unless it separates a path. */
func uriEncode(s string, slash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		case c == '/' && !slash:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
