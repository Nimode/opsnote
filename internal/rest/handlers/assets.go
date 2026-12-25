package handlers

import (
	"errors"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"

	"github.com/certimate-go/certimate/internal/assets"
	"github.com/certimate-go/certimate/internal/domainlookup"
	"github.com/certimate-go/certimate/internal/rest/resp"
)

type AssetsHandler struct{}

func NewAssetsHandler(router *router.RouterGroup[*core.RequestEvent]) {
	handler := &AssetsHandler{}

	group := router.Group("/assets")
	group.GET("/websites/{websiteId}/reveal", handler.revealWebsitePassword)
	group.GET("/server-groups", handler.serverGroups)
	group.GET("/domain-certificates", handler.domainCertificates)
	group.GET("/certificates/{certificateId}/resolve", handler.resolveCertificateReference)
	group.POST("/domains/{domainId}/refresh-registration", handler.refreshDomainRegistration)
	group.POST("/workflow-inputs", handler.prepareWorkflowInputs)
	group.POST("/certificates/import", handler.importCertificate)
}

func (handler *AssetsHandler) resolveCertificateReference(e *core.RequestEvent) error {
	record, err := assets.CertificateReference(e.App, e.Request.PathValue("certificateId"))
	if errors.Is(err, assets.ErrCertificateReferenceMissing) {
		return e.NotFoundError(err.Error(), nil)
	}
	if err != nil {
		return e.InternalServerError("无法读取引用的 SSL 证书", err)
	}
	return resp.Ok(e, map[string]any{
		"id":               record.Id,
		"subjectName":      record.GetString("subjectName"),
		"subjectAltNames":  record.GetString("subjectAltNames"),
		"validityNotAfter": record.GetDateTime("validityNotAfter"),
	})
}

func (handler *AssetsHandler) prepareWorkflowInputs(e *core.RequestEvent) error {
	var request struct {
		NodeType string         `json:"nodeType"`
		Config   map[string]any `json:"config"`
	}
	if err := e.BindBody(&request); err != nil {
		return e.BadRequestError("节点配置格式不正确", nil)
	}
	config, err := assets.PrepareWorkflowInputs(e.Request.Context(), e.App, request.NodeType, request.Config)
	if err != nil {
		return e.BadRequestError(err.Error(), nil)
	}
	return resp.Ok(e, config)
}

func (handler *AssetsHandler) importCertificate(e *core.RequestEvent) error {
	var request struct {
		Certificate string `json:"certificate"`
		PrivateKey  string `json:"privateKey"`
		ID          string `json:"id"`
	}
	if err := e.BindBody(&request); err != nil {
		return e.BadRequestError("证书内容格式不正确", nil)
	}
	var record *core.Record
	err := e.App.RunInTransaction(func(tx core.App) error {
		var err error
		record, err = assets.ImportCertificate(tx, request.Certificate, request.PrivateKey, request.ID)
		return err
	})
	if err != nil {
		return e.BadRequestError(err.Error(), nil)
	}
	result := map[string]any{}
	for _, field := range []string{"id", "source", "subjectName", "subjectAltNames", "issuerOrg", "validityNotBefore", "validityNotAfter", "created", "updated"} {
		result[field] = record.Get(field)
	}
	return resp.Ok(e, result)
}

func (handler *AssetsHandler) refreshDomainRegistration(e *core.RequestEvent) error {
	id := e.Request.PathValue("domainId")
	record, err := e.App.FindRecordById(assets.CollectionNameDomains, id)
	if err != nil {
		return e.NotFoundError("域名不存在", err)
	}
	if !record.GetBool("autoLookup") {
		return e.BadRequestError("请先在编辑域名中启用自动获取", nil)
	}
	domainlookup.DefaultClient.RequestRefresh(record.GetString("domain"))
	record, err = assets.RefreshDomainRegistration(e.Request.Context(), e.App, id, domainlookup.DefaultClient)
	if err != nil {
		return e.InternalServerError("无法同步域名注册信息", err)
	}
	return resp.Ok(e, record)
}

func (handler *AssetsHandler) domainCertificates(e *core.RequestEvent) error {
	ids := strings.Split(e.Request.URL.Query().Get("ids"), ",")
	if len(ids) > 50 {
		return e.BadRequestError("每次最多查询 50 条域名记录", nil)
	}
	conditions := make([]dbx.Expression, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			conditions = append(conditions, dbx.HashExp{"id": id})
		}
	}
	if len(conditions) == 0 {
		return resp.Ok(e, map[string]any{})
	}
	records, err := e.App.FindAllRecords(assets.CollectionNameDomains, dbx.Or(conditions...))
	if err != nil {
		return e.InternalServerError("无法读取域名", err)
	}
	certificates, err := assets.DomainCertificates(e.App, records, time.Now())
	if err != nil {
		return e.InternalServerError("无法读取 SSL 证书", err)
	}
	return resp.Ok(e, certificates)
}

// revealWebsitePassword 返回单条网址记录的解密后密码。
// 这是唯一能拿到明文密码的入口，调用方需已通过超级用户鉴权。
func (handler *AssetsHandler) revealWebsitePassword(e *core.RequestEvent) error {
	e.Response.Header().Set("Cache-Control", "no-store")
	e.Response.Header().Set("Pragma", "no-cache")
	websiteId := e.Request.PathValue("websiteId")

	record, err := e.App.FindRecordById(assets.CollectionNameWebsites, websiteId)
	if err != nil {
		// 不把底层 SQL 错误原文返回给客户端
		return e.NotFoundError("记录不存在", err)
	}

	cryptor, err := assets.GetCryptor(e.App)
	if err != nil {
		return resp.Err(e, err)
	}

	password, err := assets.DecryptString(cryptor, record.GetString(assets.FieldLoginPassword))
	if err != nil {
		return resp.Err(e, err)
	}

	return resp.Ok(e, map[string]any{
		"password": password,
	})
}

func (handler *AssetsHandler) serverGroups(e *core.RequestEvent) error {
	rows := []struct {
		Name string `db:"groupName"`
	}{}
	if err := e.App.DB().NewQuery(`SELECT DISTINCT groupName FROM servers WHERE groupName != '' ORDER BY groupName`).All(&rows); err != nil {
		return e.InternalServerError("无法读取服务器分组", err)
	}
	groups := make([]string, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, row.Name)
	}
	return resp.Ok(e, map[string]any{"groups": groups})
}
