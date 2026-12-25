package security

import (
	"net/http"

	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

func bindSetup(pb core.App) {
	pb.OnServe().BindFunc(func(e *core.ServeEvent) error {
		e.InstallerFunc = nil
		e.Router.GET("/api/security/setup", func(r *core.RequestEvent) error {
			r.Response.Header().Set("Cache-Control", "no-store")
			defaultAccount := false
			if records, err := r.App.FindAllRecords(core.CollectionNameSuperusers); err == nil && len(records) == 1 {
				defaultAccount = MustChangePassword(records[0])
			}
			return resp.Ok(r, map[string]bool{
				"pending":        false,
				"active":         false,
				"defaultAccount": defaultAccount,
			})
		})
		e.Router.POST("/api/security/setup", func(r *core.RequestEvent) error {
			r.Response.Header().Set("Cache-Control", "no-store")
			return r.JSON(http.StatusGone, map[string]any{"message": "已取消一次性初始化凭证，请使用默认管理员账号登录后修改密码"})
		}).Bind(apis.BodyLimit(4096))
		return e.Next()
	})
}
