package objectstore

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

/*
 * The "GET Object" example of the AWS Signature Version 4 documentation (virtual-hosted). Its
 * key pair is the documentation's published example, split so the secret scanner does not
 * take it for a real key.
 */
func TestSignMatchesAWSExample(t *testing.T) {
	exampleAccess := "AKIA" + "IOSFODNN7EXAMPLE"
	exampleSecret := "wJalrXUtnFEMI/K7MDENG/" + "bPxRfiCYEXAMPLEKEY"
	req, _ := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	req.Header.Set("Range", "bytes=0-9")
	empty := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sign(req, "/test.txt", empty, exampleAccess, exampleSecret, "us-east-1",
		time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	want := "AWS4-HMAC-SHA256 Credential=" + exampleAccess + "/20130524/us-east-1/s3/aws4_request, " +
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date, " +
		"Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := req.Header.Get("Authorization"); got != want {
		t.Fatalf("Authorization\n got %s\nwant %s", got, want)
	}
}

func TestURIEncode(t *testing.T) {
	if got := uriEncode("plan/day photos/a+b", false); got != "plan/day%20photos/a%2Bb" {
		t.Fatalf("path %q", got)
	}
	if got := uriEncode("plan/x", true); got != "plan%2Fx" {
		t.Fatalf("query %q", got)
	}
}

func TestKeysStayInsideTheRoot(t *testing.T) {
	for _, k := range []string{"", "../x", "a/../../b", "a//b", `a\b`, "./a"} {
		if validKey(k) {
			t.Fatalf("%q must be refused", k)
		}
	}
	for _, k := range []string{"plan/day-photos/c/2026-12-14/p/original", "plan/day-photos/c/"} {
		if !validKey(k) {
			t.Fatalf("%q must be accepted", k)
		}
	}
}

/* exercise runs the same put, get, delete and prefix delete against any store. */
func exercise(t *testing.T, s Store) {
	ctx := context.Background()
	for _, k := range []string{"plan/day-photos/c1/2026-12-14/p1/original", "plan/day-photos/c1/2026-12-14/p1/thumbnail",
		"plan/day-photos/c1/2026-12-15/p2/original", "plan/day-photos/c2/2026-12-14/p3/original"} {
		if err := s.Put(ctx, k, "image/jpeg", []byte(k)); err != nil {
			t.Fatalf("put %s: %v", k, err)
		}
	}
	got, err := s.Get(ctx, "plan/day-photos/c1/2026-12-14/p1/original")
	if err != nil || string(got) != "plan/day-photos/c1/2026-12-14/p1/original" {
		t.Fatalf("get = %q, %v", got, err)
	}
	if err := s.Put(ctx, "plan/day-photos/c1/2026-12-14/p1/original", "image/png", []byte("new")); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, "plan/day-photos/c1/2026-12-14/p1/original"); string(got) != "new" {
		t.Fatalf("overwrite = %q", got)
	}
	if err := s.Delete(ctx, "plan/day-photos/c1/2026-12-14/p1/thumbnail"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "plan/day-photos/c1/2026-12-14/p1/thumbnail"); err != nil {
		t.Fatalf("deleting twice: %v", err)
	}
	if _, err := s.Get(ctx, "plan/day-photos/c1/2026-12-14/p1/thumbnail"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted key = %v", err)
	}
	if err := s.DeletePrefix(ctx, "plan/day-photos/c1/"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"plan/day-photos/c1/2026-12-14/p1/original", "plan/day-photos/c1/2026-12-15/p2/original"} {
		if _, err := s.Get(ctx, k); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s after prefix delete: %v", k, err)
		}
	}
	if got, err := s.Get(ctx, "plan/day-photos/c2/2026-12-14/p3/original"); err != nil || len(got) == 0 {
		t.Fatalf("other calendar must stay: %v", err)
	}
}

