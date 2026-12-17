// Package secret mengenkripsi data rahasia (API key WAHA) sebelum disimpan di database.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
)

type Box struct{ aead cipher.AEAD }

// New membuat kotak enkripsi AES-256-GCM dari ENCRYPTION_KEY.
// Kunci apa pun diubah jadi 32 byte lewat SHA-256; minimal 32 karakter.
func New(key string) (*Box, error) {
	if len(key) < 32 {
		return nil, errors.New("ENCRYPTION_KEY minimal 32 karakter (buat dengan: openssl rand -hex 32)")
	}
	k := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(k[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

func (b *Box) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b.aead.Seal(nonce, nonce, []byte(plain), nil)), nil
}

func (b *Box) Decrypt(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", errors.New("data terenkripsi rusak")
	}
	n := b.aead.NonceSize()
	out, err := b.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return "", fmt.Errorf("gagal membuka API key; apakah ENCRYPTION_KEY berubah? %w", err)
	}
	return string(out), nil
}
