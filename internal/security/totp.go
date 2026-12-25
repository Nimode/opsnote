package security

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/pquerna/otp/totp"
)

type factor struct {
	ID     string `db:"account_id"`
	Secret string
	Last   int64
	Codes  string
}

type enrollment struct {
	secret   string
	session  [32]byte
	expires  time.Time
	failures int
}

var errFactor = errors.New("请输入有效的动态验证码或一次性恢复码")

func ensureFactors(pb core.App) error {
	_, err := pb.NonconcurrentDB().NewQuery(`CREATE TABLE IF NOT EXISTS _opsnote_factors (
 account_id TEXT PRIMARY KEY REFERENCES _superusers(id) ON DELETE CASCADE,
 secret TEXT NOT NULL, last INTEGER NOT NULL, codes TEXT NOT NULL)`).Execute()
	return err
}
func getFactor(pb core.App, id string) (*factor, error) {
	var f factor
	err := pb.DB().NewQuery("SELECT * FROM _opsnote_factors WHERE account_id={:id}").Bind(dbx.Params{"id": id}).One(&f)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !IsSealed(f.Secret) {
		return nil, errors.New("验证器密钥格式异常")
	}
	return &f, nil
}
func hasFactors(pb core.App) (bool, error) {
	var n int
	err := pb.DB().NewQuery("SELECT COUNT(*) FROM _opsnote_factors").Row(&n)
	return n != 0, err
}
func factorStep(secret, code string, last int64, now time.Time) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	for _, offset := range []int64{0, -1, 1} {
		step := now.Unix()/30 + offset
		if step <= last {
			continue
		}
		want, err := totp.GenerateCode(secret, time.Unix(step*30, 0))
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}
func recoveryDigest(code string) string {
	h := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(h[:])
}
func factorScope(id string) string { return "_opsnote_factors/" + id + "/secret" }

// 在写事务中消费时间步或恢复码，防止并发重放。
func consumeFactor(pb core.App, id, code string, allowRecovery bool) error {
	return pb.RunInTransaction(func(tx core.App) error {
		f, err := getFactor(tx, id)
		if err != nil {
			return err
		}
		if f == nil {
			return errFactor
		}
		code = strings.TrimSpace(code)
		if len(code) == 6 {
			secret, err := Open(tx, f.Secret, factorScope(id))
			if err != nil {
				return err
			}
			step, ok := factorStep(secret, code, f.Last, time.Now())
			if !ok {
				return errFactor
			}
			f.Last = step
		} else {
			if !allowRecovery || len(code) < 26 || len(code) > 64 {
				return errFactor
			}
			digest := recoveryDigest(code)
			codes := strings.Fields(f.Codes)
			matched := false
			for i, h := range codes {
				if subtle.ConstantTimeCompare([]byte(h), []byte(digest)) == 1 {
					f.Codes = strings.Join(append(codes[:i], codes[i+1:]...), " ")
					matched = true
					break
				}
			}
			if !matched {
				return errFactor
			}
		}
		_, err = tx.NonconcurrentDB().NewQuery("UPDATE _opsnote_factors SET last={:last},codes={:codes} WHERE account_id={:id}").Bind(dbx.Params{"id": id, "last": f.Last, "codes": f.Codes}).Execute()
		return err
	})
}

func bindFactorLogin(pb core.App) {
	pb.OnRecordAuthRequest(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordAuthRequestEvent) error {
		f, err := getFactor(e.App, e.Record.Id)
		if err != nil {
			return e.InternalServerError("无法读取验证器状态", nil)
		}
		if f == nil {
			return e.Next()
		}
		// 已认证会话只能刷新自己的令牌。新登录必须通过密码和动态验证码。
		if e.AuthMethod == "" && e.HasSuperuserAuth() && e.Auth.Id == e.Record.Id {
			return e.Next()
		}
		if e.AuthMethod != core.MFAMethodPassword {
			return e.ForbiddenError("请使用密码及动态验证码登录", nil)
		}
		info, err := e.RequestInfo()
		if err != nil {
			return err
		}
		code, _ := info.Body["factorCode"].(string)
		if err = consumeFactor(e.App, e.Record.Id, code, true); err != nil {
			return errFactor
		}
		return e.Next()
	})
}

func clearFactor(tx core.App, id string) error {
	_, err := tx.NonconcurrentDB().NewQuery("DELETE FROM _opsnote_factors WHERE account_id={:id}").Bind(dbx.Params{"id": id}).Execute()
	return err
}

// ResetFactors 用于本机控制台在验证器丢失时撤销所有管理员的第二因素。
func ResetFactors(tx core.App) error {
	if err := ensureFactors(tx); err != nil {
		return err
	}
	_, err := tx.NonconcurrentDB().NewQuery("DELETE FROM _opsnote_factors").Execute()
	return err
}

