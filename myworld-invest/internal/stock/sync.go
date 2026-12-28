package stock

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/transform"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Syncer is StockMasterSyncService: search plus the listing sync from KIND (domestic) and
// the Nasdaq symbol directory (US).
type Syncer struct {
	repo      *Repository
	kindURL   string
	nasdaqURL string
}

func NewSyncer(repo *Repository, kindURL, nasdaqURL string) *Syncer {
	return &Syncer{repo: repo, kindURL: kindURL, nasdaqURL: nasdaqURL}
}

// maxQuery is how many characters a search may have, without the blanks around it.
const maxQuery = 150

var errQueryTooLong = &response.Error{Status: http.StatusBadRequest, Code: "COMMON400",
	Detail: fmt.Sprintf("검색어는 %d자까지 적을 수 있어요.", maxQuery)}

// searchText is the query without the blanks around it, or errQueryTooLong.
func searchText(q string) (string, error) {
	typed := jv.Trim(q)
	if utf8.RuneCountInString(typed) > maxQuery {
		return "", errQueryTooLong
	}
	return typed, nil
}

// Search returns [] for a blank query, else the matches of the trimmed query as it was typed. A
// ticker with a one-letter share class typed another way (brk-b, brk/b) is looked for in the form
// the master stores as well (see masterCode); what only that finds comes after the others.
func (s *Syncer) Search(ctx context.Context, q string) ([]SearchResult, error) {
	if jv.IsBlank(q) {
		return []SearchResult{}, nil
	}
	typed, err := searchText(q)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.Search(ctx, typed)
	if err != nil {
		return nil, err
	}
	if code := masterCode(typed); !strings.EqualFold(code, typed) {
		more, err := s.repo.Search(ctx, code)
		if err != nil {
			return nil, err
		}
		rows = addNew(rows, more)
	}
	out := make([]SearchResult, 0, len(rows))
	for _, m := range rows {
		out = append(out, toSearchResult(m))
	}
	return out, nil
}

// addNew puts the stocks of more that rows does not have after it, up to searchMax in all.
func addNew(rows, more []Master) []Master {
	for _, m := range more {
		if len(rows) >= searchMax {
			break
		}
		if !slices.ContainsFunc(rows, func(x Master) bool { return x.StockCode == m.StockCode }) {
			rows = append(rows, m)
		}
	}
	return rows
}

// InitOnStartup fills an empty master (everything) or one without KR stocks (KIND only).
func (s *Syncer) InitOnStartup(ctx context.Context) {
	total, domestic, err := s.repo.Counts(ctx)
	if err != nil {
		slog.Error("[StockMasterSyncService] 초기화 실패", "err", err)
		return
	}
	switch {
	case total == 0:
		slog.Info("[StockMasterSyncService] DB 비어있음 — 전체 동기화 시작")
		s.SyncAll(ctx)
	case domestic == 0:
		slog.Info("[StockMasterSyncService] 국내 종목 없음 — KIND 동기화")
		s.syncKind(ctx)
	default:
		slog.Info("[StockMasterSyncService] DB 존재 — 동기화 건너뜀", "total", total, "domestic", domestic)
	}
}

// SyncAll is the weekly full sync (Monday 01:00 server time) and the manual sync.
func (s *Syncer) SyncAll(ctx context.Context) {
	slog.Info("[StockMasterSyncService] 종목 마스터 전체 동기화 시작")
	domestic := s.syncKind(ctx)
	nasdaq := s.syncNasdaq(ctx, "/dynamic/SymDir/nasdaqlisted.txt", true)
	others := s.syncNasdaq(ctx, "/dynamic/SymDir/otherlisted.txt", false)
	slog.Info("[StockMasterSyncService] 동기화 완료", "domestic", domestic, "nasdaq", nasdaq, "nyseAmex", others)
}

var errTooLarge = errors.New("[StockMasterSyncService] response exceeds the buffer limit")

func fetch(ctx context.Context, url string, limit int, headers ...string) ([]byte, error) {
	raw, err := httpx.Call(ctx, "GET", url, nil, headers...)
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, errTooLarge
	}
	return raw, nil
}

var (
	trPat  = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
	tdPat  = regexp.MustCompile(`(?is)<td[^>]*>(.*?)</td>`)
	tagPat = regexp.MustCompile(`<[^>]+>`)
)

// ParseKind reads the KIND listed-company table (EUC-KR HTML): name, market, code columns
// after a header row. Only KRX codes (see CountryOf) with a name are kept.
func ParseKind(raw []byte) ([]Row, error) {
	html, err := io.ReadAll(transform.NewReader(bytes.NewReader(raw), korean.EUCKR.NewDecoder()))
	if err != nil {
		return nil, err
	}
	var rows []Row
	for i, tr := range trPat.FindAllStringSubmatch(string(html), -1) {
		if i == 0 {
			continue
		}
		var cells []string
		for _, td := range tdPat.FindAllStringSubmatch(tr[1], -1) {
			cells = append(cells, jv.Trim(tagPat.ReplaceAllString(td[1], "")))
		}
		if len(cells) < 3 {
			continue
		}
		name, mkt, code := cells[0], cells[1], cells[2]
		code = strings.ToUpper(code)
		if !isKoreanCode(code) || jv.IsBlank(name) {
			continue
		}
		market := "KOSPI"
		if strings.Contains(mkt, "코스닥") {
			market = "KOSDAQ"
		}
		stockType := "STOCK"
		if IsKrEtfName(name) {
			stockType = "ETF"
		}
		rows = append(rows, Row{Code: code, NameKr: jv.Cap(name, 100), NameEn: "", Market: market, Country: "KR", StockType: stockType})
	}
	return rows, nil
}

