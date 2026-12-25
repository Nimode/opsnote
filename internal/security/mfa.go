package security

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/mailer"
	"github.com/pocketbase/pocketbase/tools/router"
	pbsecurity "github.com/pocketbase/pocketbase/tools/security"
)

const mfaManagerKey = "@opsnoteMFAConfig"

type mfaChallenge struct {
	ID, Email, Purpose    string
	Code, Session, Config [32]byte
	Expires, SentAt       time.Time
	Failures              int
}
type mfaManager struct {
	sync.Mutex
	pending    map[string]enrollment
	attempts   attempts
	challenges map[string]mfaChallenge
	lastSent   map[string]time.Time
}
type smtpInput struct {
	Enabled         bool   `json:"enabled"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Username        string `json:"username"`
	Password        string `json:"password"`
	ClearPassword   bool   `json:"clearPassword"`
	TLS             bool   `json:"tls"`
	AuthMethod      string `json:"authMethod"`
	LocalName       string `json:"localName"`
	SenderName      string `json:"senderName"`
	SenderAddress   string `json:"senderAddress"`
	CurrentPassword string `json:"currentPassword"`
}

func realEmail(value string) bool {
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && len(value) <= 254 && !strings.HasSuffix(strings.ToLower(value), "@opsnote.local") && !strings.ContainsAny(value, "\r\n")
}
func smtpFingerprint(pb core.App) [32]byte {
	s := pb.Settings()
	b, _ := json.Marshal(map[string]any{"smtp": s.SMTP, "password": s.SMTP.Password, "name": s.Meta.SenderName, "from": s.Meta.SenderAddress})
	return sha256.Sum256(b)
}
func (m *mfaManager) reauth(e *core.RequestEvent, password string) (*core.Record, error) {
	if password == "" || len(password) > 256 {
		return nil, e.BadRequestError("请输入当前管理员密码", nil)
	}
	admin, err := e.App.FindRecordById(core.CollectionNameSuperusers, e.Auth.Id)
	if err != nil {
		return nil, err
	}
	release, err := m.attempts.begin(e.App, admin.Id, time.Now())
	if err != nil {
		return nil, e.TooManyRequestsError("安全操作过于频繁，请稍后重试", nil)
	}
	defer release()
	if !admin.ValidatePassword(password) {
		return nil, e.BadRequestError("当前密码不正确", nil)
	}
	if err := m.attempts.success(e.App, admin.Id); err != nil {
		return nil, err
	}
	return admin, nil
}
func bindMFA(pb core.App) {
	bindSystemMail(pb)
	m := &mfaManager{challenges: map[string]mfaChallenge{}, lastSent: map[string]time.Time{}}
	pb.OnServe().BindFunc(func(e *core.ServeEvent) error { e.App.Store().Set(mfaManagerKey, m); return e.Next() })
	// 安全配置通过专用入口变更，避免绕过密码及收信验证。
	pb.OnSettingsUpdateRequest().BindFunc(func(e *core.SettingsUpdateRequestEvent) error {
		if e.NewSettings.SMTP != e.OldSettings.SMTP {
			return e.ForbiddenError("请在安全设置中修改系统邮件", nil)
		}
		if e.NewSettings.Meta.SenderAddress != e.OldSettings.Meta.SenderAddress || e.NewSettings.Meta.SenderName != e.OldSettings.Meta.SenderName {
			return e.ForbiddenError("请在安全设置中修改发信信息", nil)
		}
		return e.Next()
	})
	pb.OnCollectionUpdateRequest().BindFunc(func(e *core.CollectionRequestEvent) error {
		if e.Collection.Name == core.CollectionNameSuperusers {
			info, err := e.RequestInfo()
			if err != nil {
				return err
			}
			for key := range info.Body {
				if strings.EqualFold(key, "mfa") || strings.EqualFold(key, "otp") {
					return e.ForbiddenError("请在安全设置中启停 MFA", nil)
				}
			}
		}
		return e.Next()
	})
	pb.OnRecordUpdateRequest(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordRequestEvent) error {
		c, err := e.App.FindCollectionByNameOrId(core.CollectionNameSuperusers)
		if err != nil {
			return err
		}
		if c.MFA.Enabled && e.Record.Email() != e.Record.Original().Email() {
			return e.BadRequestError("请先在安全设置验证并关闭 MFA，再修改登录邮箱", nil)
		}
		return e.Next()
	})
}
func mfaStatus(e *core.RequestEvent) (map[string]any, error) {
	c, err := e.App.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		return nil, err
	}
	s := e.App.Settings()
	return map[string]any{"email": e.Auth.Email(), "mfaEnabled": c.MFA.Enabled, "otpEnabled": c.OTP.Enabled, "smtp": map[string]any{
		"enabled": s.SMTP.Enabled, "host": s.SMTP.Host, "port": s.SMTP.Port, "username": s.SMTP.Username, "hasPassword": s.SMTP.Password != "", "tls": s.SMTP.TLS, "authMethod": s.SMTP.AuthMethod, "localName": s.SMTP.LocalName, "senderName": s.Meta.SenderName, "senderAddress": s.Meta.SenderAddress,
	}}, nil
}
func bindMFARoutes(group *router.RouterGroup[*core.RequestEvent]) {
	manager := func(e *core.RequestEvent) *mfaManager { return e.App.Store().Get(mfaManagerKey).(*mfaManager) }
	group.GET("/mfa", func(e *core.RequestEvent) error {
		status, err := mfaStatus(e)
		if err != nil {
			return err
		}
		e.Response.Header().Set("Cache-Control", "no-store")
		return resp.Ok(e, status)
	})
	group.POST("/smtp", func(e *core.RequestEvent) error {
		var input smtpInput
		if err := e.BindBody(&input); err != nil {
			return e.BadRequestError("邮件配置格式不正确", nil)
		}
		m := manager(e)
		if _, err := m.reauth(e, input.CurrentPassword); err != nil {
			return err
		}
		m.Lock()
		defer m.Unlock()
		c, err := e.App.FindCollectionByNameOrId(core.CollectionNameSuperusers)
		if err != nil {
			return err
		}
		if c.MFA.Enabled {
			return e.BadRequestError("请先通过邮件验证关闭 MFA，再修改系统邮件配置", nil)
		}
		s, err := e.App.Settings().Clone()
		if err != nil {
			return err
		}
		if input.Port < 1 || input.Port > 65535 || len(input.Password) > 4096 || len(input.Username) > 254 || len(input.Host) > 253 || len(input.LocalName) > 253 || len(input.SenderName) > 128 || !realEmail(strings.TrimSpace(input.SenderAddress)) {
			return e.BadRequestError("请检查端口、发信邮箱和字段长度", nil)
		}
		s.SMTP.Enabled = input.Enabled
		s.SMTP.Host = strings.TrimSpace(input.Host)
		s.SMTP.Port = input.Port
		s.SMTP.Username = strings.TrimSpace(input.Username)
		s.SMTP.TLS = input.TLS
		s.SMTP.AuthMethod = input.AuthMethod
		s.SMTP.LocalName = strings.TrimSpace(input.LocalName)
		if input.ClearPassword {
			s.SMTP.Password = ""
		} else if input.Password != "" {
			if strings.HasPrefix(input.Password, Prefix) {
				return e.BadRequestError("请输入原始 SMTP 授权码", nil)
			}
			s.SMTP.Password = input.Password
		}
		if err := s.SMTP.Validate(); err != nil {
			return e.BadRequestError("SMTP 主机或认证方式不正确", nil)
		}
		s.SMTP.Password, err = Seal(e.App, s.SMTP.Password, smtpSecretScope)
		if err != nil {
			return e.InternalServerError("SMTP 凭据保存失败", nil)
		}
		s.Meta.SenderName = strings.TrimSpace(input.SenderName)
		if s.Meta.SenderName == "" {
			s.Meta.SenderName = "OpsNote"
		}
		s.Meta.SenderAddress = strings.TrimSpace(input.SenderAddress)
		if err := e.App.Save(s); err != nil {
			return e.BadRequestError("系统邮件配置保存失败，请检查填写内容", nil)
		}
		clear(m.challenges)
		return resp.Ok(e, nil)
	}).Bind(apis.BodyLimit(16384))
	group.POST("/mfa/test", func(e *core.RequestEvent) error {
		var input struct {
			Email           string `json:"email"`
			Purpose         string `json:"purpose"`
			CurrentPassword string `json:"currentPassword"`
		}
		if err := e.BindBody(&input); err != nil {
			return e.BadRequestError("请求格式不正确", nil)
		}
		m := manager(e)
		admin, err := m.reauth(e, input.CurrentPassword)
		if err != nil {
			return err
		}
		m.Lock()
		defer m.Unlock()
		now := time.Now()
		if now.Sub(m.lastSent[admin.Id]) < time.Minute {
			return e.TooManyRequestsError("请等待 60 秒后再发送邮件", nil)
		}
		c, err := e.App.FindCollectionByNameOrId(core.CollectionNameSuperusers)
		if err != nil {
			return err
		}
		email := strings.TrimSpace(input.Email)
		if input.Purpose == "export" {
			if !c.MFA.Enabled || !admin.Verified() {
				return e.BadRequestError("邮件验证未开启", nil)
			}
			email = admin.Email()
		} else if input.Purpose == "disable" {
			if !c.MFA.Enabled {
				return e.BadRequestError("MFA 尚未开启", nil)
			}
			email = admin.Email()
		} else if input.Purpose != "enable" || c.MFA.Enabled {
			return e.BadRequestError("请选择正确的 MFA 操作", nil)
		}
		if !realEmail(email) || !e.App.Settings().SMTP.Enabled {
			return e.BadRequestError("请先保存可用 SMTP 并填写真实收信邮箱", nil)
		}
		code := pbsecurity.RandomStringWithAlphabet(6, "0123456789")
		challenge := mfaChallenge{ID: pbsecurity.RandomString(32), Email: email, Purpose: input.Purpose, Code: sha256.Sum256([]byte(code)), Session: sha256.Sum256([]byte(e.Request.Header.Get("Authorization"))), Config: smtpFingerprint(e.App), SentAt: now, Expires: now.Add(10 * time.Minute)}
		m.lastSent[admin.Id] = now
		delete(m.challenges, admin.Id)
		message := &mailer.Message{From: mail.Address{Name: e.App.Settings().Meta.SenderName, Address: e.App.Settings().Meta.SenderAddress}, To: []mail.Address{{Address: email}}, Subject: "OpsNote MFA 安全设置验证", Text: fmt.Sprintf("本次操作：%s MFA。验证码：%s，有效期 10 分钟。", map[string]string{"enable": "启用", "disable": "关闭", "export": "导出主密钥恢复包，确认"}[input.Purpose], code)}
		if err := e.App.NewMailClient().Send(message); err != nil {
			return e.BadRequestError("验证邮件发送失败，请检查 SMTP、TLS、账号或授权码", nil)
		}
		m.challenges[admin.Id] = challenge
		return resp.Ok(e, map[string]any{"challengeId": challenge.ID, "email": email, "expiresIn": 600, "resendAfter": 60})
	}).Bind(apis.BodyLimit(4096))
	group.POST("/mfa/confirm", func(e *core.RequestEvent) error {
		var input struct {
			ChallengeID     string `json:"challengeId"`
			Code            string `json:"code"`
			CurrentPassword string `json:"currentPassword"`
		}
		if err := e.BindBody(&input); err != nil {
			return e.BadRequestError("请求格式不正确", nil)
		}
		m := manager(e)
		admin, err := m.reauth(e, input.CurrentPassword)
		if err != nil {
			return err
		}
		m.Lock()
		defer m.Unlock()
		challenge, ok := m.challenges[admin.Id]
		session := sha256.Sum256([]byte(e.Request.Header.Get("Authorization")))
		if !ok || challenge.Purpose == "export" || challenge.ID != input.ChallengeID || challenge.Session != session {
			return e.BadRequestError("请使用当前会话重新发送验证邮件", nil)
		}
		if !challenge.Expires.After(time.Now()) || challenge.Config != smtpFingerprint(e.App) {
			delete(m.challenges, admin.Id)
			return e.BadRequestError("验证码已过期或邮件配置已变更，请重新发送", nil)
		}
		answer := sha256.Sum256([]byte(input.Code))
		if len(input.Code) != 6 || subtle.ConstantTimeCompare(answer[:], challenge.Code[:]) != 1 {
			challenge.Failures++
			if challenge.Failures >= 5 {
				delete(m.challenges, admin.Id)
			} else {
				m.challenges[admin.Id] = challenge
			}
			return e.BadRequestError("验证码错误，连续错误 5 次后需要重新发送", nil)
		}
		err = e.App.RunInTransaction(func(tx core.App) error {
			c, err := tx.FindCollectionByNameOrId(core.CollectionNameSuperusers)
			if err != nil {
				return err
			}
			enabling := challenge.Purpose == "enable"
			if enabling {
				if any, err := hasFactors(tx); err != nil || any {
					return fmt.Errorf("请先关闭验证器")
				}
			}
			if c.MFA.Enabled == enabling {
				return fmt.Errorf("MFA 状态已改变，请重新验证")
			}
			admins, err := tx.FindAllRecords(core.CollectionNameSuperusers)
			if err != nil {
				return err
			}
			for _, record := range admins {
				if enabling && record.Id == admin.Id {
					record.SetEmail(challenge.Email)
					record.SetVerified(true)
				} else if enabling && (!realEmail(record.Email()) || !record.Verified()) {
					return fmt.Errorf("其他管理员尚未设置已验证的真实邮箱，请先完成配置")
				}
				record.RefreshTokenKey()
				if err := tx.Save(record); err != nil {
					return err
				}
			}
			c.MFA.Enabled = enabling
			c.MFA.Rule = ""
			c.OTP.Enabled = enabling
			if enabling {
				c.OTP.Length = 6
				c.OTP.Duration = 600
			}
			return tx.Save(c)
		})
		if err != nil {
			return e.BadRequestError("MFA 设置未生效，请检查邮箱是否占用，以及其他管理员是否有已验证邮箱", nil)
		}
		delete(m.challenges, admin.Id)
		return resp.Ok(e, map[string]any{"mfaEnabled": challenge.Purpose == "enable", "reauthenticate": true, "email": challenge.Email})
	}).Bind(apis.BodyLimit(4096))
}
