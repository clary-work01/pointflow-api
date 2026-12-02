package payment

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

// Cipher 用 AES-256-GCM 加解密商戶金鑰。
// keys 是 key_version → 32 bytes 主金鑰，主金鑰放 env / KMS，絕對不能進 DB 或 git。
// 換 key 的流程：新 key 加進 keys、current 改新版號 → 背景把舊資料重新加密 → 移除舊 key。
type Cipher struct {
	current int
	aeads   map[int]cipher.AEAD
}

func NewCipher(current int, keys map[int][]byte) (*Cipher, error) {
	aeads := make(map[int]cipher.AEAD, len(keys))

	for v, k := range keys {
		if len(k) != 32 {
			return nil, fmt.Errorf("payment key v%d: want 32 bytes, got %d", v, len(k))
		}
		block, err := aes.NewCipher(k)
		if err != nil {
			return nil, fmt.Errorf("payment key v%d: %w", v, err)
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, fmt.Errorf("payment key v%d: %w", v, err)
		}
		aeads[v] = gcm
	}
	if _, ok := aeads[current]; !ok {
		return nil, fmt.Errorf("payment key: current version %d not provided", current)
	}
	return &Cipher{current: current, aeads: aeads}, nil
}

// aad 綁定「這筆密文屬於哪個商戶」，DB 被人把 A 商戶的密文複製到 B 商戶時會解不開
func credAAD(providerID int64, merchantNo string) []byte {
	return fmt.Appendf(nil, "%d:%s", providerID, merchantNo)
}

func (c *Cipher) Encrypt(plain, aad []byte) (enc string, version int, err error) {
	gcm := c.aeads[c.current]
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", 0, fmt.Errorf("gen nonce: %w", err)
	}
	out := gcm.Seal(nonce, nonce, plain, aad)
	return base64.StdEncoding.EncodeToString(out), c.current, nil
}

func (c *Cipher) Decrypt(enc string, version int, aad []byte) ([]byte, error) {
	gcm, ok := c.aeads[version]
	if !ok {
		return nil, fmt.Errorf("decrypt: unknown key version %d", version)
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return nil, fmt.Errorf("decrypt: base64: %w", err)
	}
	if len(raw) < gcm.NonceSize() {
		return nil, errors.New("decrypt: ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}
	return plain, nil
}
