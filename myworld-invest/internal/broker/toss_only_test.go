package broker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
)

// rows is a key store that keeps what it was given and counts the writes.
type rows struct {
	keys    map[string]Key
	inserts int
	saves   int
}

func (r *rows) ActiveKeys(_ context.Context, userID string) ([]Key, error) {
	var out []Key
	for _, k := range r.keys {
		if k.UserID == userID && k.UseYn == "Y" {
			out = append(out, k)
		}
	}
	return out, nil
}

func (r *rows) Find(_ context.Context, id string) (*Key, error) {
	k, ok := r.keys[id]
	if !ok {
		return nil, nil
	}
	return &k, nil
}

func (r *rows) Insert(_ context.Context, k Key) error {
	r.inserts++
	r.keys[k.ID] = k
	return nil
}

func (r *rows) Save(_ context.Context, k Key) error {
	r.saves++
	r.keys[k.ID] = k
	return nil
}

func text(s string) *string { return &s }

func testCipher(t *testing.T) *crypto.Cipher {
	t.Helper()
	c, err := crypto.New("test-cipher")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func wantProblem(t *testing.T, err error, status int, code, detail string) {
	t.Helper()
	var p *response.Error
	if !errors.As(err, &p) || p.Status != status || p.Code != code || !strings.Contains(p.Detail, detail) {
		t.Fatalf("err = %v, want %d %s %q", err, status, code, detail)
	}
}

const tossOnlyText = "지금은 토스증권 키만 등록할 수 있습니다. 다른 증권사 종목은 직접 입력해 주세요."

func TestRegisterTakesTossOnly(t *testing.T) {
	store := &rows{keys: map[string]Key{}}
	svc := NewKeyService(store, testCipher(t), NewClients(NewTossClient("", &Paths{}), NewKISClient(""), NewKiwoomClient("")))
	ctx := context.Background()
	for _, code := range []*string{text("KIS"), text("KIWOOM"), text("kiwoom"), text("EBEST"), text(""), text("TOSS "), nil} {
		_, err := svc.Register(ctx, "u1", KeyInput{BrokerCode: code, AppKey: text("a"), AppSecret: text("b")})
		wantProblem(t, err, http.StatusBadRequest, "INV015", tossOnlyText)
	}
	if store.inserts != 0 {
		t.Fatalf("a refused key was stored %d times", store.inserts)
	}
	out, err := svc.Register(ctx, "u1", KeyInput{BrokerCode: text("toss"), AppKey: text("a"), AppSecret: text("b"), Nickname: text("메인")})
	if err != nil || out.BrokerCode != Toss || !out.Supported || store.inserts != 1 {
		t.Fatalf("toss key: %+v, %v, inserts %d", out, err, store.inserts)
	}
	if got := svc.Supported(); len(got) != 1 || got[0] != Toss {
		t.Fatalf("supported = %v", got)
	}
	_, err = svc.Register(ctx, "u1", KeyInput{BrokerCode: text("TOSS"), AppKey: text("a"), AppSecret: text("b"), Nickname: text("a\x00b")})
	wantProblem(t, err, http.StatusBadRequest, "COMMON400", "제어 문자")
}

func TestOldKeyOfAnotherBrokerIsOnlyRenamedOrDeleted(t *testing.T) {
	/* the old key is not a cipher text at all: nothing here may need to decrypt it */
	store := &rows{keys: map[string]Key{
		"old":  {ID: "old", UserID: "u1", BrokerCode: Kiwoom, AppKey: unreadable, AppSecret: unreadable, UseYn: "Y"},
		"toss": {ID: "toss", UserID: "u1", BrokerCode: Toss, AppKey: "x", AppSecret: "y", UseYn: "Y"},
	}}
	svc := NewKeyService(store, testCipher(t), NewClients(NewTossClient("", &Paths{}), NewKiwoomClient("")))
	ctx := context.Background()

	_, err := svc.Update(ctx, "u1", "old", KeyInput{AppKey: text("new"), AppSecret: text("new")})
	wantProblem(t, err, http.StatusBadRequest, "INV015", tossOnlyText)
	_, err = svc.Update(ctx, "u1", "old", KeyInput{BrokerCode: text("TOSS"), Nickname: text("x")})
	wantProblem(t, err, http.StatusBadRequest, "INV015", tossOnlyText)
	_, err = svc.Update(ctx, "u1", "toss", KeyInput{BrokerCode: text("KIS"), Nickname: text("x")})
	wantProblem(t, err, http.StatusBadRequest, "INV015", tossOnlyText)
	if store.saves != 0 || store.keys["old"].AppKey != unreadable {
		t.Fatalf("a refused update wrote: saves %d, key %+v", store.saves, store.keys["old"])
	}
	if _, err := svc.Update(ctx, "u2", "old", KeyInput{}); !errors.Is(err, response.ErrForbidden) {
		t.Fatalf("someone else's key: %v", err)
	}

	list, err := svc.Mine(ctx, "u1")
	if err != nil || len(list) != 2 {
		t.Fatalf("mine = %+v, %v", list, err)
	}
	for _, k := range list {
		if k.Supported != (k.BrokerCode == Toss) {
			t.Fatalf("supported flag of %s = %v", k.BrokerCode, k.Supported)
		}
	}

	renamed, err := svc.Rename(ctx, "u1", "old", text("옛 키움"))
	if err != nil || *renamed.Nickname != "옛 키움" || renamed.Supported {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	if _, err := svc.Rename(ctx, "u1", "old", text("줄\n바꿈")); err == nil {
		t.Fatal("a nickname with a line break was taken")
	}
	if err := svc.Delete(ctx, "u1", "old"); err != nil || store.keys["old"].UseYn != "N" {
		t.Fatalf("delete: %v, %+v", err, store.keys["old"])
	}
}

func TestDecryptedLeavesOtherBrokersAloneWithoutALog(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	mine := testCipher(t)
	store := &rows{keys: map[string]Key{
		"old":  {ID: "old", UserID: "u1", BrokerCode: Kiwoom, AppKey: unreadable, AppSecret: unreadable, UseYn: "Y"},
		"kis":  {ID: "kis", UserID: "u1", BrokerCode: KIS, AppKey: sealed(t, mine, "a"), AppSecret: sealed(t, mine, "b"), UseYn: "Y"},
		"toss": {ID: "toss", UserID: "u1", BrokerCode: Toss, AppKey: sealed(t, mine, "ak"), AppSecret: sealed(t, mine, "as"), UseYn: "Y"},
	}}
	keys, skipped, err := NewKeyService(store, mine, NewClients()).Decrypted(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0].ID != "toss" || keys[0].AppKey != "ak" {
		t.Fatalf("keys = %+v", keys)
	}
	if len(skipped) != 2 {
		t.Fatalf("skipped = %+v", skipped)
	}
	for _, k := range skipped {
		if k.BrokerCode == Toss || k.AppKey != "" || k.AppSecret != "" {
			t.Fatalf("skipped = %+v", k)
		}
	}
	if logs.Len() != 0 {
		t.Fatalf("a key of another broker was logged: %s", logs.String())
	}
}

// accountsServer is a Toss with two accounts. It records the X-Tossinvest-Account of every
// holdings call and counts the account list calls.
type accountsServer struct {
	mu       sync.Mutex
	listed   int
	used     []string
	accounts string
	status   int
}

func (s *accountsServer) client(t *testing.T) *TossClient {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		switch r.URL.Path {
		case "/oauth2/token":
			_, _ = w.Write([]byte(`{"access_token":"T1","expires_in":3600}`))
		case "/api/v1/accounts":
			s.listed++
			if s.status != 0 {
				w.WriteHeader(s.status)
				return
			}
			_, _ = w.Write([]byte(s.accounts))
		case "/api/v1/holdings":
			s.used = append(s.used, r.Header.Get("X-Tossinvest-Account"))
			_, _ = w.Write([]byte(`{"result":{"marketValue":{"amount":{"krw":"1000","usd":"0"}},"items":[]}}`))
		default:
			_, _ = w.Write([]byte(`{"result":{}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return NewTossClient(srv.URL, tossPaths())
}

func (s *accountsServer) seen() (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listed, strings.Join(s.used, ",")
}

const twoAccounts = `{"result":[{"accountNo":"00000001111","accountSeq":3,"accountType":"BROKERAGE"},` +
	`{"accountNo":"00000002222","accountSeq":5,"accountType":"SOMETHING_NEW"}]}`

func TestTossAccountIsPickedByAccountSeq(t *testing.T) {
	s := &accountsServer{accounts: twoAccounts}
	c := s.client(t)
	now := time.Unix(1_800_000_000, 0)
	c.accounts.now = func() time.Time { return now }
	ctx := context.Background()

	for _, stored := range []*string{text("5"), text(" 5 "), text("00000002222"), text("9"), text(""), nil, text("3")} {
		if _, err := c.FetchBalance(ctx, "ak", "as", stored); err != nil {
			t.Fatal(err)
		}
	}
	listed, used := s.seen()
	if used != "5,5,3,3,3,3,3" {
		t.Fatalf("accounts used = %s", used)
	}
	if listed != 1 {
		t.Fatalf("the account list was asked %d times in ten minutes", listed)
	}

	now = now.Add(tossAccountsFor - time.Second)
	_, _ = c.FetchBalance(ctx, "ak", "as", nil)
	if listed, _ := s.seen(); listed != 1 {
		t.Fatalf("asked again before ten minutes: %d", listed)
	}
	now = now.Add(2 * time.Second)
	_, _ = c.FetchBalance(ctx, "ak", "as", nil)
	if listed, _ := s.seen(); listed != 2 {
		t.Fatalf("not asked again after ten minutes: %d", listed)
	}

	/* another key has its own list, and a forgotten key asks again */
	_, _ = c.FetchBalance(ctx, "ak", "other", nil)
	c.Forget("ak", "as")
	_, _ = c.FetchBalance(ctx, "ak", "as", nil)
	if listed, _ := s.seen(); listed != 4 {
		t.Fatalf("account list calls = %d, want 4", listed)
	}
}

func TestTossWithoutAnAccountFailsAndIsAskedAgain(t *testing.T) {
	s := &accountsServer{accounts: `{"result":[]}`}
	c := s.client(t)
	for range 2 {
		_, err := c.FetchBalance(context.Background(), "ak", "as", text("5"))
		var api *APIError
		if !errors.As(err, &api) || api.Kind != FailAccount {
			t.Fatalf("err = %v, want an account failure", err)
		}
	}
	if listed, used := s.seen(); listed != 2 || used != "" {
		t.Fatalf("listed %d, holdings asked with %q", listed, used)
	}
}

func TestKeyAccountsShowSeqNameAndTailOnly(t *testing.T) {
	s := &accountsServer{accounts: twoAccounts}
	c := s.client(t)
	cipher := testCipher(t)
	store := &rows{keys: map[string]Key{
		"toss":   {ID: "toss", UserID: "u1", BrokerCode: Toss, AppKey: sealed(t, cipher, "ak"), AppSecret: sealed(t, cipher, "as"), UseYn: "Y"},
		"old":    {ID: "old", UserID: "u1", BrokerCode: KIS, AppKey: sealed(t, cipher, "ak"), AppSecret: sealed(t, cipher, "as"), UseYn: "Y"},
		"broken": {ID: "broken", UserID: "u1", BrokerCode: Toss, AppKey: unreadable, AppSecret: unreadable, UseYn: "Y"},
		"gone":   {ID: "gone", UserID: "u1", BrokerCode: Toss, AppKey: sealed(t, cipher, "ak"), AppSecret: sealed(t, cipher, "as"), UseYn: "N"},
	}}
	svc := NewKeyService(store, cipher, NewClients(c, NewKISClient("")))
	ctx := context.Background()

	list, err := svc.Accounts(ctx, "u1", "toss")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%+v", list); got != "[{AccountSeq:3 Name:종합매매 Tail:1111} {AccountSeq:5 Name:계좌 Tail:2222}]" {
		t.Fatalf("accounts = %s", got)
	}
	if _, err := svc.Accounts(ctx, "u1", "toss"); err != nil {
		t.Fatal(err)
	}
	if listed, _ := s.seen(); listed != 1 {
		t.Fatalf("account list calls = %d", listed)
	}

	_, err = svc.Accounts(ctx, "u1", "old")
	wantProblem(t, err, http.StatusBadRequest, "INV015", tossOnlyText)
	_, err = svc.Accounts(ctx, "u1", "broken")
	wantProblem(t, err, http.StatusBadRequest, "INV016", "다시 등록")
	_, err = svc.Accounts(ctx, "u1", "gone")
	wantProblem(t, err, http.StatusNotFound, "INV001", "")
	_, err = svc.Accounts(ctx, "u1", "none")
	wantProblem(t, err, http.StatusNotFound, "INV001", "")
	if _, err := svc.Accounts(ctx, "u2", "toss"); !errors.Is(err, response.ErrForbidden) {
		t.Fatalf("someone else's key: %v", err)
	}

	down := &accountsServer{status: http.StatusServiceUnavailable}
	failing := NewKeyService(store, cipher, NewClients(down.client(t)))
	_, err = failing.Accounts(ctx, "u1", "toss")
	wantProblem(t, err, http.StatusBadGateway, "INV017", "증권사 서버가 잠시 응답하지 않습니다.")
}

// unreadable stands where a stored app key or secret would be and is no cipher text.
const unreadable = "not a cipher text"
