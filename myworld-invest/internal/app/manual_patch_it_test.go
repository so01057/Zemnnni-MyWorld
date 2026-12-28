package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/holding"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
)

/* Every user, stock, price and amount below is made up. */

// patchBed is the hand-written holdings API on a real Postgres, without the rest of the service.
type patchBed struct {
	t    *testing.T
	pool *pgxpool.Pool
	url  string
}

const (
	patchOwner    = "01ITPATCHOWNER000000000000"
	patchStranger = "01ITPATCHSTRANGER000000000"
	/* itStockGone is in the master but no longer in use */
	itStockGone = "000009"
)

func newPatchBed(t *testing.T, database string) *patchBed {
	t.Helper()
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL(t), database)
	if _, err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO inv_stock_master (stock_code, name_kr, name_en, market, country, stock_type, use_yn) VALUES
		($1, '가짜전자', '', 'KOSPI', 'KR', 'STOCK', 'Y'), ($2, '', 'Made Up Inc', 'NASDAQ', 'US', 'STOCK', 'Y'),
		($3, '없어진전자', '', 'KOSPI', 'KR', 'STOCK', 'N')`, itStockKR, itStockUS, itStockGone); err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	holding.NewHandler(holding.NewService(holding.NewRepository(pool), stock.NewRepository(pool), nil)).Routes(r)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return &patchBed{t: t, pool: pool, url: srv.URL + "/api/v1/invest/manual-holdings"}
}

type patchAnswer struct {
	status int
	body   map[string]any
	err    error
}

func (a patchAnswer) data() map[string]any {
	m, _ := a.body["data"].(map[string]any)
	return m
}

/* send may run beside the test: it reports instead of failing. */
func (b *patchBed) send(user, method, path string, body any) patchAnswer {
	raw, err := json.Marshal(body)
	if err != nil {
		return patchAnswer{err: err}
	}
	req, err := http.NewRequest(method, b.url+path, bytes.NewReader(raw))
	if err != nil {
		return patchAnswer{err: err}
	}
	req.Header.Set(authheader.HeaderUserID, user)
	req.Header.Set(authheader.HeaderUserRole, authheader.RoleUser)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return patchAnswer{err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	out := patchAnswer{status: resp.StatusCode, body: map[string]any{}}
	text, err := io.ReadAll(resp.Body)
	if err != nil {
		return patchAnswer{err: err}
	}
	out.err = json.Unmarshal(text, &out.body)
	return out
}

func (b *patchBed) want(a patchAnswer, status int, code string) patchAnswer {
	b.t.Helper()
	if a.err != nil || a.status != status || code != "" && a.body["code"] != code {
		b.t.Fatalf("answer = %d %v %v, want %d %s", a.status, a.body, a.err, status, code)
	}
	return a
}

func (b *patchBed) patch(id string, body map[string]any, status int, code string) patchAnswer {
	b.t.Helper()
	return b.want(b.send(patchOwner, "PATCH", "/"+id, body), status, code)
}

/* add writes a row of the owner with every field filled and gives its id. */
func (b *patchBed) add(label, code string) string {
	b.t.Helper()
	a := b.want(b.send(patchOwner, "POST", "", map[string]any{"accountLabel": label, "stockCode": code, "quantity": "10.5",
		"avgPrice": "1000.25", "memo": "처음 메모", "dividendPerShare": "361.5"}), 200, "")
	return a.data()["id"].(string)
}

/* stored is the whole row as text; a null is absent. */
func (b *patchBed) stored(id string) map[string]string {
	b.t.Helper()
	var raw []byte
	if err := b.pool.QueryRow(context.Background(), `SELECT row_to_json(x) FROM (SELECT account_label AS "accountLabel", stock_code AS "stockCode",
		quantity::text AS quantity, avg_price::text AS "avgPrice", memo, dividend_per_share::text AS "dividendPerShare",
		modify_dt::text AS modified, modifier, use_yn AS used FROM inv_manual_holding WHERE id = $1) x`, id).Scan(&raw); err != nil {
		b.t.Fatal(err)
	}
	var fields map[string]*string
	if err := json.Unmarshal(raw, &fields); err != nil {
		b.t.Fatal(err)
	}
	out := map[string]string{}
	for k, v := range fields {
		if v != nil {
			out[k] = *v
		}
	}
	return out
}

/* same fails unless the row is before with only the fields of changed different; "" is a null. */
func (b *patchBed) same(id string, before, changed map[string]string) {
	b.t.Helper()
	want, got := maps.Clone(before), b.stored(id)
	for k, v := range changed {
		if v == "" {
			delete(want, k)
		} else {
			want[k] = v
		}
	}
	for _, m := range []map[string]string{want, got} {
		delete(m, "modified")
		delete(m, "modifier")
	}
	if !maps.Equal(want, got) {
		b.t.Fatalf("stored %v, want %v", got, want)
	}
}

/*
queued sends the requests one after another while the row is locked, so that they wait for it in
that order, then lets it go. Their answers come in the same order.
*/
func (b *patchBed) queued(id string, bodies ...map[string]any) []patchAnswer {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		b.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM inv_manual_holding WHERE id = $1 FOR UPDATE`, id); err != nil {
		b.t.Fatal(err)
	}
	answers := make([]chan patchAnswer, len(bodies))
	for i, body := range bodies {
		answers[i] = make(chan patchAnswer, 1)
		go func() { answers[i] <- b.send(patchOwner, "PATCH", "/"+id, body) }()
		for waiting := 0; waiting != i+1; time.Sleep(5 * time.Millisecond) {
			/* outside the transaction, which would see the same activity over and over */
			if err := b.pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
				WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
				b.t.Fatalf("request %d does not wait for the row: %v", i, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		b.t.Fatal(err)
	}
	out := make([]patchAnswer, len(bodies))
	for i := range answers {
		out[i] = <-answers[i]
	}
	return out
}

func TestIntegrationManualHoldingPatchFieldByField(t *testing.T) {
	b := newPatchBed(t, "myworld_invest_it_patch")
	id := b.add("키움", itStockKR)
	with := func(name string, v any) map[string]any {
		return map[string]any{"expectedStockCode": itStockKR, name: v}
	}

	/* one field at a time: the rest stays as it was */
	for _, c := range []struct {
		name   string
		value  any
		stored string
	}{
		{"accountLabel", " 연금 ", "연금"}, {"stockCode", itStockKR, itStockKR}, {"quantity", "0.25", "0.25000000"},
		{"avgPrice", 70000.5, "70000.50000000"}, {"memo", "새 메모", "새 메모"}, {"dividendPerShare", "12.5", "12.50000000"},
		{"memo", nil, ""}, {"dividendPerShare", nil, ""}, {"dividendPerShare", 0, "0.00000000"},
	} {
		before := b.stored(id)
		got := b.patch(id, with(c.name, c.value), 200, "").data()
		b.same(id, before, map[string]string{c.name: c.stored})
		after := b.stored(id)
		if after["modified"] == "" || after["modified"] == before["modified"] || after["modifier"] != patchOwner {
			t.Fatalf("%s: modified %q by %q", c.name, after["modified"], after["modifier"])
		}
		/* the answer is the stored row, as the list gives it */
		list := b.want(b.send(patchOwner, "GET", "", nil), 200, "").body["data"].([]any)
		one, _ := json.Marshal(got)
		other, _ := json.Marshal(list[0])
		if len(list) != 1 || !bytes.Equal(one, other) {
			t.Fatalf("%s: answer %s, list %s", c.name, one, other)
		}
	}

	/* a null or a wrong value is that field's error, and nothing is written */
	before := b.stored(id)
	for _, c := range []struct {
		name   string
		values []any
	}{
		{"accountLabel", []any{nil, "", "가나다라마바사아자차카타파하가나다라마바사", "키\x00움"}},
		{"stockCode", []any{nil, ""}},
		{"quantity", []any{nil, 0, -1, "0.123456789"}},
		{"avgPrice", []any{nil, 0, "1000000000000"}},
		{"memo", []any{string(bytes.Repeat([]byte("a"), 101)), "가\x01"}},
		{"dividendPerShare", []any{-1, "0.123456789"}},
		{"expectedStockCode", []any{nil, " "}},
	} {
		for _, v := range c.values {
			body := with(c.name, v)
			errs, _ := b.patch(id, body, 400, "COMMON400").body["errors"].(map[string]any)
			if len(errs) != 1 || errs[c.name] == nil {
				t.Errorf("%s = %v: errors %v", c.name, v, errs)
			}
		}
	}
	/* one wrong field holds back the right ones */
	half := with("quantity", 0)
	half["memo"], half["avgPrice"] = "저장되면 안 됨", 5
	b.patch(id, half, 400, "COMMON400")
	b.patch(id, with("quantity", "abc"), 400, "COMMON400")
	b.patch(id, map[string]any{"memo": "본 종목 없음"}, 400, "COMMON400")
	b.patch(id, map[string]any{}, 400, "COMMON400")
	/* nothing to change is a 200 with the row, but not for a screen that shows another stock */
	if got := b.patch(id, map[string]any{"expectedStockCode": itStockKR}, 200, "").data(); got["id"] != id || got["quantityText"] != "0.25" {
		t.Fatalf("empty body = %v", got)
	}
	b.patch(id, map[string]any{"expectedStockCode": itStockUS}, 409, "INV028")
	moved := b.patch(id, map[string]any{"expectedStockCode": itStockUS, "avgPrice": 5}, 409, "INV028")
	if moved.body["detail"] != "다른 곳에서 종목이 바뀌었어요. 목록을 다시 불러온 뒤 고쳐 주세요." {
		t.Fatalf("detail = %v", moved.body["detail"])
	}
	if after := b.stored(id); !maps.Equal(before, after) {
		t.Fatalf("refused requests changed %v to %v", before, after)
	}

	/* a stock that left the master holds back only a request that sends the stock */
	if _, err := b.pool.Exec(context.Background(), `UPDATE inv_stock_master SET use_yn = 'N' WHERE stock_code = $1`, itStockKR); err != nil {
		t.Fatal(err)
	}
	b.patch(id, with("memo", "그래도 메모"), 200, "")
	b.patch(id, with("stockCode", itStockKR), 400, "COMMON400")
	b.same(id, before, map[string]string{"memo": "그래도 메모"})
}

func TestIntegrationManualHoldingPatchOtherStock(t *testing.T) {
	b := newPatchBed(t, "myworld_invest_it_patch_stock")
	id := b.add("키움", itStockKR)
	move := func(extra map[string]any) map[string]any {
		body := map[string]any{"expectedStockCode": itStockKR, "stockCode": itStockUS, "quantity": 3, "avgPrice": 120}
		maps.Copy(body, extra)
		return body
	}
	before := b.stored(id)
	for _, missing := range []string{"quantity", "avgPrice"} {
		body := move(nil)
		delete(body, missing)
		errs, _ := b.patch(id, body, 400, "COMMON400").body["errors"].(map[string]any)
		if len(errs) != 1 || errs[missing] == nil {
			t.Errorf("without %s: errors %v", missing, errs)
		}
	}
	for _, code := range []string{"NOSUCH", itStockGone} {
		errs, _ := b.patch(id, move(map[string]any{"stockCode": code}), 400, "COMMON400").body["errors"].(map[string]any)
		if len(errs) != 1 || errs["stockCode"] == nil {
			t.Errorf("to %s: errors %v", code, errs)
		}
	}
	b.same(id, before, nil)

	/* the dividend of the stock before goes, the label and the memo stay */
	got := b.patch(id, move(nil), 200, "").data()
	if got["stockName"] != "Made Up Inc" || got["currency"] != "USD" || got["market"] != "NASDAQ" || got["dividendPerShare"] != nil {
		t.Fatalf("moved = %v", got)
	}
	b.same(id, before, map[string]string{"stockCode": itStockUS, "quantity": "3.00000000", "avgPrice": "120.00000000", "dividendPerShare": ""})

	/* one sent along is written, also when only an empty one was to be filled */
	for label, extra := range map[string]map[string]any{
		"함께": {"dividendPerShare": "2.5"}, "비었을 때만": {"dividendPerShare": "2.5", "dividendOnlyIfEmpty": true},
	} {
		other := b.add(label, itStockKR)
		b.patch(other, move(extra), 200, "")
		if row := b.stored(other); row["stockCode"] != itStockUS || row["dividendPerShare"] != "2.50000000" {
			t.Errorf("%s: %v", label, row)
		}
	}

	/* the same label and stock twice */
	twin := b.add("키움", itStockKR)
	before = b.stored(twin)
	b.patch(twin, move(nil), 409, "INV013")
	third := b.add("연금", itStockKR)
	b.patch(third, map[string]any{"expectedStockCode": itStockKR, "accountLabel": "키움"}, 409, "INV013")
	b.same(twin, before, nil)

	/* someone else's row, a deleted one and one that never was are the same 404 */
	memo := map[string]any{"expectedStockCode": itStockKR, "memo": "남의 메모"}
	for _, body := range []map[string]any{memo, {"expectedStockCode": itStockKR}, {"expectedStockCode": itStockUS, "memo": "x"}} {
		b.want(b.send(patchStranger, "PATCH", "/"+twin, body), 404, "INV011")
		b.patch("01ITNOSUCHROW0000000000000", body, 404, "INV011")
	}
	b.same(twin, before, nil)
	b.want(b.send(patchOwner, "PATCH", "/"+twin+"%00", memo), 400, "COMMON400")
	b.want(b.send(patchOwner, "DELETE", "/"+twin, nil), 200, "")
	b.patch(twin, memo, 404, "INV011")
	b.same(twin, before, map[string]string{"used": "N"})
}

func TestIntegrationManualHoldingPatchDividendOnlyIfEmpty(t *testing.T) {
	b := newPatchBed(t, "myworld_invest_it_patch_dividend")
	id := b.add("키움", itStockKR)
	fill := map[string]any{"expectedStockCode": itStockKR, "dividendPerShare": 7, "dividendOnlyIfEmpty": true}

	/* a value that is there stays, zero too: the user wrote it */
	for _, kept := range []string{"361.5", "0"} {
		b.patch(id, map[string]any{"expectedStockCode": itStockKR, "dividendPerShare": kept}, 200, "")
		/* someone else than the owner, so that a modifier written again shows */
		if _, err := b.pool.Exec(context.Background(), `UPDATE inv_manual_holding SET modifier = $2 WHERE id = $1`, id, patchStranger); err != nil {
			t.Fatal(err)
		}
		before := b.stored(id)
		if got := b.patch(id, fill, 200, "").data(); got["dividendPerShareText"] != kept {
			t.Fatalf("answer with %s stored = %v", kept, got)
		}
		if after := b.stored(id); !maps.Equal(before, after) {
			t.Fatalf("%v became %v", before, after)
		}
	}
	/* the other fields are written all the same */
	before := b.stored(id)
	both := maps.Clone(fill)
	both["memo"] = "함께"
	b.patch(id, both, 200, "")
	b.same(id, before, map[string]string{"memo": "함께"})
	if after := b.stored(id); before["modifier"] != patchStranger || after["modifier"] != patchOwner {
		t.Fatalf("modifier %q became %q", before["modifier"], after["modifier"])
	}

	b.patch(id, map[string]any{"expectedStockCode": itStockKR, "dividendPerShare": nil}, 200, "")
	before = b.stored(id)
	if got := b.patch(id, fill, 200, "").data(); got["dividendPerShareText"] != "7" {
		t.Fatalf("answer of an empty one = %v", got)
	}
	b.same(id, before, map[string]string{"dividendPerShare": "7.00000000"})
}

/* Requests that wait for the same row see what the one before them stored. */
func TestIntegrationManualHoldingPatchAtOnce(t *testing.T) {
	b := newPatchBed(t, "myworld_invest_it_patch_race")
	quantity := map[string]any{"expectedStockCode": itStockKR, "quantity": 77}
	dividend := map[string]any{"expectedStockCode": itStockKR, "dividendPerShare": 5}
	price := map[string]any{"expectedStockCode": itStockKR, "avgPrice": 55}
	move := map[string]any{"expectedStockCode": itStockKR, "stockCode": itStockUS, "quantity": 3, "avgPrice": 120}

	id := b.add("둘 다", itStockKR)
	before := b.stored(id)
	for _, a := range b.queued(id, quantity, dividend) {
		b.want(a, 200, "")
	}
	b.same(id, before, map[string]string{"quantity": "77.00000000", "dividendPerShare": "5.00000000"})

	/* the price was typed for the stock before: refused once the stock changed */
	moved := map[string]string{"stockCode": itStockUS, "quantity": "3.00000000", "avgPrice": "120.00000000", "dividendPerShare": ""}
	id = b.add("종목 먼저", itStockKR)
	before = b.stored(id)
	got := b.queued(id, move, price)
	b.want(got[0], 200, "")
	b.want(got[1], 409, "INV028")
	b.same(id, before, moved)

	/* the other way round both are right, one after the other */
	id = b.add("단가 먼저", itStockKR)
	before = b.stored(id)
	for _, a := range b.queued(id, price, move) {
		b.want(a, 200, "")
	}
	b.same(id, before, moved)

	/* only the first fills an empty dividend */
	id = b.add("배당", itStockKR)
	b.patch(id, map[string]any{"expectedStockCode": itStockKR, "dividendPerShare": nil}, 200, "")
	before = b.stored(id)
	late := map[string]any{"expectedStockCode": itStockKR, "dividendPerShare": 9, "dividendOnlyIfEmpty": true}
	for _, a := range b.queued(id, dividend, late) {
		b.want(a, 200, "")
		if a.data()["dividendPerShareText"] != "5" {
			t.Fatalf("answer = %v", a.data())
		}
	}
	b.same(id, before, map[string]string{"dividendPerShare": "5.00000000"})
}

/*
Two rows of one stock swap their labels at the same time, again and again. Each waits for the other
in the unique index, which Postgres ends as a deadlock. Neither request is a 500 for it: a label is
taken over, or it is a 409 and the row stays as it was.
*/
func TestIntegrationManualHoldingSwapAtOnce(t *testing.T) {
	b := newPatchBed(t, "myworld_invest_it_swap")
	ctx := context.Background()
	/* The time between a row's own change and its look into the unique index is short. An index before
	   it that takes its time makes the two requests meet there every time. */
	var unique string
	if err := b.pool.QueryRow(ctx, `SELECT pg_get_indexdef('uq_inv_manual_holding_user_label_stock'::regclass)`).Scan(&unique); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`ALTER DATABASE myworld_invest_it_swap SET deadlock_timeout = '50ms'`,
		`CREATE FUNCTION it_slowly(v varchar) RETURNS varchar LANGUAGE plpgsql IMMUTABLE AS $$ BEGIN PERFORM pg_sleep(0.1); RETURN v; END $$`,
		`DROP INDEX uq_inv_manual_holding_user_label_stock`,
		`CREATE INDEX ix_it_slowly ON inv_manual_holding (it_slowly(account_label))`,
		unique,
	} {
		if _, err := b.pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	b.pool.Reset()

	for _, method := range []string{"PUT", "PATCH"} {
		for round := range 5 {
			labels := []string{fmt.Sprintf("%s %d 가", method, round), fmt.Sprintf("%s %d 나", method, round)}
			ids := []string{b.add(labels[0], itStockKR), b.add(labels[1], itStockKR)}
			answers := make([]patchAnswer, 2)
			var sending sync.WaitGroup
			for i := range ids {
				body := map[string]any{"accountLabel": labels[1-i]}
				if method == "PUT" {
					maps.Copy(body, map[string]any{"stockCode": itStockKR, "quantity": "10.5", "avgPrice": "1000.25"})
				} else {
					body["expectedStockCode"] = itStockKR
				}
				sending.Go(func() { answers[i] = b.send(patchOwner, method, "/"+ids[i], body) })
			}
			sending.Wait()
			for i, a := range answers {
				want := labels[1-i]
				if a.status != 200 {
					b.want(a, 409, "INV013")
					want = labels[i]
				}
				if got := b.stored(ids[i])["accountLabel"]; got != want {
					t.Fatalf("%s round %d: answer %d, stored %q, want %q", method, round, a.status, got, want)
				}
			}
		}
	}

	/* they did meet: Postgres counts the deadlocks, and writes the count a little later */
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		var deadlocks int
		if err := b.pool.QueryRow(ctx, `SELECT deadlocks FROM pg_stat_database WHERE datname = current_database()`).Scan(&deadlocks); err != nil {
			t.Fatal(err)
		}
		if deadlocks >= 2 {
			t.Logf("%d deadlocks", deadlocks)
			return
		}
		if time.Now().After(end) {
			t.Fatalf("%d deadlocks: the requests did not meet", deadlocks)
		}
	}
}
