package broker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// wantFields fails unless err is a 400 with a message for exactly these fields.
func wantFields(t *testing.T, err error, want map[string]string) {
	t.Helper()
	var p *response.Error
	if !errors.As(err, &p) || p.Status != http.StatusBadRequest || p.Code != "COMMON400" || len(p.Fields) != len(want) {
		t.Fatalf("err = %+v, want a 400 on %v", err, want)
	}
	for name, message := range want {
		if p.Fields[name] != message {
			t.Errorf("%s = %q, want %q", name, p.Fields[name], message)
		}
	}
}

func TestLongNicknameAndAccountAreRefusedBeforeStoring(t *testing.T) {
	const (
		nicknameText = "명칭은 100자까지 적을 수 있습니다."
		accountText  = "계좌 값은 50자까지 적을 수 있습니다."
	)
	ctx := context.Background()
	for _, letter := range []string{"a", "가", "😀"} {
		store := &rows{keys: map[string]Key{
			"old": {ID: "old", UserID: "u1", BrokerCode: Kiwoom, AppKey: unreadable, AppSecret: unreadable, UseYn: "Y"},
		}}
		svc := NewKeyService(store, testCipher(t), NewClients())
		fits, long := text(strings.Repeat(letter, 100)), text(strings.Repeat(letter, 101))
		account, longAccount := text(strings.Repeat(letter, 50)), text(strings.Repeat(letter, 51))
		key := func(accountNo, nickname *string) KeyInput {
			return KeyInput{BrokerCode: text("TOSS"), AppKey: text("a"), AppSecret: text("b"), AccountNo: accountNo, Nickname: nickname}
		}

		_, err := svc.Register(ctx, "u1", key(longAccount, long))
		wantFields(t, err, map[string]string{"nickname": nicknameText, "accountNo": accountText})
		if store.inserts != 0 {
			t.Fatal("a refused key was stored")
		}
		made, err := svc.Register(ctx, "u1", key(account, fits))
		if err != nil || *made.Nickname != *fits || *made.AccountNo != *account {
			t.Fatalf("register at the limits: %+v, %v", made, err)
		}

		_, err = svc.Update(ctx, "u1", made.ID, KeyInput{Nickname: long})
		wantFields(t, err, map[string]string{"nickname": nicknameText})
		_, err = svc.Update(ctx, "u1", made.ID, KeyInput{AccountNo: longAccount})
		wantFields(t, err, map[string]string{"accountNo": accountText})
		for _, id := range []string{made.ID, "old"} {
			_, err = svc.Rename(ctx, "u1", id, long)
			wantFields(t, err, map[string]string{"nickname": nicknameText})
		}
		if store.saves != 0 {
			t.Fatalf("a refused change was stored %d times", store.saves)
		}
		if _, err := svc.Update(ctx, "u1", made.ID, KeyInput{AccountNo: account, Nickname: fits}); err != nil {
			t.Fatalf("update at the limits: %v", err)
		}
		for _, id := range []string{made.ID, "old"} {
			if out, err := svc.Rename(ctx, "u1", id, fits); err != nil || *out.Nickname != *fits {
				t.Fatalf("rename of %s at the limit: %+v, %v", id, out, err)
			}
		}
	}
}

func TestRegisterWithoutAppKeyOrSecretIsA400(t *testing.T) {
	const (
		keyText    = "앱키를 적어 주세요."
		secretText = "시크릿을 적어 주세요."
	)
	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(before)

	store := &rows{keys: map[string]Key{}}
	svc := NewKeyService(store, testCipher(t), NewClients())
	for _, c := range []struct {
		appKey, appSecret *string
		want              map[string]string
	}{
		{nil, text("made-up-secret"), map[string]string{"appKey": keyText}},
		{text("made-up-app"), nil, map[string]string{"appSecret": secretText}},
		{nil, nil, map[string]string{"appKey": keyText, "appSecret": secretText}},
	} {
		_, err := svc.Register(context.Background(), "u1", KeyInput{BrokerCode: text("TOSS"), AppKey: c.appKey, AppSecret: c.appSecret})
		wantFields(t, err, c.want)
	}
	if store.inserts != 0 {
		t.Fatalf("a refused key was stored %d times", store.inserts)
	}
	if strings.Contains(logs.String(), "made-up") {
		t.Fatalf("the log carries a key: %s", logs.String())
	}
}
