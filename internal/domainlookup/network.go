package domainlookup

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const maxResponseBytes = 2 * 1024 * 1024

func publicIP(ip net.IP) bool {
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsUnspecified()
}

// 固定连接到已检查的公网地址，避免响应中的转介地址访问本机或内网。
func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("查询服务没有可用地址")
	}
	for _, ip := range ips {
		if !publicIP(ip.IP) {
			return nil, fmt.Errorf("查询服务必须使用公网地址")
		}
	}
	sort.SliceStable(ips, func(i, j int) bool { return ips[i].IP.To4() != nil && ips[j].IP.To4() == nil })
	dialer := net.Dialer{Timeout: 3 * time.Second}
	for _, ip := range ips {
		connection, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if dialErr == nil {
			return connection, nil
		}
		err = dialErr
	}
	return nil, err
}

func validateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("查询地址格式不正确")
	}
	if port := u.Port(); port != "" && port != "443" && port != "80" {
		return fmt.Errorf("查询地址端口不受支持")
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && !publicIP(ip) {
		return fmt.Errorf("查询地址必须是公网地址")
	}
	return nil
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   9 * time.Second,
		Transport: &http.Transport{DialContext: publicDial, MaxIdleConns: 10, MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 6 * time.Second, ResponseHeaderTimeout: 8 * time.Second},
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("查询服务重定向次数过多")
			}
			return validateURL(request.URL.String())
		},
	}
}

func (client *Client) get(ctx context.Context, address string) ([]byte, string, error) {
	if err := validateURL(address); err != nil {
		return nil, "", err
	}
	request, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, "", err
	}
	request.Header.Set("Accept", "application/rdap+json, application/json, text/html;q=0.5")
	request.Header.Set("User-Agent", "OpsNote-DomainLookup/1.0")
	response, err := client.http.Do(request)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("查询服务返回 HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err == nil && len(body) > maxResponseBytes {
		err = fmt.Errorf("查询响应过大")
	}
	return body, response.Request.URL.String(), err
}

func queryWHOIS(ctx context.Context, host, domain string) (string, error) {
	if _, err := url.Parse("whois://" + host); err != nil || strings.ContainsAny(host, "/:@ \r\n") || !strings.Contains(host, ".") {
		return "", fmt.Errorf("WHOIS 服务地址无效")
	}
	connection, err := publicDial(ctx, "tcp", net.JoinHostPort(host, "43"))
	if err != nil {
		return "", err
	}
	defer connection.Close()
	deadline := time.Now().Add(8 * time.Second)
	if end, ok := ctx.Deadline(); ok && end.Before(deadline) {
		deadline = end
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return "", err
	}
	stop := context.AfterFunc(ctx, func() { connection.Close() })
	defer stop()
	if _, err := fmt.Fprintf(connection, "%s\r\n", domain); err != nil {
		return "", err
	}
	body, err := io.ReadAll(io.LimitReader(connection, maxResponseBytes+1))
	if err == nil && len(body) > maxResponseBytes {
		err = fmt.Errorf("WHOIS 响应过大")
	}
	return string(body), err
}

func whoisServerFromHTML(body []byte) string {
	var text strings.Builder
	tokens := html.NewTokenizer(strings.NewReader(string(body)))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind == html.TextToken {
			text.Write(tokens.Text())
			text.WriteByte(' ')
		}
	}
	if matches := whoisHostPattern.FindStringSubmatch(strings.Join(strings.Fields(text.String()), " ")); len(matches) == 2 {
		return strings.ToLower(matches[1])
	}
	return ""
}
