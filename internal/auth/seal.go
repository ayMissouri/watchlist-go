package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
)

var ErrNoSealKey = errors.New("YOUTUBE_TOKEN_KEY must be 32 base64-encoded bytes")

func sealer() (cipher.AEAD, error) {
	key, err := base64.StdEncoding.DecodeString(os.Getenv("YOUTUBE_TOKEN_KEY"))
	if err != nil || len(key) != 32 {
		return nil, ErrNoSealKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func Seal(userID string, plain []byte) ([]byte, error) {
	aead, err := sealer()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plain, []byte(userID)), nil
}

func Open(userID string, sealed []byte) ([]byte, error) {
	aead, err := sealer()
	if err != nil {
		return nil, err
	}
	if len(sealed) < aead.NonceSize() {
		return nil, errors.New("sealed value too short")
	}
	n := aead.NonceSize()
	return aead.Open(nil, sealed[:n], sealed[n:], []byte(userID))
}
