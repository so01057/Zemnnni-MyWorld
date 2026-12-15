package broker

import (
	"context"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
)

type memStore []Key

func (m memStore) ActiveKeys(context.Context, string) ([]Key, error) { return m, nil }
func (m memStore) Find(context.Context, string) (*Key, error)        { return nil, nil }
func (m memStore) Insert(context.Context, Key) error                 { return nil }
func (m memStore) Save(context.Context, Key) error                   { return nil }

func sealed(t *testing.T, c *crypto.Cipher, plain string) string {
	t.Helper()
	out, err := c.Encrypt(plain)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDecryptedSkipsKeysThatDoNotDecrypt(t *testing.T) {
	mine, _ := crypto.New("current-key")
	other, _ := crypto.New("another-key")
	nick := "토스"
	store := memStore{
		{ID: "k1", BrokerCode: KIS, AppKey: sealed(t, mine, "app1"), AppSecret: sealed(t, mine, "sec1")},
		{ID: "k2", BrokerCode: Toss, Nickname: &nick, AppKey: sealed(t, other, "app2"), AppSecret: sealed(t, other, "sec2")},
		{ID: "k3", BrokerCode: Kiwoom, AppKey: sealed(t, mine, "app3"), AppSecret: sealed(t, mine, "sec3")[4:]},
	}
	keys, skipped, err := NewKeyService(store, mine, NewClients()).Decrypted(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0].ID != "k1" || keys[0].AppKey != "app1" || keys[0].AppSecret != "sec1" {
		t.Fatalf("keys = %+v", keys)
	}
	if len(skipped) != 2 || skipped[0].ID != "k2" || skipped[1].ID != "k3" || *skipped[0].Nickname != "토스" {
		t.Fatalf("skipped = %+v", skipped)
	}
	for _, k := range skipped {
		if k.AppKey != "" || k.AppSecret != "" {
			t.Errorf("skipped key %s carries secrets", k.ID)
		}
	}
}
