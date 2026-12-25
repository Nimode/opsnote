package assets

import (
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/pocketbase/pocketbase/core"

	"github.com/certimate-go/certimate/internal/app"
	"github.com/certimate-go/certimate/internal/domainlookup"
)

const (
	// 服务器记录集合。
	CollectionNameServers = "servers"
	// 网址记录集合。
	CollectionNameWebsites = "websites"
	// 网址记录中的密码字段。
	FieldLoginPassword = "loginPassword"
)

// 域名格式：允许多级域名，标签内允许连字符但不能以连字符开头或结尾。
var domainPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)+$`)

// Setup 注册网址记录的校验与密码加解密钩子。
// 应在 app 启动（Bootstrap）之前调用。
func Setup() {
	pb := app.GetApp()
	pb.OnRecordCreate(CollectionNameDomains).BindFunc(validateDomainHook)
	pb.OnRecordUpdate(CollectionNameDomains).BindFunc(validateDomainHook)
	pb.OnRecordCreateRequest(CollectionNameDomains).BindFunc(registrationRequestHook(domainlookup.DefaultClient))
	pb.OnRecordUpdateRequest(CollectionNameDomains).BindFunc(registrationRequestHook(domainlookup.DefaultClient))
	pb.OnRecordCreateRequest("access").BindFunc(sshAssetRequestHook)
	pb.OnRecordUpdateRequest("access").BindFunc(sshAssetRequestHook)

	pb.OnRecordCreateRequest(CollectionNameWebsites).BindFunc(validateWebsiteHook)
	pb.OnRecordUpdateRequest(CollectionNameWebsites).BindFunc(validateWebsiteHook)

	pb.OnRecordCreateRequest(CollectionNameWebsites).BindFunc(encryptPasswordHook)
	pb.OnRecordUpdateRequest(CollectionNameWebsites).BindFunc(encryptPasswordHook)

	pb.OnRecordEnrich(CollectionNameWebsites).BindFunc(maskPasswordHook)
	registerAssetReferenceGuards(pb)
}

// validateWebsiteHook 对 API 传入的数据做兜底校验。
// 前端已有同样的校验，但 API 可被直接调用，因此后端必须再校验一次。
//
// 域名从 url 解析，不再单独存储。
func validateWebsiteHook(e *core.RecordRequestEvent) error {
	rawURL := strings.TrimSpace(e.Record.GetString("url"))
	if rawURL == "" {
		return e.BadRequestError("网址不能为空", nil)
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return e.BadRequestError("网址必须以 http:// 或 https:// 开头", nil)
	}

	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Hostname() == "" {
		return e.BadRequestError("网址格式不正确", nil)
	}

	host := parsed.Hostname()
	if net.ParseIP(host) == nil && !domainPattern.MatchString(host) {
		return e.BadRequestError("网址中的域名格式不正确", nil)
	}

	// 端口留空时从 url 自动补齐，避免与 url 不一致
	if e.Record.GetInt("port") == 0 {
		if p := parsed.Port(); p != "" {
			if n, convErr := strconv.Atoi(p); convErr == nil {
				e.Record.Set("port", n)
			}
		}
	}

	return e.Next()
}

// encryptPasswordHook 在记录保存前把明文密码加密。
// 必须在 e.Next() 之前修改 record，否则写库的是明文。
func encryptPasswordHook(e *core.RecordRequestEvent) error {
	requestInfo, err := e.RequestInfo()
	if err != nil {
		return err
	}
	_, supplied := requestInfo.Body[FieldLoginPassword]
	_, generated := requestInfo.Body[FieldLoginPassword+":autogenerate"]
	// 未提交密码及其生成修饰符时，record 中仍是原密文，应直接保留。
	if !supplied && !generated {
		return e.Next()
	}

	cryptor, err := GetCryptor(e.App)
	if err != nil {
		return err
	}

	password := e.Record.GetString(FieldLoginPassword)

	switch {
	case password == PasswordClearMarker:
		// 显式清空密码（前端勾选「清除已保存的密码」时提交该标记）
		e.Record.Set(FieldLoginPassword, "")
	case password == "" || password == PasswordMask:
		// 更新场景下留空表示「不修改密码」，从原记录恢复密文，
		// 避免用户每次编辑其他字段都被清空密码。
		//
		// 同时把掩码值也视为「不修改」：客户端若把 GET 返回的 record
		// 原样 PATCH 回来，密码字段是 __encrypted__，不能当成新密码。
		if original := e.Record.Original(); original != nil {
			if old := original.GetString(FieldLoginPassword); old != "" {
				e.Record.Set(FieldLoginPassword, old)
			}
		}
	default:
		// 注意：这里必须无条件加密，不能因为值以 "enc:" 开头就跳过，
		// 否则用户密码恰好以 "enc:" 开头时会被当成本地密文而明文入库。
		encrypted, err := EncryptString(cryptor, password)
		if err != nil {
			return err
		}
		e.Record.Set(FieldLoginPassword, encrypted)
	}

	return e.Next()
}

// maskPasswordHook 在记录序列化返回前把密码替换为掩码。
//
// 注意：必须调用 e.Next()。PocketBase 的 Enrich 钩子用同一个 event 对象
// 逐条迭代记录（见 apis.triggerRecordEnrichHooks），不调用 Next 会导致
// 迭代在第一条记录后终止，后续记录不会被掩码，直接泄露密文。
func maskPasswordHook(e *core.RecordEnrichEvent) error {
	if e.Record.GetString(FieldLoginPassword) != "" {
		e.Record.Set(FieldLoginPassword, PasswordMask)
	}
	return e.Next()
}
