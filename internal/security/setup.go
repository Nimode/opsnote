package security

import (
	"errors"
	"github.com/certimate-go/certimate/internal/adminsetup"
	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

func bindSetup(pb core.App) {
	pb.OnServe().BindFunc(func(e *core.ServeEvent) error {
		// 首个管理员只通过本项目的初始化凭证创建。
		e.InstallerFunc = nil
		e.Router.GET("/api/security/setup", func(r *core.RequestEvent) error {
			r.Response.Header().Set("Cache-Control", "no-store")
			pending, active, err := adminsetup.Status(r.App)
			if err != nil {
				return r.InternalServerError("初始化状态不可用", nil)
			}
			return resp.Ok(r, map[string]bool{"pending": pending, "active": active})
		})
		e.Router.POST("/api/security/setup", func(r *core.RequestEvent) error {
			r.Response.Header().Set("Cache-Control", "no-store")
			var input struct{ Token, Username, Password string }
			if r.BindBody(&input) != nil {
				return r.BadRequestError("请检查初始化信息", nil)
			}
			err := adminsetup.Complete(r.App, KeyPath(r.App), input.Token, input.Username, input.Password)
			if errors.Is(err, adminsetup.ErrInvalid) || errors.Is(err, adminsetup.ErrAdmin) {
				return r.BadRequestError(err.Error(), nil)
			}
			if err != nil {
				return r.InternalServerError("创建管理员失败", nil)
			}
			return resp.Ok(r, nil)
		}).Bind(apis.BodyLimit(4096))
		return e.Next()
	})
}