func (s *Syncer) syncKind(ctx context.Context) int {
	n, err := func() (int, error) {
		raw, err := fetch(ctx, s.kindURL+"/corpgeneral/corpList.do?method=download&searchType=13", 5<<20, "User-Agent", "Mozilla/5.0")
		if err != nil || len(raw) == 0 {
			return 0, err
		}
		rows, err := ParseKind(raw)
		if err != nil {
			return 0, err
		}
		if len(rows) > 0 {
			if err := s.repo.Upsert(ctx, rows, httpx.Now()); err != nil {
				return 0, err
			}
		}
		slog.Info("[StockMasterSyncService] KIND 국내 종목 동기화", "count", len(rows))
		return len(rows), nil
	}()
	if err != nil {
		slog.Error("[StockMasterSyncService] KIND 동기화 실패", "err", err)
		return 0
	}
	return n
}

// tickerPat takes a plain ticker and one with a one-letter share class (BRK.B). Preferred shares
// ($) and longer suffixes (.WS) do not match.
var tickerPat = regexp.MustCompile(`^[A-Za-z]{1,7}(\.[A-Za-z])?$`)

// notShareClass are the suffixes of units, warrants and rights, which the search leaves out.
var notShareClass = []string{".U", ".W", ".R"}

// notShareCQS marks a warrant (.WS), a unit (.U) or a right (a small r) in the CQS Symbol of
// otherlisted.txt, whose own symbol can look like a share class (NE.A is NE.WS.A there).
var notShareCQS = regexp.MustCompile(`\.(WS|U)([.w]|$)|^[A-Z]+r`)

func isTicker(symbol string) bool {
	upper := strings.ToUpper(symbol)
	return tickerPat.MatchString(symbol) &&
		!slices.ContainsFunc(notShareClass, func(s string) bool { return strings.HasSuffix(upper, s) })
}

// ParseNasdaq reads a pipe-separated symbol directory file. nasdaqlisted.txt has Test Issue in
// column 3 and ETF in 6; otherlisted.txt has the exchange in 2, the CQS symbol in 3, ETF in 4 and
// Test Issue in 6.
func ParseNasdaq(body string, nasdaqFile bool) []Row {
	lines := strings.Split(body, "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var rows []Row
	for i := 1; i < len(lines); i++ {
		line := jv.Trim(lines[i])
		if line == "" || strings.HasPrefix(line, "File Creation") {
			continue
		}
		cols := strings.Split(line, "|")
		if len(cols) < 6 {
			continue
		}
		symbol, name := jv.Trim(cols[0]), jv.Trim(cols[1])
		if !isTicker(symbol) || !nasdaqFile && notShareCQS.MatchString(jv.Trim(cols[3])) {
			continue
		}
		col := func(i int) string {
			if len(cols) > i {
				return jv.Trim(cols[i])
			}
			return ""
		}
		testIssue, etf := col(6) == "Y", col(4) == "Y"
		if nasdaqFile {
			testIssue, etf = col(3) == "Y", col(6) == "Y"
		}
		if testIssue {
			continue
		}
		stockType := "STOCK"
		if etf {
			stockType = "ETF"
		}
		market := "NASDAQ"
		if !nasdaqFile {
			switch jv.Trim(cols[2]) {
			case "N":
				market = "NYSE"
			case "A":
				market = "AMEX"
			case "P":
				market = "NYSE ARCA"
			default:
				market = "US"
			}
		}
		rows = append(rows, Row{Code: symbol, NameKr: "", NameEn: jv.Cap(name, 149), Market: market, Country: "US", StockType: stockType})
	}
	return rows
}

func (s *Syncer) syncNasdaq(ctx context.Context, path string, nasdaqFile bool) int {
	n, err := func() (int, error) {
		raw, err := fetch(ctx, s.nasdaqURL+path, 10<<20)
		if err != nil || jv.IsBlank(string(raw)) {
			return 0, err
		}
		rows := ParseNasdaq(string(raw), nasdaqFile)
		if len(rows) > 0 {
			if err := s.repo.Upsert(ctx, rows, httpx.Now()); err != nil {
				return 0, err
			}
			label := "NYSE/AMEX"
			if nasdaqFile {
				label = "NASDAQ"
			}
			slog.Info("[StockMasterSyncService] 동기화", "file", label, "count", len(rows))
		}
		return len(rows), nil
	}()
	if err != nil {
		slog.Error("[StockMasterSyncService] Nasdaq FTP 동기화 실패", "path", path, "err", err)
		return 0
	}
	return n
}

var (
	krEtfPrefixes = []string{"KODEX", "TIGER", "KBSTAR", "ARIRANG", "HANARO", "ACE", "SOL", "KOSEF", "KINDEX", "TIMEFOLIO"}
	krEtfWords    = []string{"마이티", "파워", "히어로즈"}
)

// IsKrEtfName tells a domestic ETF by its brand prefix. The Korean brands are common words,
// so they count only as "brand + space + product".
func IsKrEtfName(name string) bool {
	for _, p := range krEtfPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	for _, b := range krEtfWords {
		if strings.HasPrefix(name, b+" ") {
			return true
		}
	}
	return false
}
