// Package dividend is the dividends a user received: it collects them from the transactions of
// the user's Toss accounts into inv_dividend_receipt, once each, and answers the yearly summary
// and the list.
package dividend

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Receipt is one row of inv_dividend_receipt. Amounts are in Currency, as Toss gave them; a nil
// one is one Toss did not give.
type Receipt struct {
	ID          string
	UserID      string
	BrokerCode  string
	BrokerKeyID string
	AccountRef  string
	TxKey       string
	StockCode   string
	StockName   *string
	PayDate     time.Time
	Currency    string
	Gross       *jv.Decimal
	Tax         *jv.Decimal
	Net         *jv.Decimal
	// Cancelled is a dividend that was cancelled, or the line that cancelled it. Neither counts.
	Cancelled bool
}

// contentOf is what tells one dividend line from another. Toss gives a transaction no id, so its
// content stands in: the account, the days and times, the stock, the currency, every amount and
// whether it is a cancellation. The ISIN names the stock when there is one, since a ticker may be
// renamed. The exchange rate is left out: Toss says it may be missing.
func contentOf(accountRef string, t broker.Transaction) string {
	at := t.TransactionTime
	if inst, ok := broker.ParseTossInstant(at); ok {
		at = inst.UTC().Format(time.RFC3339Nano)
	}
	stock := t.ISIN
	if stock == "" {
		stock = t.StockCode
	}
	currency := ""
	if t.Currency != nil {
		currency = *t.Currency
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{accountRef, t.SettlementDate, at, stock, currency,
		number(t.Amount), number(t.Fee), number(t.Tax), number(t.NetAmount), strconv.FormatBool(t.Cancelled)}, "\x00")))
	return hex.EncodeToString(sum[:])
}

// number writes equal amounts the same way ("3610" and "3610.00").
func number(d *jv.Decimal) string {
	if d == nil {
		return "-"
	}
	return d.Trimmed().PlainString()
}

// tally counts the lines of a collection by content. Two lines with the same content are two
// dividends when they stand on one page. On two pages they may be one line that a new
// transaction pushed over the edge between the pages, so those are looked at again (doubtful).
type tally struct {
	ref   string
	order []string
	lines map[string]*tallied
}

type tallied struct {
	tx     broker.Transaction
	pages  int
	last   int
	onPage int
	/* most is the largest count on a single page, all the count over every page */
	most, all int
}

func newTally(accountRef string) *tally { return &tally{ref: accountRef, lines: map[string]*tallied{}} }

// add counts the dividends of one page; other lines are left out.
func (y *tally) add(page int, items []broker.Transaction) {
	for _, t := range items {
		if t.Type != broker.TxDividend || t.Pending {
			continue
		}
		key := contentOf(y.ref, t)
		l := y.lines[key]
		if l == nil {
			l = &tallied{tx: t, last: -1}
			y.lines[key] = l
			y.order = append(y.order, key)
		}
		if l.last != page {
			l.last, l.onPage = page, 0
			l.pages++
		}
		l.onPage++
		l.all++
		l.most = max(l.most, l.onPage)
	}
}

// doubtful is the days that have a line with the same content on more than one page.
func (y *tally) doubtful() []string {
	var days []string
	seen := map[string]bool{}
	for _, key := range y.order {
		if l := y.lines[key]; l.pages > 1 && !seen[l.tx.SettlementDate] {
			seen[l.tx.SettlementDate] = true
			days = append(days, l.tx.SettlementDate)
		}
	}
	return days
}

// settle takes the counts of one doubtful day from a reading of that day alone. When even that
// took more than one page, a line counts as often as it stands on a single page.
func (y *tally) settle(day *tally) {
	for key, l := range y.lines {
		if l.pages < 2 {
			continue
		}
		if d := day.lines[key]; d != nil {
			l.all = d.most
			l.pages = 1
		}
	}
}

// receipts turns the lines into rows, the plain dividends first and the cancellations after
// them. The key of a row is its content and its place among the lines of the same content, so
// the same reading always gives the same keys. bad counts the lines whose day does not read.
func (y *tally) receipts(k broker.Key) (rows []Receipt, bad int) {
	var cancels []Receipt
	for _, key := range y.order {
		l := y.lines[key]
		day, err := time.Parse(time.DateOnly, l.tx.SettlementDate)
		if err != nil {
			bad += l.all
			continue
		}
		n := l.all
		if l.pages > 1 {
			n = l.most
		}
		currency := broker.KRW
		if l.tx.Currency != nil {
			currency = *l.tx.Currency
		}
		for i := range n {
			r := Receipt{UserID: k.UserID, BrokerCode: k.BrokerCode, BrokerKeyID: k.ID, AccountRef: y.ref,
				TxKey: key + "-" + strconv.Itoa(i+1), StockCode: l.tx.StockCode, PayDate: day, Currency: currency,
				Gross: l.tx.Amount, Tax: l.tx.Tax, Net: l.tx.NetAmount, Cancelled: l.tx.Cancelled}
			if r.Cancelled {
				cancels = append(cancels, r)
			} else {
				rows = append(rows, r)
			}
		}
	}
	return append(rows, cancels...), bad
}
