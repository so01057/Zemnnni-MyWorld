package migrations

import (
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestVersionsAreContiguous(t *testing.T) {
	names, err := fs.Glob(FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		v, err := strconv.Atoi(name[:5])
		if err != nil || v != i+1 {
			t.Fatalf("%s: want version %d", name, i+1)
		}
	}
	if len(names) != 6 || LastFlyway != 5 {
		t.Fatalf("%d files, LastFlyway %d: goose-only changes start after the Flyway versions", len(names), LastFlyway)
	}
}

// The state table holds exactly the columns notification.Repository PutState and TakeState
// use, and is created only when missing so a hand-made production table survives.
func TestKakaoOAuthStateTable(t *testing.T) {
	raw, err := fs.ReadFile(FS, "00006_kakao_oauth_state.sql")
	if err != nil {
		t.Fatal(err)
	}
	/* a Windows checkout (core.autocrlf) gives the .sql file CRLF line ends */
	sql := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.Contains(sql, "-- +goose Up") || strings.Contains(sql, "-- +goose Down") {
		t.Fatal("00006 must be an Up-only goose file")
	}
	if !strings.Contains(sql, "CREATE TABLE IF NOT EXISTS inv_kakao_oauth_state (") {
		t.Fatal("00006 must create the table only when missing")
	}
	want := map[string]string{
		"state":      "character varying(64) NOT NULL",
		"user_id":    "character varying(26) NOT NULL",
		"expires_at": "timestamp(6) without time zone NOT NULL",
		"create_dt":  "timestamp(6) without time zone NOT NULL",
	}
	col := regexp.MustCompile(`(?m)^\s{4}([a-z_]+) (.+?),?$`)
	got := map[string]string{}
	for _, m := range col.FindAllStringSubmatch(sql, -1) {
		got[m[1]] = m[2]
	}
	if len(got) != len(want) {
		t.Fatalf("columns = %v", got)
	}
	for name, typ := range want {
		if got[name] != typ {
			t.Errorf("%s = %q, want %q", name, got[name], typ)
		}
	}
	if !strings.Contains(sql, "CONSTRAINT inv_kakao_oauth_state_pkey PRIMARY KEY (state)") {
		t.Error("primary key on state, named like the other inv_ tables")
	}
}
