package security

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/certimate-go/certimate/internal/securefs"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
)

type keyState struct {
	Fingerprint string `json:"fingerprint"`
	Exported    int64  `json:"exported"`
	Verified    int64  `json:"verified"`
}

func fingerprint(key []byte) string {
	h := sha256.Sum256(key)
	return hex.EncodeToString(h[:])
}
func ensureKeyState(pb core.App) error {
	_, err := pb.NonconcurrentDB().NewQuery(`CREATE TABLE IF NOT EXISTS _opsnote_key_status(
 id INTEGER PRIMARY KEY CHECK(id=1), fingerprint TEXT NOT NULL, exported INTEGER NOT NULL DEFAULT 0, verified INTEGER NOT NULL DEFAULT 0)`).Execute()
	return err
}
func keyStatus(pb core.App) (keyState, error) {
	var rows []keyState
	err := pb.DB().NewQuery("SELECT fingerprint,exported,verified FROM _opsnote_key_status WHERE id=1").All(&rows)
	if err != nil || len(rows) == 0 {
		return keyState{}, err
	}
	return rows[0], nil
}
func rememberKey(pb core.App, key []byte) error {
	_, err := pb.NonconcurrentDB().NewQuery("INSERT OR IGNORE INTO _opsnote_key_status (id,fingerprint) VALUES(1,{:fp})").Bind(dbx.Params{"fp": fingerprint(key)}).Execute()
	return err
}

func exportBundle(key []byte, password string) (string, error) {
	r, err := age.NewScryptRecipient(password)
	if err != nil {
		return "", err
	}
	r.SetWorkFactor(18)
	var out bytes.Buffer
	w, err := age.Encrypt(&out, r)
	if err != nil {
		return "", err
	}
	if _, err = w.Write(key); err != nil {
		return "", err
	}
	if err = w.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

var errBundle = errors.New("恢复密码、恢复包或密钥指纹不匹配")

func readBundle(bundle, password string) ([]byte, error) {
	if len(bundle) > 4096 || len(password) > 256 {
		return nil, errBundle
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(bundle))
	if err != nil {
		return nil, errBundle
	}
	id, err := age.NewScryptIdentity(password)
	if err != nil {
		return nil, errBundle
	}
	id.SetMaxWorkFactor(18)
	r, err := age.Decrypt(bytes.NewReader(b), id)
	if err != nil {
		return nil, errBundle
	}
	key, err := io.ReadAll(io.LimitReader(r, 33))
	if err != nil || len(key) != 32 {
		clear(key)
		return nil, errBundle
	}
	return key, nil
}

// RestoreKey 只在本机为匹配的数据库恢复缺失文件，禁止覆盖已有主密钥。
func RestoreKey(pb core.App, bundle, password string) error {
	state, err := keyStatus(pb)
	if err != nil || state.Fingerprint == "" {
		return errors.New("数据库缺少密钥指纹，需使用匹配的原密钥文件")
	}
	key, err := readBundle(bundle, password)
	if err != nil {
		return err
	}
	defer clear(key)
	if fingerprint(key) != state.Fingerprint {
		return errBundle
	}
	p, err := checkedKeyPath(pb)
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err = securefs.Harden(dir, false); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("密钥目标已存在或无法创建，已停止恢复")
	}
	if err = securefs.Harden(p, false); err == nil {
		_, err = f.Write(key)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		os.Remove(p)
		return errors.New("密钥写入失败")
	}
	pb.Logger().Info("已通过本机控制台恢复主密钥")
	return nil
}

