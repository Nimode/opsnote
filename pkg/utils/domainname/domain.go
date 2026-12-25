package domainname

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/idna"
)

var labelPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

// Normalize 接受域名或 HTTP(S) 网址，返回用于登记和证书匹配的 ASCII 域名。
func Normalize(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	if strings.Contains(host, "://") {
		u, err := url.Parse(host)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
			return "", fmt.Errorf("请输入域名或 HTTP(S) 网址")
		}
		host = u.Hostname()
	}
	host, err := idna.Lookup.ToASCII(strings.TrimSuffix(strings.ToLower(host), "."))
	if err != nil || len(host) > 253 || net.ParseIP(host) != nil {
		return "", fmt.Errorf("域名格式不正确")
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return "", fmt.Errorf("请输入完整域名，例如 example.com")
	}
	for _, label := range labels {
		if len(label) > 63 || !labelPattern.MatchString(label) {
			return "", fmt.Errorf("域名格式不正确")
		}
	}
	return host, nil
}
