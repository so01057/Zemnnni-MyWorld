// Package crypto encrypts broker keys and Kakao tokens at rest, in the exact format the Java
// service wrote, so rows written by either side decrypt on the other.
//
// Java counterpart: com.zemnnni.common.util.EncryptionUtil.
//
//	algorithm  AES/GCM/NoPadding, 128-bit tag
//	key        UTF-8 bytes of INVEST_ENCRYPTION_KEY, cut or zero-padded to 32 bytes (AES-256)
//	nonce      12 random bytes
//	stored     standard Base64 (with padding) of nonce || ciphertext || tag
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

const (
	keyLen   = 32
	nonceLen = 12
)

// ErrNoKey is the startup failure when INVEST_ENCRYPTION_KEY is empty, as in Java.
var ErrNoKey = errors.New("[crypto] INVEST_ENCRYPTION_KEY 가 비어 있다")

// ErrDecrypt hides why decryption failed (bad Base64, wrong key, tampered data).
var ErrDecrypt = errors.New("[crypto] 복호화 실패")

// Cipher encrypts and decrypts with one key.
type Cipher struct {
	aead cipher.AEAD
}

// New derives the key the way EncryptionUtil does. A blank key is an error.
func New(raw string) (*Cipher, error) {
	if jv.IsBlank(raw) {
		return nil, ErrNoKey
	}
	key := make([]byte, keyLen)
	copy(key, raw)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt returns Base64(nonce || ciphertext || tag) with a fresh random nonce.
func (c *Cipher) Encrypt(plain string) (string, error) {
	nonce := make([]byte, nonceLen, nonceLen+len(plain)+c.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(c.aead.Seal(nonce, nonce, []byte(plain), nil)), nil
}

// Decrypt reverses Encrypt. Invalid UTF-8 is replaced like Java's new String(bytes, UTF_8).
func (c *Cipher) Decrypt(stored string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(stored)
	if err != nil || len(raw) < nonceLen {
		return "", ErrDecrypt
	}
	plain, err := c.aead.Open(nil, raw[:nonceLen], raw[nonceLen:], nil)
	if err != nil {
		return "", ErrDecrypt
	}
	return strings.ToValidUTF8(string(plain), "�"), nil
}
