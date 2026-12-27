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
			"old": {ID: "old", UserID: "u1", BrokerCode: "KIWOOM", AppKey: unreadable, AppSecret: unreadable, UseYn: "Y"},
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
		keyText    = "App Key를 적어 주세요."
		secretText = "App Secret을 적어 주세요."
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

func TestAppKeyAndSecretAreTrimmedAndLimited(t *testing.T) {
	const (
		longA, longB   = "App Key는 500자까지 적을 수 있습니다.", "App Secret은 500자까지 적을 수 있습니다."
		oddA, oddB     = "App Key는 영문자, 숫자, 기호만 적을 수 있습니다.", "App Secret은 영문자, 숫자, 기호만 적을 수 있습니다."
		emptyA, emptyB = "App Key를 적어 주세요.", "App Secret을 적어 주세요."
	)
	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(before)

	ctx := context.Background()
	cipher := testCipher(t)
	store := &rows{keys: map[string]Key{}}
	svc := NewKeyService(store, cipher, NewClients())
	input := func(appKey, appSecret string) KeyInput {
		return KeyInput{BrokerCode: text("TOSS"), AppKey: &appKey, AppSecret: &appSecret}
	}
	most := strings.Repeat("~", 500)
	for _, c := range []struct {
		appKey, appSecret string
		want              map[string]string
	}{
		{"", " \t\r\n", map[string]string{"appKey": emptyA, "appSecret": emptyB}},
		{"\u00a0\u3000", "\u200b\ufeff", map[string]string{"appKey": emptyA, "appSecret": emptyB}},
		{most + "~", most + "~", map[string]string{"appKey": longA, "appSecret": longB}},
		{"made-up-키", "made-up\x07x", map[string]string{"appKey": oddA, "appSecret": oddB}},
		{"made up", "made-up\nx", map[string]string{"appKey": oddA, "appSecret": oddB}},
	} {
		_, err := svc.Register(ctx, "u1", input(c.appKey, c.appSecret))
		wantFields(t, err, c.want)
	}
	if store.inserts != 0 {
		t.Fatalf("a refused key was stored %d times", store.inserts)
	}

	made, err := svc.Register(ctx, "u1", input("  made-up-app \r\n", "\u200bmade-up-secret\u00a0"))
	if err != nil {
		t.Fatal(err)
	}
	stored := func(wantKey, wantSecret string) {
		t.Helper()
		k := store.keys[made.ID]
		appKey, errKey := cipher.Decrypt(k.AppKey)
		appSecret, errSecret := cipher.Decrypt(k.AppSecret)
		if errKey != nil || errSecret != nil || appKey != wantKey || appSecret != wantSecret {
			t.Fatalf("stored %q %q, want %q %q", appKey, appSecret, wantKey, wantSecret)
		}
	}
	stored("made-up-app", "made-up-secret")

	/* a blank on a change keeps what is there; a wrong value changes nothing */
	if _, err := svc.Update(ctx, "u1", made.ID, input("  ", "\n")); err != nil {
		t.Fatal(err)
	}
	stored("made-up-app", "made-up-secret")
	_, err = svc.Update(ctx, "u1", made.ID, input(most+"~", "made-up-비밀"))
	wantFields(t, err, map[string]string{"appKey": longA, "appSecret": oddB})
	stored("made-up-app", "made-up-secret")
	if _, err := svc.Update(ctx, "u1", made.ID, input(" "+most+" ", most)); err != nil {
		t.Fatal(err)
	}
	stored(most, most)

	/* app_key and app_secret are varchar(1000) */
	k := store.keys[made.ID]
	if len(k.AppKey) > 1000 || len(k.AppSecret) > 1000 {
		t.Fatalf("500 characters take %d and %d encrypted", len(k.AppKey), len(k.AppSecret))
	}
	if strings.Contains(logs.String(), "made-up") || strings.Contains(logs.String(), "~~") {
		t.Fatalf("the log carries a key: %s", logs.String())
	}
}
