package app

const (
	// AppName 用于 User-Agent、PocketBase 应用名等场景，保持 ASCII 以免
	// HTTP 头出现非 ASCII 字符。
	AppName      = "OpsNote"
	AppVersion   = "0.4.36"
	AppUserAgent = AppName + "/" + AppVersion
)
