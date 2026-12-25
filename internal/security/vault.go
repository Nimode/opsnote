package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"github.com/certimate-go/certimate/internal/securefs"
	"github.com/certimate-go/certimate/internal/storage"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"os"
	"path/filepath"
	"strings"
)

const Prefix = "sealed:v1:"
const Mask = "__opsnote_secret__"

func keyPath(pb core.App) string {
	if p := os.Getenv("OPSNOTE_MASTER_KEY_FILE"); p != "" {
		return p
	}
	anchor := storage.Anchor(pb.DataDir())
	sum := sha256.Sum256([]byte(anchor))
	return filepath.Join(filepath.Dir(anchor), "opsnote-secrets", hex.EncodeToString(sum[:8])+".key")
}
func KeyPath(pb core.App) string { return keyPath(pb) }
func checkedKeyPath(pb core.App) (string, error) {
	p := keyPath(pb)
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	root, _ := filepath.Abs(pb.DataDir())
	rel, e := filepath.Rel(root, abs)
	if e == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)) {
		return "", fmt.Errorf("主密钥必须位于业务数据目录之外")
	}
	if e != nil && filepath.VolumeName(root) == filepath.VolumeName(abs) {
		return "", e
	}
	return abs, nil
}
func loadKey(pb core.App, create bool) ([]byte, error) {
	p, err := checkedKeyPath(pb)
	if err != nil {
		return nil, err
	}
	pinned, _ := pb.Store().Get("@opsnoteKeyFingerprint").(string)
	if pinned != "" {
		create = false
	}
	if info, statErr := os.Lstat(p); statErr == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("主密钥必须为普通文件")
	}
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) && create {
		for _, collection := range []string{"certificate", "acme_accounts", "access", "workflow", "workflow_run", "workflow_output", "settings"} {
			if _, e := pb.FindCollectionByNameOrId(collection); e != nil {
				continue
			}
			fields := encryptedJSON[collection]
			if collection == "certificate" || collection == "acme_accounts" {
				fields = []string{"privateKey"}
			}
			for _, field := range fields {
				records, e := pb.FindRecordsByFilter(collection, field+" ~ {:prefix}", "", 1, 0, dbx.Params{"prefix": Prefix})
				if e != nil {
					return nil, e
				}
				if len(records) > 0 {
					return nil, fmt.Errorf("已有加密数据但主密钥缺失，禁止生成替代密钥，请恢复原主密钥")
				}
			}
		}
		if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return nil, fmt.Errorf("无法创建主密钥目录，请配置 OPSNOTE_MASTER_KEY_FILE")
		}
		if err = securefs.Harden(filepath.Dir(p), false); err != nil {
			return nil, err
		}
		b = make([]byte, 32)
		if _, err = rand.Read(b); err != nil {
			return nil, err
		}
		f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(e) {
			return loadKey(pb, false)
		}
		if e != nil {
			return nil, e
		}
		_, err = f.Write(b)
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
	} else if err != nil {
		return nil, fmt.Errorf("主密钥不可用，停止读取敏感数据，请恢复独立备份的密钥")
	}
	if pinned != "" && fingerprint(b) != pinned {
		return nil, fmt.Errorf("主密钥与数据库不匹配")
	}
	if len(b) != 32 {
		return nil, fmt.Errorf("主密钥长度不正确")
	}
	if err = securefs.Harden(filepath.Dir(p), false); err != nil {
		return nil, err
	}
	if err = securefs.Harden(p, false); err != nil {
		return nil, err
	}
	return b, nil
}
func aead(pb core.App, create bool) (cipher.AEAD, error) {
	key, err := loadKey(pb, create)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
func Seal(pb core.App, value, scope string) (string, error) {
	if value == "" {
		return "", nil
	}
	if strings.HasPrefix(value, Prefix) {
		if _, err := Open(pb, value, scope); err != nil {
			return "", err
		}
		return value, nil
	}
	a, err := aead(pb, true)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, a.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	return Prefix + base64.RawStdEncoding.EncodeToString(a.Seal(nonce, nonce, []byte(value), []byte(scope))), nil
}
func Open(pb core.App, value, scope string) (string, error) {
	if !strings.HasPrefix(value, Prefix) {
		return value, nil
	}
	a, err := aead(pb, false)
	if err != nil {
		return "", err
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(value, Prefix))
	if err != nil || len(raw) < a.NonceSize() {
		return "", fmt.Errorf("加密数据格式不正确")
	}
	plain, err := a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], []byte(scope))
	if err != nil {
		return "", fmt.Errorf("敏感数据校验失败，请核对主密钥")
	}
	return string(plain), nil
}
func Config(pb core.App, r *core.Record) (map[string]any, error) {
	var c map[string]any
	err := DecodeJSON(pb, r, "config", &c)
	if c == nil {
		c = map[string]any{}
	}
	return c, err
}
func PrivateKey(pb core.App, r *core.Record) (string, error) {
	return Open(pb, r.GetString("privateKey"), scope(r, "privateKey"))
}