type sensitiveInput struct {
	CurrentPassword, Code, RecoveryPassword, Bundle, ChallengeID string
}

func sensitiveRequest(e *core.RequestEvent) (*mfaManager, *core.Record, sensitiveInput, error) {
	var in sensitiveInput
	if e.BindBody(&in) != nil {
		return nil, nil, in, e.BadRequestError("请求格式不正确", nil)
	}
	m := e.App.Store().Get(mfaManagerKey).(*mfaManager)
	admin, err := m.reauth(e, in.CurrentPassword)
	if err == nil && admin.TokenKey() != e.Auth.TokenKey() {
		err = e.UnauthorizedError("请重新登录", nil)
	}
	return m, admin, in, err
}

func bindFactorRoutes(group *router.RouterGroup[*core.RequestEvent]) {
	group.POST("/totp/start", func(e *core.RequestEvent) error {
		m, a, _, err := sensitiveRequest(e)
		if err != nil {
			return err
		}
		m.Lock()
		defer m.Unlock()
		f, err := getFactor(e.App, a.Id)
		if err != nil {
			return err
		}
		if f != nil || a.Collection().MFA.Enabled {
			return e.BadRequestError("请先验证并关闭现有的第二因素", nil)
		}
		key, err := totp.Generate(totp.GenerateOpts{Issuer: "OpsNote", AccountName: a.Email(), SecretSize: 20})
		if err != nil {
			return e.InternalServerError("生成验证器密钥失败", nil)
		}
		if m.pending == nil {
			m.pending = map[string]enrollment{}
		}
		m.pending[a.Id] = enrollment{secret: key.Secret(), session: sha256.Sum256([]byte(e.Request.Header.Get("Authorization"))), expires: time.Now().Add(5 * time.Minute)}
		e.Response.Header().Set("Cache-Control", "no-store")
		return resp.Ok(e, map[string]string{"uri": key.URL(), "secret": key.Secret()})
	}).Bind(apis.BodyLimit(4096))

	for _, action := range []string{"enable", "disable", "renew"} {
		group.POST("/totp/"+action, func(e *core.RequestEvent) error {
			m, a, in, err := sensitiveRequest(e)
			if err != nil {
				return err
			}
			m.Lock()
			defer m.Unlock()
			var codes, hashes []string
			if action != "disable" {
				for range 10 {
					code := rand.Text()
					codes = append(codes, code)
					hashes = append(hashes, recoveryDigest(code))
				}
			}
			err = e.App.RunInTransaction(func(tx core.App) error {
				admin, err := tx.FindRecordById(core.CollectionNameSuperusers, a.Id)
				if err != nil || admin.TokenKey() != a.TokenKey() || admin.Collection().MFA.Enabled {
					return errFactor
				}
				if action == "enable" {
					p, ok := m.pending[a.Id]
					if !ok || p.session != sha256.Sum256([]byte(e.Request.Header.Get("Authorization"))) || !p.expires.After(time.Now()) || p.failures >= 5 {
						return errFactor
					}
					step, ok := factorStep(p.secret, in.Code, 0, time.Now())
					if !ok {
						p.failures++
						m.pending[a.Id] = p
						return errFactor
					}
					sealed, err := Seal(tx, p.secret, factorScope(a.Id))
					if err != nil {
						return err
					}
					_, err = tx.NonconcurrentDB().NewQuery("INSERT INTO _opsnote_factors(account_id,secret,last,codes) VALUES({:id},{:secret},{:last},{:codes})").Bind(dbx.Params{"id": a.Id, "secret": sealed, "last": step, "codes": strings.Join(hashes, " ")}).Execute()
					if err != nil {
						return err
					}
				} else {
					if err = consumeFactor(tx, a.Id, in.Code, action == "disable"); err != nil {
						return err
					}
					if action == "disable" {
						err = clearFactor(tx, a.Id)
					} else {
						_, err = tx.NonconcurrentDB().NewQuery("UPDATE _opsnote_factors SET codes={:codes} WHERE account_id={:id}").Bind(dbx.Params{"id": a.Id, "codes": strings.Join(hashes, " ")}).Execute()
					}
					if err != nil {
						return err
					}
				}
				admin.RefreshTokenKey()
				return tx.Save(admin)
			})
			if err != nil {
				return e.BadRequestError("验证失败，请检查动态码、恢复码或重新绑定。每个动态码仅可用一次", nil)
			}
			delete(m.pending, a.Id)
			e.Response.Header().Set("Cache-Control", "no-store")
			e.App.Logger().Info("管理员验证器已更新", "admin", a.Id, "action", action)
			return resp.Ok(e, map[string]any{"codes": codes})
		}).Bind(apis.BodyLimit(4096))
	}
}
