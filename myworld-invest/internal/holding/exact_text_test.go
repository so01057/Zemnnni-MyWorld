package holding

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
)

// padded is memStore with the numbers read back the way numeric(24,8)::text gives them.
type padded struct{ *memStore }

func (p padded) pad() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, r := range p.rows {
		p.rows[i].Quantity = dec(trimScale(r.Quantity.SetScale(8).PlainString()))
		p.rows[i].AvgPrice = dec(trimScale(r.AvgPrice.SetScale(8).PlainString()))
	}
}

func TestTextOfNumbersSurvivesSaveReadAndPut(t *testing.T) {
	store := padded{&memStore{}}
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewHandler(NewService(store, masters{}, &quotes{})).Routes(r)
	srv := httptest.NewServer(r)
	defer srv.Close()

	type item struct {
		ID           string          `json:"id"`
		Quantity     json.RawMessage `json:"quantity"`
		QuantityText string          `json:"quantityText"`
		AvgPrice     json.RawMessage `json:"avgPrice"`
		AvgPriceText string          `json:"avgPriceText"`
	}
	send := func(method, path, body string, data any) int {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+"/api/v1/invest/manual-holdings"+path, strings.NewReader(body))
		req.Header.Set(authheader.HeaderUserID, alice)
		req.Header.Set(authheader.HeaderUserRole, "USER")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == http.StatusOK {
			if err := json.Unmarshal(raw, &struct{ Data any }{data}); err != nil {
				t.Fatalf("%s: %v", raw, err)
			}
		}
		return resp.StatusCode
	}
	body := func(quantity, price string) string {
		return `{"accountLabel":"키움","stockCode":"TESTA","quantity":` + quantity + `,"avgPrice":` + price + `}`
	}

	for _, c := range []struct{ quantity, price, wantQuantity, wantPrice string }{
		{"1", "1234567890.12345678", "1", "1234567890.12345678"},
		{"1", "123456789012.12345678", "1", "123456789012.12345678"},
		{"0.00000001", "0.00000001", "0.00000001", "0.00000001"},
		{"123456789.12345678", "1", "123456789.12345678", "1"},
		{"1e9", "70000.50", "1000000000", "70000.5"},
	} {
		check := func(step string, got item) {
			t.Helper()
			if got.QuantityText != c.wantQuantity || got.AvgPriceText != c.wantPrice {
				t.Errorf("%s of %s × %s: texts %q × %q", step, c.quantity, c.price, got.QuantityText, got.AvgPriceText)
			}
			/* the number fields stay JSON numbers */
			if got.Quantity[0] == '"' || got.AvgPrice[0] == '"' {
				t.Errorf("%s: number fields = %s, %s", step, got.Quantity, got.AvgPrice)
			}
		}
		read := func(step string) item {
			t.Helper()
			store.pad()
			var list []item
			if status := send("GET", "", "", &list); status != 200 || len(list) != 1 {
				t.Fatalf("%s = %d %+v", step, status, list)
			}
			check(step, list[0])
			return list[0]
		}
		var got item
		if status := send("POST", "", body(c.quantity, c.price), &got); status != 200 {
			t.Fatalf("post of %s × %s = %d", c.quantity, c.price, status)
		}
		check("post", got)
		kept := read("get")
		if status := send("PUT", "/"+kept.ID, body(`"`+kept.QuantityText+`"`, `"`+kept.AvgPriceText+`"`), &got); status != 200 {
			t.Fatalf("put of %s × %s = %d", kept.QuantityText, kept.AvgPriceText, status)
		}
		check("put", got)
		read("get after put")

		/* a PUT replaces the whole row, so the price cannot be left out */
		if status := send("PUT", "/"+kept.ID, `{"accountLabel":"키움","stockCode":"TESTA","quantity":1}`, nil); status != 400 {
			t.Errorf("put without a price = %d", status)
		}
		if status := send("DELETE", "/"+kept.ID, "", new(any)); status != 200 {
			t.Fatalf("delete = %d", status)
		}
	}
}
