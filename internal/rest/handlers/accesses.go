package handlers

import (
	"github.com/certimate-go/certimate/internal/accesscheck"
	"github.com/certimate-go/certimate/internal/assets"
	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/certimate-go/certimate/internal/security"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
)

func NewAccessesHandler(group *router.RouterGroup[*core.RequestEvent]) {
	group.GET("/accesses/test-capabilities", func(e *core.RequestEvent) error { return resp.Ok(e, accesscheck.Supported) })
	group.POST("/accesses/{id}/test", func(e *core.RequestEvent) error {
		record, err := e.App.FindRecordById("access", e.Request.PathValue("id"))
		if err != nil || !record.GetDateTime("deleted").IsZero() {
			return e.NotFoundError("授权不存在或已删除", nil)
		}
		config, err := security.Config(e.App, record)
		if err != nil {
			return e.InternalServerError("授权解密失败", nil)
		}
		if record.GetString("provider") == "ssh" {
			config, err = assets.ResolveSSHServer(e.App, config)
			if err != nil {
				return e.BadRequestError(err.Error(), nil)
			}
		}
		message, err := accesscheck.New().Check(e.Request.Context(), record.GetString("provider"), config)
		if err != nil {
			return e.BadRequestError(err.Error(), nil)
		}
		return resp.Ok(e, map[string]any{"message": message})
	})
}
