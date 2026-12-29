package dayphoto

import (
	"regexp"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/* A row shows ImageFolder only while that folder is of its version, and its version's folder otherwise. */
func TestImagePrefix(t *testing.T) {
	const photo = "plan/day-photos/c/2026-12-14/p/"
	for _, tc := range []struct {
		name          string
		folder        *string
		folderVersion *int
		want          string
	}{
		{"never replaced", nil, nil, "v7/"},
		{"replaced", platform.Ptr("rx"), platform.Ptr(7), "rx/"},
		{"replaced again by a server without the column", platform.Ptr("rx"), platform.Ptr(6), "v7/"},
		{"folder without its version", platform.Ptr("rx"), nil, "v7/"},
	} {
		p := Photo{ID: "p", CalendarID: "c", Date: jtime.Day(2026, 12, 14), ImageVersion: 7, ImageFolder: tc.folder, ImageFolderVersion: tc.folderVersion}
		if got := imagePrefix(p); got != photo+tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, photo+tc.want)
		}
	}
}

func TestNewImageFolder(t *testing.T) {
	form := regexp.MustCompile(`^r[0-9a-f]{32}$`)
	seen := map[string]bool{}
	for range 1000 {
		name := newImageFolder()
		if !form.MatchString(name) || seen[name] {
			t.Fatalf("folder %q, taken before: %v", name, seen[name])
		}
		seen[name] = true
	}
}
