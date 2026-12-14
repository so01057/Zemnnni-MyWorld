package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/content"
)

// TestEveryPostFileIsMigrated fails when a file under blog/posts has no migration: the server
// no longer reads those files, so such a post would never appear. Fix it with
// `go run ./cmd/postsql -slug <slug> > migrations/000NN_post_<slug>.sql`.
func TestEveryPostFileIsMigrated(t *testing.T) {
	posts, err := content.LoadPosts(os.DirFS("../../../blog/posts"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("../../migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	for _, p := range posts {
		if !strings.Contains(all.String(), "\n-- "+p.Slug+"\n") {
			t.Errorf("blog/posts/%s has no migration", p.Dir)
		}
	}
}

func TestOnePostIsIdempotentSQL(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, "../../../blog/posts", "", "go-first-service"); err != nil {
		t.Fatal(err)
	}
	sql := out.String()
	for _, want := range []string{"ON CONFLICT (slug) DO UPDATE", "ON CONFLICT (name) DO NOTHING", "'01M99F6D00HG1JYPBX66QTYE0V'"} {
		if !strings.Contains(sql, want) {
			t.Errorf("SQL lacks %q", want)
		}
	}
	if strings.Contains(sql, "bl_category") {
		t.Error("-slug must not touch categories")
	}
}
