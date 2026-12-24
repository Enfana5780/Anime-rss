package util

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
)

const encPrefix = "enc:v1:"

type Cipher struct {
	key []byte
}

// LoadOrCreateCipher keeps a 32-byte key next to the database with 0600 mode.
func LoadOrCreateCipher(dataDir string) (*Cipher, error) {
	path := filepath.Join(dataDir, "secret.key")
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err == nil && len(b) < 32 {
		return nil, errors.New("secret.key 长度异常，请从备份恢复原密钥")
	}
	if err == nil {
		sum := sha256.Sum256(b)
		return &Cipher{key: sum[:]}, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0o600); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(key)
	return &Cipher{key: sum[:]}, nil
}

func (c *Cipher) Encrypt(plain string) (string, error) {
	if plain == "" || c == nil {
		return "", nil
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return encPrefix + base64.RawStdEncoding.EncodeToString(out), nil
}

func (c *Cipher) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	if len(encoded) < len(encPrefix) || encoded[:len(encPrefix)] != encPrefix {
		return "", errors.New("不是加密字段")
	}
	raw, err := base64.RawStdEncoding.DecodeString(encoded[len(encPrefix):])
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("密文长度错误")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func MaskSecret(s string) string {
	if s == "" {
		return ""
	}
	chars := []rune(s)
	if len(chars) <= 8 {
		return "********"
	}
	return string(chars[:4]) + "****" + string(chars[len(chars)-2:])
}
