package security

import (
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
)

type loginProtection struct {
	accounts attempts
	captchas captchaStore
}

func loginScope(identity, ip string) captchaScope {
	return captchaScope{identity: strings.ToLower(strings.TrimSpace(identity)), ip: ip}
}

func isLoopbackClient(r *core.RequestEvent) bool {
	if r == nil {
		return false
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(verifiedClientIP(r)))
	return err == nil && ip.Unmap().IsLoopback()
}

func (p *loginProtection) bind(pb core.App) {
	bindFactorLogin(pb)
	pb.OnRecordAuthWithPasswordRequest(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordAuthWithPasswordRequestEvent) error {
		e.Response.Header().Set("Cache-Control", "no-store")
		if len(e.Identity) > 254 {
			return e.BadRequestError("登录信息不正确", nil)
		}
		// 本机回环访问直接放行账号密码校验，不强制图形验证码与本地锁定。
		if isLoopbackClient(e.RequestEvent) {
			err := e.Next()
			if errors.Is(err, errFactor) {
				return e.JSON(http.StatusForbidden, map[string]any{"message": errFactor.Error(), "data": map[string]bool{"factorRequired": true}})
			}
			var apiErr *router.ApiError
			if err != nil && errors.As(err, &apiErr) && apiErr.Status == http.StatusBadRequest {
				return e.BadRequestError("账号或密码不正确", nil)
			}
			return err
		}

		scope := loginScope(e.Identity, verifiedClientIP(e.RequestEvent))
		info, err := e.RequestInfo()
		if err != nil {
			return err
		}
		id, _ := info.Body["captchaId"].(string)
		answer, _ := info.Body["captchaCode"].(string)
		valid := false
		if id != "" {
			valid = p.captchas.consume(scope, id, answer, time.Now())
		}
		if !valid {
			return e.JSON(http.StatusBadRequest, map[string]any{"message": "请输入有效的图形验证码", "data": map[string]any{"captchaRequired": true}})
		}
		key := ""
		if e.Record != nil {
			key = e.Record.Id
		}
		release, err := p.accounts.begin(e.App, key, time.Now())
		if errors.Is(err, errLoginLimited) {
			return e.TooManyRequestsError("登录尝试过于频繁，请稍后再试", nil)
		}
		if err != nil {
			return e.InternalServerError("登录保护状态不可用，请稍后再试", nil)
		}
		defer release()
		err = e.Next()
		if errors.Is(err, errFactor) {
			return e.JSON(http.StatusForbidden, map[string]any{"message": errFactor.Error(), "data": map[string]bool{"factorRequired": true}})
		}
		ok := err == nil || errors.Is(err, apis.ErrMFA)
		if ok {
			if clearErr := p.accounts.success(e.App, key); clearErr != nil {
				e.App.Logger().Error("无法清理登录失败计数", slog.Any("error", clearErr))
			}
		}
		var apiErr *router.ApiError
		if !ok && errors.As(err, &apiErr) && apiErr.Status == http.StatusBadRequest {
			return e.JSON(http.StatusBadRequest, map[string]any{"message": "登录失败，请核对账号密码并输入图形验证码", "data": map[string]any{"captchaRequired": true}})
		}
		return err
	})
	pb.OnServe().BindFunc(func(e *core.ServeEvent) error {
		if err := ensureFactors(e.App); err != nil {
			return err
		}
		if err := initAttemptStore(e.App); err != nil {
			return err
		}
		e.Router.POST("/api/security/login-captcha", func(r *core.RequestEvent) error {
			r.Response.Header().Set("Cache-Control", "no-store")
			var input struct {
				Identity string `json:"identity"`
			}
			if err := r.BindBody(&input); err != nil || len(input.Identity) > 254 || strings.TrimSpace(input.Identity) == "" {
				return r.BadRequestError("请输入登录账号", nil)
			}
			if isLoopbackClient(r) {
				return resp.Ok(r, &loginCaptcha{Required: false})
			}
			scope := loginScope(input.Identity, verifiedClientIP(r))
			challenge, err := p.captchas.issue(scope, time.Now())
			if err != nil {
				return router.NewApiError(http.StatusServiceUnavailable, "验证码暂不可用，请稍后重试", nil)
			}
			return resp.Ok(r, challenge)
		}).Bind(apis.BodyLimit(1024))
		return e.Next()
	})
}