/* exerciseList reads keys in pages of every size, and only below the folder it names. */
func exerciseList(t *testing.T, s Store) {
	ctx := context.Background()
	/* "-" comes before "/", so a walk by folder would put u1-b after u1. */
	want := []string{"plan/extractions/u1-b/x/source", "plan/extractions/u1/x/source", "plan/extractions/u1/y/source",
		"plan/extractions/u2/x/other", "plan/extractions/u2/x/source"}
	for _, k := range append([]string{"plan/day-photos/c1/2026-12-14/p1/original", "plan/extractions2/u1/x/source", "plan/gifticons/c1/g1/original"}, want...) {
		if err := s.Put(ctx, k, "text/plain", []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	for limit := 1; limit <= len(want)+1; limit++ {
		var got []string
		after := ""
		for {
			keys, err := s.List(ctx, "plan/extractions/", after, limit)
			if err != nil || len(keys) > limit {
				t.Fatalf("limit %d: %d keys, %v", limit, len(keys), err)
			}
			got = append(got, keys...)
			if len(keys) < limit {
				break
			}
			after = keys[len(keys)-1]
		}
		if !slices.Equal(got, want) {
			t.Errorf("limit %d: %v", limit, got)
		}
	}
	if keys, err := s.List(ctx, "plan/nothing/", "", 10); err != nil || len(keys) != 0 {
		t.Errorf("an empty folder: %v, %v", keys, err)
	}
	for _, prefix := range []string{"", "/", "plan", "plan/extractions", "../", "plan/../"} {
		if keys, err := s.List(ctx, prefix, "", 10); err == nil {
			t.Errorf("%q was listed: %v", prefix, keys)
		}
	}
}

func TestLocal(t *testing.T) {
	exercise(t, NewLocal(t.TempDir()))
	exerciseList(t, NewLocal(t.TempDir()))
}

/* fakeS3 is a path-style bucket that checks every request is signed and pages lists by two. */
type fakeS3 struct {
	mu   sync.Mutex
	objs map[string][]byte
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=ak/") || r.Header.Get("X-Amz-Content-Sha256") == "" {
		http.Error(w, "unsigned", http.StatusForbidden)
		return
	}
	key, inBucket := strings.CutPrefix(r.URL.Path, "/bkt/")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/bkt" && r.URL.Query().Get("list-type") == "2":
		var keys []string
		for k := range f.objs {
			if strings.HasPrefix(k, r.URL.Query().Get("prefix")) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		start := sort.Search(len(keys), func(i int) bool { return keys[i] > r.URL.Query().Get("start-after") })
		if tok := r.URL.Query().Get("continuation-token"); tok != "" {
			start = sort.SearchStrings(keys, tok)
		}
		end := min(start+2, len(keys))
		var b strings.Builder
		b.WriteString("<ListBucketResult>")
		for _, k := range keys[start:end] {
			b.WriteString("<Contents><Key>" + k + "</Key></Contents>")
		}
		if end < len(keys) {
			b.WriteString("<IsTruncated>true</IsTruncated><NextContinuationToken>" + keys[end] + "</NextContinuationToken>")
		}
		b.WriteString("</ListBucketResult>")
		_, _ = w.Write([]byte(b.String()))
	case !inBucket:
		http.NotFound(w, r)
	case r.Method == http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		f.objs[key] = body
	case r.Method == http.MethodGet:
		b, ok := f.objs[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	case r.Method == http.MethodDelete:
		delete(f.objs, key)
		w.WriteHeader(http.StatusNoContent)
	}
}

func TestS3(t *testing.T) {
	srv := httptest.NewServer(&fakeS3{objs: map[string][]byte{}})
	defer srv.Close()
	exercise(t, NewS3(srv.URL, "us-east-1", "bkt", "ak", "sk"))
	other := httptest.NewServer(&fakeS3{objs: map[string][]byte{}})
	defer other.Close()
	exerciseList(t, NewS3(other.URL, "us-east-1", "bkt", "ak", "sk"))
}

func TestS3ReportsServerErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "AccessDenied", http.StatusForbidden)
	}))
	defer srv.Close()
	err := NewS3(srv.URL, "us-east-1", "bkt", "ak", "sk").Put(context.Background(), "a/b", "image/jpeg", []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v", err)
	}
}
