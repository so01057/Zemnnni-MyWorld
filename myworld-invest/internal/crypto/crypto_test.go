package crypto

import (
	"encoding/base64"
	"testing"
)

// javaFixtures were produced by the real com.zemnnni.common.util.EncryptionUtil (myworld-common,
// compiled and run on JDK 21): new EncryptionUtil(key).encrypt(plain). They are test keys only.
var javaFixtures = []struct{ key, plain, stored string }{
	{"myworld-local-encryption-key-32b", "TOSS-APP-KEY-1234", "KapseSDbbqxhyWAgTCIUcEA8SRzmgE6eWC4EB+xsdh4FZK+uzbkwoSGpr3r+"},
	/* shorter than 32 bytes: zero-padded */
	{"short-key", "secret value", "XNjk5jXblTTfEwEZjgfPPL8abOuYTg4oxjqx9gi+BEgmb+q7kvZplg=="},
	/* longer than 32 bytes: cut, and a multibyte plaintext */
	{"a-key-that-is-much-longer-than-thirty-two-bytes-in-total", "토스 앱 시크릿 ✓", "WW4OZkW+7KvC03ozfDU+TjBzrZPyOxUAGP6P2DnbPHyeZaXMsgryMgfAyG3I7xW+meirXg=="},
	/* multibyte key (UTF-8 bytes), empty plaintext */
	{"한글키", "", "XUbMQ8+E0A0sLOCGpMgnYFFbSNNA6Fmg2mH1FA=="},
	{"myworld-local-encryption-key-32b", "kakao-access-token-abcdefghijklmnopqrstuvwxyz0123456789", "B9nioZhzGgJEUh428SvxmgM/wgRrYGJymhV0OEeU2GkdW+DI7Oh86LBfn6tpHgCE7RKbWMCqnXLHKe8aq+5q/0W25eutPoUdYmgH9a3Dod10RQ4="},
}

func TestDecryptsWhatJavaEncrypted(t *testing.T) {
	for _, f := range javaFixtures {
		c, err := New(f.key)
		if err != nil {
			t.Fatal(err)
		}
		got, err := c.Decrypt(f.stored)
		if err != nil || got != f.plain {
			t.Errorf("key %q: Decrypt = %q, %v; want %q", f.key, got, err, f.plain)
		}
	}
}

func TestGoOutputHasJavaLayout(t *testing.T) {
	for _, f := range javaFixtures {
		c, _ := New(f.key)
		stored, err := c.Encrypt(f.plain)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := base64.StdEncoding.DecodeString(stored)
		if err != nil {
			t.Fatalf("must be standard Base64 with padding: %v", err)
		}
		/* 12-byte nonce + ciphertext (same length as plaintext) + 16-byte tag, like the Java fixture */
		java, _ := base64.StdEncoding.DecodeString(f.stored)
		if len(raw) != len(java) || len(raw) != 12+len(f.plain)+16 {
			t.Fatalf("layout: go %d bytes, java %d bytes", len(raw), len(java))
		}
		back, err := c.Decrypt(stored)
		if err != nil || back != f.plain {
			t.Fatalf("round trip = %q, %v", back, err)
		}
		again, _ := c.Encrypt(f.plain)
		if again == stored {
			t.Fatal("each encryption must use a fresh nonce")
		}
	}
}

func TestWrongKeyAndGarbageFail(t *testing.T) {
	other, _ := New("another-key")
	if _, err := other.Decrypt(javaFixtures[0].stored); err != ErrDecrypt {
		t.Fatalf("wrong key err = %v", err)
	}
	c, _ := New(javaFixtures[0].key)
	for _, bad := range []string{"", "not base64!", "AAAA", javaFixtures[0].stored[:20] + "A" + javaFixtures[0].stored[21:]} {
		if _, err := c.Decrypt(bad); err != ErrDecrypt {
			t.Errorf("Decrypt(%q) err = %v", bad, err)
		}
	}
	for _, blank := range []string{"", "   ", "\t\n"} {
		if _, err := New(blank); err != ErrNoKey {
			t.Errorf("New(%q) must refuse a blank key like Java", blank)
		}
	}
}
