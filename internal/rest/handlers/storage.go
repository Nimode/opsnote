package handlers

import (
	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/certimate-go/certimate/internal/storage"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
)

func NewStorageHandler(group *router.RouterGroup[*core.RequestEvent]) {
	group.GET("/storage", func(e *core.RequestEvent) error {
		info, err := storage.Inspect(e.Request.Context(), e.App)
		if err != nil {
			return e.InternalServerError("无法读取存储信息", err)
		}
		return resp.Ok(e, info)
	})
	group.POST("/storage/location", func(e *core.RequestEvent) error {
		var body struct {
			Path string `json:"path"`
		}
		if err := e.BindBody(&body); err != nil {
			return e.BadRequestError("路径格式不正确", nil)
		}
		p, err := storage.SetLocation(e.Request.Context(), e.App.DataDir(), body.Path)
		if err != nil {
			return e.BadRequestError(err.Error(), nil)
		}
		return resp.Ok(e, p)
	})
}
