package security

import (
	"fmt"
	"github.com/certimate-go/certimate/internal/adminsetup"
	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/hook"
	"github.com/pocketbase/pocketbase/tools/router"
	"net/http"
	"strings"
	"sync"
)

var weakCache sync.Map

func MustChangePassword(r *core.Record) bool {
	if r == nil || r.Collection().Name != core.CollectionNameSuperusers {
		return false
	}
	value, ok := r.GetRaw("password").(*core.PasswordFieldValue)
	if !ok {
		return true
	}
	key := r.Id + value.Hash
	if v, ok := weakCache.Load(key); ok {
		return v.(bool)
	}
	weak := false
	for _, p := range []string{"1234567890", "123456789012", "admin123456", "adminadmin"} {
		if r.ValidatePassword(p) {
			weak = true
			break
		}
	}
	weakCache.Store(key, weak)
	return weak
}
func StrongPassword(p string) bool { return adminsetup.Strong(p) }
func BindAuth(pb core.App) {
	bindSetup(pb)
	bindMFA(pb)
	bindAudit(pb)
	bindNetwork(pb)
	(&loginProtection{}).bind(pb)
	pb.OnRecordValidate(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordEvent) error {
		if e.App.Store().Has("@opsnoteSecurityReady") && !e.App.Store().Has("@opsnoteAllowDefaultAdminInit") {
			if p, ok := e.Record.GetRaw("password").(*core.PasswordFieldValue); ok && p.Plain != "" && !StrongPassword(p.Plain) {
				return fmt.Errorf("密码至少 8 位且包含至少三类字符")
			}
		}
		return e.Next()
	})
	pb.OnRecordUpdateRequest(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordRequestEvent) error {
		info, err := e.RequestInfo()
		if err != nil {
			return err
		}
		if p, ok := info.Body["password"].(string); ok && !StrongPassword(p) {
			return e.BadRequestError("新密码至少 8 位，并包含大小写字母、数字、符号中的至少三类", nil)
		}
		return e.Next()
	})
	pb.OnServe().BindFunc(func(e *core.ServeEvent) error {
		e.Router.Bind(&hook.Handler[*core.RequestEvent]{Id: "opsnoteRequirePasswordChange", Priority: apis.DefaultLoadAuthTokenMiddlewarePriority + 7, Func: func(r *core.RequestEvent) error {
			path := r.Request.URL.Path
			if r.HasSuperuserAuth() && MustChangePassword(r.Auth) && strings.HasPrefix(path, "/api/") && path != "/api/security/status" && path != "/api/security/password" && path != "/api/health" && !strings.HasSuffix(path, "/auth-with-password") && !strings.HasSuffix(path, "/auth-with-otp") && !strings.HasSuffix(path, "/request-otp") {
				return r.JSON(http.StatusPreconditionRequired, map[string]any{"message": "请先修改初始化密码", "data": map[string]any{"code": "password_change_required"}})
			}
			if r.HasSuperuserAuth() {
				r.Response.Header().Set("Cache-Control", "no-store")
			}
			return r.Next()
		}})
		group := e.Router.Group("/api/security")
		group.Bind(apis.RequireSuperuserAuth())
		bindSecurityRoutes(group)
		return e.Next()
	})
}
func bindSecurityRoutes(group *router.RouterGroup[*core.RequestEvent]) {
	group.GET("/accesses/{id}/references", func(e *core.RequestEvent) error {
		if _, err := e.App.FindRecordById("access", e.Request.PathValue("id")); err != nil {
			return e.NotFoundError("授权不存在", nil)
		}
		references, err := FindAccessReferences(e.App, e.Request.PathValue("id"))
		if err != nil {
			return err
		}
		return resp.Ok(e, references)
	})
	bindMFARoutes(group)
	bindFactorRoutes(group)
	bindRecoveryRoutes(group)
	bindAuditRoutes(group)
	bindNetworkRoutes(group)
	group.GET("/protection", func(e *core.RequestEvent) error {
		collection, err := e.App.FindCollectionByNameOrId(core.CollectionNameSuperusers)
		if err != nil {
			return err
		}
		users, err := e.App.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		return resp.Ok(e, map[string]any{"persistentCooldown": true, "accountConcurrency": 1, "globalConcurrency": 4, "mfaEnabled": collection.MFA.Enabled, "smtpConfigured": e.App.Settings().SMTP.Enabled, "emailConfigured": !strings.HasSuffix(strings.ToLower(e.Auth.Email()), "@opsnote.local"), "publicRegistrationEnabled": users.CreateRule != nil && *users.CreateRule == ""})
	})
	group.GET("/status", func(e *core.RequestEvent) error {
		weak := MustChangePassword(e.Auth)
		result := map[string]any{"mustChangePassword": weak}
		if !weak {
			result["masterKeyFile"] = KeyPath(e.App)
		}
		return resp.Ok(e, result)
	})
	group.POST("/password", func(e *core.RequestEvent) error {
		var input struct {
			OldPassword string `json:"oldPassword"`
			Password    string `json:"password"`
			Confirm     string `json:"passwordConfirm"`
		}
		if err := e.BindBody(&input); err != nil {
			return e.BadRequestError("输入不正确", nil)
		}
		if !e.Auth.ValidatePassword(input.OldPassword) {
			return e.BadRequestError("当前密码不正确", nil)
		}
		if input.Password != input.Confirm || !StrongPassword(input.Password) || input.Password == input.OldPassword {
			return e.BadRequestError("新密码至少 8 位、包含至少三类字符，且不能与原密码相同", nil)
		}
		e.Auth.SetPassword(input.Password)
		if err := e.App.Save(e.Auth); err != nil {
			return e.InternalServerError("密码修改失败", err)
		}
		return resp.Ok(e, nil)
	})
	group.POST("/accesses/{id}/reveal", func(e *core.RequestEvent) error {
		r, err := e.App.FindRecordById("access", e.Request.PathValue("id"))
		if err != nil || !r.GetDateTime("deleted").IsZero() {
			return e.NotFoundError("授权不存在", nil)
		}
		cfg, err := Config(e.App, r)
		if err != nil {
			return e.InternalServerError("授权解密失败", nil)
		}
		out := r.PublicExport()
		out["config"] = cfg
		e.Response.Header().Set("Cache-Control", "no-store")
		return resp.Ok(e, out)
	})
	group.POST("/certificates/{id}/reveal", func(e *core.RequestEvent) error {
		r, err := e.App.FindRecordById("certificate", e.Request.PathValue("id"))
		if err != nil || !r.GetDateTime("deleted").IsZero() {
			return e.NotFoundError("证书不存在", nil)
		}
		key, err := PrivateKey(e.App, r)
		if err != nil {
			return e.InternalServerError("私钥解密失败", nil)
		}
		e.Response.Header().Set("Cache-Control", "no-store")
		return resp.Ok(e, map[string]any{"privateKey": key})
	})
}
func ConfigureAuthentication(pb core.App) error {
	pb.Store().Set("@opsnoteAllowDefaultAdminInit", true)
	err := adminsetup.EnsureDefault(pb, KeyPath(pb))
	pb.Store().Remove("@opsnoteAllowDefaultAdminInit")
	if err != nil {
		return err
	}
	s := pb.Settings()
	if s.SMTP.Password != "" {
		sealed, err := Seal(pb, s.SMTP.Password, smtpSecretScope)
		if err != nil {
			return fmt.Errorf("SMTP 凭据保护失败")
		}
		s.SMTP.Password = sealed
	}
	s.TrustedProxy.Headers = []string{"X-Forwarded-For"}
	s.TrustedProxy.UseLeftmostIP = false
	s.RateLimits.Enabled = true
	for _, rule := range []core.RateLimitRule{
		{Label: "POST /api/security/totp/", Duration: 60, MaxRequests: 5},
		{Label: "POST /api/security/key/", Duration: 60, MaxRequests: 5},
		{Label: "POST /api/security/setup", Duration: 60, MaxRequests: 6},
		{Label: "*:requestOTP", Duration: 60, MaxRequests: 3}, {Label: "POST /api/security/password", Duration: 60, MaxRequests: 5}, {Label: "POST /api/security/login-captcha", Duration: 60, MaxRequests: 20}} {
		exists := false
		for _, existing := range s.RateLimits.Rules {
			if existing.Label == rule.Label {
				exists = true
			}
		}
		if !exists {
			s.RateLimits.Rules = append(s.RateLimits.Rules, rule)
		}
	}
	rule := core.RateLimitRule{Label: "*:auth", Audience: "", Duration: 60, MaxRequests: 10}
	found := false
	for i, r := range s.RateLimits.Rules {
		if r.Label == rule.Label {
			found = true
			if r.MaxRequests <= 0 || r.Duration <= 0 || int64(r.MaxRequests)*60 > 10*r.Duration {
				s.RateLimits.Rules[i] = rule
			}
		}
	}
	if !found {
		s.RateLimits.Rules = append(s.RateLimits.Rules, rule)
	}
	if err := pb.Save(s); err != nil {
		return err
	}
	// 本项目使用管理员账号；未使用的普通用户集合关闭公开注册及密码认证。
	if users, err := pb.FindCollectionByNameOrId("users"); err == nil {
		records, e := pb.FindRecordsByFilter(users, "", "", 1, 0)
		if e != nil {
			return e
		}
		if users.CreateRule != nil || len(records) == 0 && users.PasswordAuth.Enabled {
			users.CreateRule = nil
			if len(records) == 0 {
				users.PasswordAuth.Enabled = false
			}
			if e := pb.Save(users); e != nil {
				return e
			}
		}
	}
	markers, err := pb.FindRecordsByFilter("settings", "name = 'securityHardening'", "", 1, 0)
	if err != nil {
		return err
	}
	if len(markers) == 0 {
		admins, err := pb.FindAllRecords(core.CollectionNameSuperusers)
		if err != nil {
			return err
		}
		for _, admin := range admins {
			admin.RefreshTokenKey()
			if err = pb.Save(admin); err != nil {
				return err
			}
		}
		c, err := pb.FindCollectionByNameOrId("settings")
		if err != nil {
			return err
		}
		marker := core.NewRecord(c)
		marker.Set("name", "securityHardening")
		marker.Set("content", map[string]any{"version": 1})
		if err = pb.Save(marker); err != nil {
			return err
		}
	}
	collection, err := pb.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		return err
	}
	if collection.AuthToken.Duration > 8*60*60 {
		collection.AuthToken.Duration = 8 * 60 * 60
		if err = pb.Save(collection); err != nil {
			return fmt.Errorf("无法设置管理员会话有效期：%w", err)
		}
	}
	pb.Store().Set("@opsnoteSecurityReady", true)
	return nil
}
