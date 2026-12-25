package engine

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func downloadCertificatePart(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return "", fmt.Errorf("证书下载只允许不含用户名密码的 HTTPS 地址")
	}
	allowed := func(host string) bool {
		for _, h := range strings.Split(os.Getenv("OPSNOTE_CERTIFICATE_DOWNLOAD_HOSTS"), ",") {
			if strings.EqualFold(strings.TrimSpace(h), host) {
				return true
			}
		}
		return false
	}
	config := &tls.Config{MinVersion: tls.VersionTLS12}
	if ca := os.Getenv("OPSNOTE_CERTIFICATE_CA_FILE"); ca != "" {
		pool, _ := x509.SystemCertPool()
		if pool == nil {
			pool = x509.NewCertPool()
		}
		b, e := os.ReadFile(ca)
		if e != nil || !pool.AppendCertsFromPEM(b) {
			return "", fmt.Errorf("无法加载证书下载服务的可信 CA")
		}
		config.RootCAs = pool
	}
	transport := &http.Transport{TLSClientConfig: config, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil {
			return nil, e
		}
		ips, e := net.DefaultResolver.LookupIPAddr(ctx, host)
		if e != nil {
			return nil, fmt.Errorf("下载主机解析失败")
		}
		for _, ip := range ips {
			if !allowed(host) && (ip.IP.IsPrivate() || ip.IP.IsLoopback() || ip.IP.IsLinkLocalUnicast() || ip.IP.IsUnspecified() || ip.IP.IsMulticast()) {
				return nil, fmt.Errorf("内网下载主机需要加入允许列表")
			}
		}
		dialer := net.Dialer{Timeout: 10 * time.Second}
		for _, ip := range ips {
			conn, e := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
			if e == nil {
				return conn, nil
			}
		}
		return nil, fmt.Errorf("无法连接证书下载服务")
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || r.URL.Scheme != "https" || !strings.EqualFold(r.URL.Host, u.Host) {
			return fmt.Errorf("证书下载禁止跨主机或降级重定向")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", fmt.Errorf("下载地址格式错误")
	}
	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("证书下载失败，请检查 HTTPS 证书、可信 CA 和允许列表")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("证书下载服务返回 HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 2*1024*1024+1))
	if err != nil || len(b) > 2*1024*1024 {
		return "", fmt.Errorf("证书下载失败或内容超过 2 MB")
	}
	return string(b), nil
}
