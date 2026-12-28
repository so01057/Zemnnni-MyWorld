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
	if len(names) != 11 || LastFlyway != 5 {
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

// The hand-written holdings table comes with a Down that drops only itself, and touches no
// other table.
func TestManualHoldingTable(t *testing.T) {
	raw, err := fs.ReadFile(FS, "00007_manual_holding.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "-- +goose Down")
	if !ok || !strings.HasPrefix(up, "-- +goose Up") {
		t.Fatal("00007 needs an Up and a Down")
	}
	if strings.TrimSpace(down) != "DROP TABLE IF EXISTS inv_manual_holding;" {
		t.Fatalf("down = %q", down)
	}
	for _, want := range []string{
		"CREATE TABLE inv_manual_holding (",
		"CONSTRAINT inv_manual_holding_pkey PRIMARY KEY (id)",
		"CONSTRAINT ck_inv_manual_holding_quantity CHECK (quantity > 0)",
		"CONSTRAINT ck_inv_manual_holding_avg_price CHECK (avg_price > 0)",
		"CREATE UNIQUE INDEX uq_inv_manual_holding_user_label_stock",
		"(user_id, account_label, stock_code) WHERE use_yn = 'Y'",
	} {
		if !strings.Contains(up, want) {
			t.Errorf("%q missing", want)
		}
	}
	if regexp.MustCompile(`(?i)\b(ALTER|DROP|DELETE|UPDATE|TRUNCATE)\b`).MatchString(stripComment(up)) {
		t.Error("the Up must not change an existing table")
	}
}

func stripComment(sql string) string {
	return regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(sql, "")
}

// The quantity of a hand-written holding becomes a decimal in place: one ALTER of that column,
// with a Down that goes back to whole numbers only when no row holds a fraction.
func TestManualHoldingFractionalQuantity(t *testing.T) {
	raw, err := fs.ReadFile(FS, "00008_manual_holding_fractional_quantity.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "-- +goose Down")
	if !ok || !strings.HasPrefix(up, "-- +goose Up") {
		t.Fatal("00008 needs an Up and a Down")
	}
	if got := strings.TrimSpace(stripComment(strings.TrimPrefix(up, "-- +goose Up"))); got !=
		"ALTER TABLE inv_manual_holding ALTER COLUMN quantity TYPE numeric(24,8);" {
		t.Fatalf("up = %q", got)
	}
	down = stripComment(down)
	guard := strings.Index(down, "quantity <> trunc(quantity)")
	raise := strings.Index(down, "RAISE EXCEPTION")
	back := strings.Index(down, "ALTER TABLE inv_manual_holding ALTER COLUMN quantity TYPE bigint;")
	if guard < 0 || raise < guard || back < raise {
		t.Fatalf("the Down must refuse fractions before it changes the column: %q", down)
	}
	if !strings.Contains(down, "-- +goose StatementBegin") || !strings.Contains(down, "-- +goose StatementEnd") {
		t.Fatal("the DO block of the Down needs goose statement marks")
	}
	for _, sql := range []string{up, down} {
		if regexp.MustCompile(`(?i)\b(DROP|DELETE|UPDATE|TRUNCATE|CREATE)\b`).MatchString(stripComment(sql)) {
			t.Errorf("00008 must change the type of one column and nothing else: %q", sql)
		}
		if strings.Count(sql, "inv_") != strings.Count(sql, "inv_manual_holding") {
			t.Errorf("00008 names another table: %q", sql)
		}
	}
}

// 00009 makes the two dividend tables and adds one empty column, and its Down takes back exactly
// that. The key of a received dividend is unique per user.
func TestDividendTables(t *testing.T) {
	raw, err := fs.ReadFile(FS, "00009_dividend.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "-- +goose Down")
	if !ok || !strings.HasPrefix(up, "-- +goose Up") {
		t.Fatal("00009 needs an Up and a Down")
	}
	up, down = stripComment(up), stripComment(down)
	for _, want := range []string{
		"CREATE TABLE inv_dividend_receipt (",
		"CONSTRAINT uq_inv_dividend_receipt_user_tx UNIQUE (user_id, toss_tx_key)",
		"CONSTRAINT ck_inv_dividend_receipt_cancel_yn CHECK (cancel_yn IN ('Y', 'N'))",
		"CREATE TABLE inv_dividend_sync (",
		"ADD COLUMN dividend_per_share numeric(24,8)",
		"CHECK (dividend_per_share >= 0)",
	} {
		if !strings.Contains(up, want) {
			t.Errorf("%q missing", want)
		}
	}
	if regexp.MustCompile(`(?i)\b(DROP|DELETE|UPDATE|TRUNCATE)\b`).MatchString(up) || strings.Count(up, "ALTER TABLE") != 1 {
		t.Error("the Up changes more than it should")
	}
	dropped := regexp.MustCompile(`DROP TABLE IF EXISTS (\w+);`).FindAllStringSubmatch(down, -1)
	if len(dropped) != 2 || dropped[0][1] != "inv_dividend_sync" || dropped[1][1] != "inv_dividend_receipt" ||
		!strings.Contains(down, "DROP COLUMN IF EXISTS dividend_per_share;") {
		t.Errorf("down = %q", down)
	}
}

// 00010 adds four columns to the two dividend tables without touching a row, and its Down takes
// back exactly those.
func TestDividendListedColumns(t *testing.T) {
	raw, err := fs.ReadFile(FS, "00010_dividend_listed.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "-- +goose Down")
	if !ok || !strings.HasPrefix(up, "-- +goose Up") {
		t.Fatal("00010 needs an Up and a Down")
	}
	up, down = stripComment(up), stripComment(down)
	columns := func(sql, verb string) string {
		var out []string
		for _, m := range regexp.MustCompile(verb+` (\w+)`).FindAllStringSubmatch(sql, -1) {
			out = append(out, m[1])
		}
		return strings.Join(out, " ")
	}
	if got := columns(up, "ADD COLUMN"); got != "seen_dt missed_dt gone_yn whole_dt" {
		t.Errorf("added: %s", got)
	}
	if got := columns(down, "DROP COLUMN IF EXISTS"); got != "whole_dt gone_yn missed_dt seen_dt" {
		t.Errorf("dropped: %s", got)
	}
	if !strings.Contains(up, "gone_yn character varying(1) DEFAULT 'N' NOT NULL") || !strings.Contains(up, "CHECK (gone_yn IN ('Y', 'N'))") {
		t.Error("gone_yn must be Y or N, N for the rows already there")
	}
	if regexp.MustCompile(`(?i)\b(DROP|DELETE|UPDATE|TRUNCATE|CREATE)\b`).MatchString(up) || regexp.MustCompile(`(?i)\b(DELETE|UPDATE|TRUNCATE|TABLE IF)\b`).MatchString(down) {
		t.Error("00010 must only add and drop its columns")
	}
}

// 00011 deletes the API paths of the brokers that are no longer called and nothing else; the keys
// users registered for them stay. Its Down puts back what the old code seeded.
func TestUnusedBrokerPathsAreDropped(t *testing.T) {
	raw, err := fs.ReadFile(FS, "00011_drop_unused_broker_paths.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "-- +goose Down")
	if !ok || !strings.HasPrefix(up, "-- +goose Up") {
		t.Fatal("00011 needs an Up and a Down")
	}
	if got := strings.TrimSpace(stripComment(strings.TrimPrefix(up, "-- +goose Up"))); got !=
		"DELETE FROM inv_broker_api_config WHERE broker_code IN ('KIS', 'KIWOOM');" {
		t.Fatalf("up = %q", got)
	}
	down = strings.TrimSpace(stripComment(down))
	if !strings.HasPrefix(down, "INSERT INTO inv_broker_api_config (") || !strings.HasSuffix(down, "ON CONFLICT DO NOTHING;") ||
		strings.Count(down, "'01KISAPICONFIG") != 3 || strings.Count(down, ";") != 1 {
		t.Fatalf("down = %q", down)
	}
}