func (m *mfaManager) authorizeExport(e *core.RequestEvent, a *core.Record, in sensitiveInput) bool {
	m.Lock()
	defer m.Unlock()
	if a.Collection().MFA.Enabled {
		c, ok := m.challenges[a.Id]
		if !ok || c.Purpose != "export" || c.ID != in.ChallengeID || c.Email != a.Email() || c.Session != sha256.Sum256([]byte(e.Request.Header.Get("Authorization"))) || !c.Expires.After(time.Now()) || c.Config != smtpFingerprint(e.App) {
			return false
		}
		delete(m.challenges, a.Id)
		code := sha256.Sum256([]byte(in.Code))
		if subtle.ConstantTimeCompare(c.Code[:], code[:]) != 1 {
			c.Failures++
			if c.Failures < 5 {
				m.challenges[a.Id] = c
			}
			return false
		}
		return true
	}
	f, err := getFactor(e.App, a.Id)
	return err == nil && (f == nil || consumeFactor(e.App, a.Id, in.Code, false) == nil)
}

func bindRecoveryRoutes(group *router.RouterGroup[*core.RequestEvent]) {
	group.GET("/key/status", func(e *core.RequestEvent) error {
		state, err := keyStatus(e.App)
		if err != nil {
			return err
		}
		key, err := loadKey(e.App, false)
		healthy := err == nil && state.Fingerprint == fingerprint(key)
		clear(key)
		f, err := getFactor(e.App, e.Auth.Id)
		if err != nil {
			return err
		}
		n := 0
		if f != nil {
			n = len(strings.Fields(f.Codes))
		}
		if len(state.Fingerprint) > 16 {
			state.Fingerprint = state.Fingerprint[:16]
		}
		anyTOTP, err := hasFactors(e.App)
		if err != nil {
			return err
		}
		return resp.Ok(e, map[string]any{"key": state, "healthy": healthy, "path": KeyPath(e.App), "totp": f != nil, "anyTotp": anyTOTP, "remaining": n, "email": e.Auth.Collection().MFA.Enabled})
	})
	// 对内存密集的口令派生限制并发，避免耗尽服务内存。
	slots := make(chan struct{}, 1)
	for _, op := range []string{"export", "verify"} {
		group.POST("/key/"+op, func(e *core.RequestEvent) error {
			e.Response.Header().Set("Cache-Control", "no-store")
			m, a, in, err := sensitiveRequest(e)
			if err != nil {
				return err
			}
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			default:
				return e.TooManyRequestsError("正在处理恢复包，请稍后再试", nil)
			}
			key, err := loadKey(e.App, false)
			if err != nil {
				return e.BadRequestError("请检查主密钥及权限", nil)
			}
			defer clear(key)
			state, err := keyStatus(e.App)
			if err != nil || state.Fingerprint != fingerprint(key) {
				return e.BadRequestError("主密钥与数据库不匹配", nil)
			}
			result := map[string]any{}
			query := "UPDATE _opsnote_key_status SET verified={:now} WHERE id=1"
			if op == "export" {
				if !StrongPassword(in.RecoveryPassword) || in.RecoveryPassword == in.CurrentPassword {
					return e.BadRequestError("请设置独立的强恢复密码，至少 8 个字符", nil)
				}
				if !m.authorizeExport(e, a, in) {
					return e.BadRequestError("请重新验证第二因素", nil)
				}
				bundle, err := exportBundle(key, in.RecoveryPassword)
				if err != nil {
					return e.InternalServerError("导出恢复包失败", nil)
				}
				result["bundle"] = bundle
				query = "UPDATE _opsnote_key_status SET exported={:now},verified=0 WHERE id=1"
			} else {
				recovered, err := readBundle(in.Bundle, in.RecoveryPassword)
				defer clear(recovered)
				if err != nil || subtle.ConstantTimeCompare(key, recovered) != 1 {
					return e.BadRequestError(errBundle.Error(), nil)
				}
			}
			if _, err = e.App.NonconcurrentDB().NewQuery(query).Bind(dbx.Params{"now": time.Now().UnixMilli()}).Execute(); err != nil {
				return err
			}
			e.App.Logger().Info("主密钥恢复包操作成功", "action", op, "admin", a.Id)
			return resp.Ok(e, result)
		}).Bind(apis.BodyLimit(8192))
	}
}
