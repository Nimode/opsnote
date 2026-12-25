package assets

import (
	crand "crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/pocketbase/pocketbase/core"

	"github.com/certimate-go/certimate/pkg/utils/crypto"
)

const (
	// 密钥文件名，位于 PocketBase 数据目录下。
	secretFileName = ".secret"
	// AES-256 密钥长度。
	secretKeySize = 32
	// 密文前缀，用于区分明文与密文，便于将来平滑迁移。
	cipherPrefix = "enc:"
	// 对外展示的掩码占位符，列表接口只返回它而不返回明文。
	PasswordMask = "__encrypted__"
	// 前端提交该标记表示「清空已保存的密码」。
	PasswordClearMarker = "__clear__"
)

var (
	cryptorOnce sync.Once
	cryptor     crypto.AESCryptor
	cryptorErr  error
)

// GetCryptor 返回用于字段加解密的 AES 实例。
// 首次调用时生成随机密钥并持久化到 <DataDir>/.secret（权限 0600）。
//
// 注意：该密钥一旦丢失，所有已加密的密码将永久无法解密。
// 备份 pb_data 时必须连同 .secret 一起备份。
func GetCryptor(app core.App) (crypto.AESCryptor, error) {
	cryptorOnce.Do(func() {
		cryptor, cryptorErr = loadOrCreateCryptor(app)
	})
	return cryptor, cryptorErr
}

func loadOrCreateCryptor(app core.App) (crypto.AESCryptor, error) {
	secretPath := filepath.Join(app.DataDir(), secretFileName)

	key, err := os.ReadFile(secretPath)
	if err == nil {
		if len(key) != secretKeySize {
			return nil, fmt.Errorf("assets: invalid secret key length: got %d, want %d", len(key), secretKeySize)
		}
		return crypto.NewAESCryptor(key), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("assets: failed to read secret: %w", err)
	}

	// 首次运行：生成密钥
	newKey := make([]byte, secretKeySize)
	if _, err := crand.Read(newKey); err != nil {
		return nil, fmt.Errorf("assets: failed to generate secret: %w", err)
	}
	if err := os.WriteFile(secretPath, newKey, 0o600); err != nil {
		return nil, fmt.Errorf("assets: failed to persist secret: %w", err)
	}

	return crypto.NewAESCryptor(newKey), nil
}

// EncryptString 加密明文，返回带前缀的 base64 密文。
// 空字符串原样返回，不做加密。
//
// 注意：这里不能因为明文以 cipherPrefix 开头就跳过加密，
// 否则用户密码恰好是 "enc:xxx" 时会被原样存成明文。
func EncryptString(c crypto.AESCryptor, plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}

	ciphertext, err := c.CBCEncrypt([]byte(plaintext))
	if err != nil {
		return "", fmt.Errorf("assets: failed to encrypt: %w", err)
	}

	return cipherPrefix + base64.StdEncoding.EncodeToString(ciphertext), nil
}

// DecryptString 解密带前缀的 base64 密文。
// 空字符串与未带前缀的值原样返回（兼容历史明文）。
func DecryptString(c crypto.AESCryptor, s string) (string, error) {
	if s == "" {
		return "", nil
	}
	if !strings.HasPrefix(s, cipherPrefix) {
		return s, nil
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(s, cipherPrefix))
	if err != nil {
		return "", fmt.Errorf("assets: failed to decode ciphertext: %w", err)
	}

	plaintext, err := c.CBCDecrypt(raw)
	if err != nil {
		return "", fmt.Errorf("assets: failed to decrypt: %w", err)
	}

	return string(plaintext), nil
}

// IsEncrypted 判断字符串是否为密文。
func IsEncrypted(s string) bool {
	return strings.HasPrefix(s, cipherPrefix)
}
