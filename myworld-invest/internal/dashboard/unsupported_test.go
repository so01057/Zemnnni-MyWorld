package dashboard

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
)

// storedKeys is the key table of one user, as the key service reads it.
type storedKeys []broker.Key

func (s storedKeys) ActiveKeys(context.Context, string) ([]broker.Key, error) { return s, nil }
func (s storedKeys) Find(context.Context, string) (*broker.Key, error)        { return nil, nil }
func (s storedKeys) Insert(context.Context, broker.Key) error                 { return nil }
func (s storedKeys) Save(context.Context, broker.Key) error                   { return nil }

// oldKey is a key registered before only Toss was taken. Its secrets are not cipher texts, so
// any attempt to decrypt it would fail and be logged.
func oldKey(id, code, nickname string) broker.Key {
	return broker.Key{ID: id, UserID: "u1", BrokerCode: code, AppKey: unreadable, AppSecret: unreadable,
		Nickname: &nickname, UseYn: "Y"}
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &logs
}

func keyService(t *testing.T, clients *broker.Clients, toss bool, old ...broker.Key) *broker.KeyService {
	t.Helper()
	cipher, err := crypto.New("test-cipher")
	if err != nil {
		t.Fatal(err)
	}
	rows := storedKeys(old)
	if toss {
		appKey, _ := cipher.Encrypt("ak")
		appSecret, _ := cipher.Encrypt("as")
		nickname := "토스"
		rows = append(rows, broker.Key{ID: "toss", UserID: "u1", BrokerCode: broker.Toss, AppKey: appKey, AppSecret: appSecret,
			Nickname: &nickname, UseYn: "Y"})
	}
	return broker.NewKeyService(rows, cipher, clients)
}

const unsupportedText = "이 증권사는 더 지원하지 않습니다. 키를 지우고 종목을 직접 입력해 주세요."

func TestOldKeyOfAnotherBrokerIsListedAndTossStillCounts(t *testing.T) {
	logs := captureLogs(t)
	toss := &fakeClient{code: broker.Toss, bal: broker.Balance{TotalEvaluationAmount: n("1000"), TotalPurchaseAmount: n("800"),
		TotalProfitAmount: n("200"), Positions: []broker.Position{{StockCode: "000001", EvaluationAmount: n("1000")}}}}
	kiwoom := &fakeClient{code: broker.Kiwoom, bal: broker.Balance{TotalEvaluationAmount: n("777")}}
	clients := &countingClients{Clients: broker.NewClients(toss, kiwoom)}
	svc := NewService(keyService(t, clients.Clients, true, oldKey("old", broker.Kiwoom, "옛 키움")), clients)

	for range 3 {
		res, err := svc.Build(context.Background(), "u1")
		if err != nil {
			t.Fatal(err)
		}
		amount(t, "totalEvaluation", "1000", res.TotalEvaluation)
		if !res.HasKeys || res.AllFailed() || len(res.BrokerAssets) != 1 || res.BrokerAssets[0].KeyID != "toss" || len(res.Positions) != 1 {
			t.Fatalf("dashboard = %+v", res)
		}
		want := FailedBroker{KeyID: "old", AccountNickname: "옛 키움", BrokerCode: broker.Kiwoom, Reason: "UNSUPPORTED_BROKER",
			Message: unsupportedText}
		if len(res.FailedBrokers) != 1 || res.FailedBrokers[0] != want {
			t.Fatalf("failedBrokers = %+v", res.FailedBrokers)
		}
	}
	if clients.calls != 3 || toss.balanceCalls != 3 || kiwoom.balanceCalls != 0 {
		t.Fatalf("client lookups %d, toss calls %d, kiwoom calls %d", clients.calls, toss.balanceCalls, kiwoom.balanceCalls)
	}
	if logs.Len() != 0 {
		t.Fatalf("the old key wrote a log line: %s", logs.String())
	}

	/* the stream follows the Toss key only, and the round is complete without the old key */
	_, target, err := svc.Snapshot(context.Background(), "u1", broker.Toss)
	if err != nil || !target.Complete || target.Credential.AppKey != "ak" || len(target.Stocks) != 1 {
		t.Fatalf("target = %+v, %v", target, err)
	}
}

func TestUserWithOldKeysOnlyGetsAnEmptyDashboardNotAFailure(t *testing.T) {
	logs := captureLogs(t)
	kis := &fakeClient{code: broker.KIS, bal: broker.Balance{TotalEvaluationAmount: n("777")}}
	clients := &countingClients{Clients: broker.NewClients(kis)}
	keys := keyService(t, clients.Clients, false, oldKey("k1", broker.KIS, "옛 KIS"), oldKey("k2", broker.Kiwoom, ""))
	svc := NewService(keys, clients)

	res, err := svc.Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if !res.HasKeys || res.AllFailed() || len(res.BrokerAssets) != 0 || clients.calls != 0 || kis.balanceCalls != 0 {
		t.Fatalf("hasKeys=%v allFailed=%v assets=%+v lookups=%d", res.HasKeys, res.AllFailed(), res.BrokerAssets, clients.calls)
	}
	amount(t, "totalEvaluation", "0", res.TotalEvaluation)
	if len(res.FailedBrokers) != 2 {
		t.Fatalf("failedBrokers = %+v", res.FailedBrokers)
	}
	for _, f := range res.FailedBrokers {
		if f.Reason != ReasonUnsupportedBroker || f.Message != unsupportedText {
			t.Fatalf("failedBrokers = %+v", res.FailedBrokers)
		}
	}
	if res.FailedBrokers[1].AccountNickname != broker.Kiwoom {
		t.Fatalf("a blank nickname shows the broker code: %+v", res.FailedBrokers[1])
	}

	round := string(NewHandler(svc, nil, nil).round(context.Background(), "u1").events)
	if !strings.HasPrefix(round, "event:dashboard\n") || !strings.Contains(round, `"reason":"UNSUPPORTED_BROKER"`) ||
		strings.Contains(round, "event:error") {
		t.Fatalf("round = %q", round)
	}
	if logs.Len() != 0 {
		t.Fatalf("old keys wrote a log line: %s", logs.String())
	}
}

func TestOldKeyDoesNotHideThatEveryTossKeyFailed(t *testing.T) {
	toss := &fakeClient{code: broker.Toss, err: &broker.APIError{Broker: broker.Toss, Step: "토큰 발급", Kind: broker.FailAuth, Detail: "HTTP 401"}}
	clients := broker.NewClients(toss)
	res, err := NewService(keyService(t, clients, true, oldKey("old", broker.KIS, "옛 KIS")), clients).Build(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if !res.AllFailed() || len(res.FailedBrokers) != 2 {
		t.Fatalf("allFailed=%v failedBrokers=%+v", res.AllFailed(), res.FailedBrokers)
	}
}

// unreadable stands where a stored app key or secret would be and is no cipher text.
const unreadable = "not a cipher text"
