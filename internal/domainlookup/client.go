package domainlookup

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type cacheEntry struct {
	result Result
	until  time.Time
}
type serverEntry struct {
	host  string
	until time.Time
}

type Client struct {
	http           *http.Client
	whois          func(context.Context, string, string) (string, error)
	mu             sync.Mutex
	bootstrap      map[string][]string
	bootstrapAt    time.Time
	bootstrapRetry time.Time
	servers        map[string]serverEntry
	cache          map[string]cacheEntry
	gate           chan struct{}
}

func NewClient() *Client {
	return &Client{http: newHTTPClient(), whois: queryWHOIS, servers: map[string]serverEntry{}, cache: map[string]cacheEntry{}, gate: make(chan struct{}, 1)}
}

var DefaultClient = NewClient()

// Lookup 使用主域名缓存 12 小时，失败缓存 1 小时；并发请求串行复用缓存。
func (client *Client) Lookup(ctx context.Context, raw string) Result {
	started := time.Now()
	domain, err := RegisteredDomain(raw)
	if err != nil {
		return Result{Status: "failed", Message: err.Error(), QueriedAt: started}
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	select {
	case client.gate <- struct{}{}:
		defer func() { <-client.gate }()
	case <-ctx.Done():
		return Result{Domain: domain, Status: "failed", Message: "查询繁忙或已超时，请稍后重试", QueriedAt: started}
	}
	client.mu.Lock()
	cached, ok := client.cache[domain]
	client.mu.Unlock()
	if ok && time.Now().Before(cached.until) {
		return cached.result
	}
	result := client.lookup(ctx, domain)
	result.QueriedAt = time.Now().UTC()
	ttl := 12 * time.Hour
	if result.RegisteredAt == "" && result.ExpiresAt == "" {
		result.Status, ttl = "failed", time.Hour
		if result.Message == "" {
			result.Message = "未获取到日期：查询服务不可用、请求受限或未公开注册时间及到期时间"
		}
	} else if result.RegisteredAt == "" || result.ExpiresAt == "" {
		result.Status, result.Message = "partial", "查询源仅提供部分日期，未返回的字段保留原值"
	} else {
		result.Status = "success"
	}
	if result.RegisteredAt != "" && result.ExpiresAt != "" && result.ExpiresAt < result.RegisteredAt {
		result.RegisteredAt, result.ExpiresAt, result.Status, result.Message, ttl = "", "", "failed", "查询源返回的日期先后顺序异常，已保留原值", time.Hour
	}
	client.mu.Lock()
	for key, item := range client.cache {
		if time.Now().After(item.until) {
			delete(client.cache, key)
		}
	}
	if len(client.cache) >= 1024 {
		for key := range client.cache {
			delete(client.cache, key)
			break
		}
	}
	client.cache[domain] = cacheEntry{result, time.Now().Add(ttl)}
	client.mu.Unlock()
	return result
}

// RequestRefresh 允许手动重新查询，同一主域名一分钟内的重复点击复用结果。
func (client *Client) RequestRefresh(raw string) {
	domain, err := RegisteredDomain(raw)
	if err != nil {
		return
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	if entry, ok := client.cache[domain]; ok && time.Since(entry.result.QueriedAt) >= time.Minute {
		delete(client.cache, domain)
	}
}

func (client *Client) loadBootstrap(ctx context.Context) map[string][]string {
	if time.Since(client.bootstrapAt) < 24*time.Hour || time.Now().Before(client.bootstrapRetry) {
		return client.bootstrap
	}
	client.bootstrapRetry = time.Now().Add(time.Hour)
	body, _, err := client.get(ctx, "https://data.iana.org/rdap/dns.json")
	if err != nil {
		return client.bootstrap
	}
	var data struct {
		Services [][][]string `json:"services"`
	}
	if json.Unmarshal(body, &data) != nil {
		return client.bootstrap
	}
	services := map[string][]string{}
	for _, service := range data.Services {
		if len(service) != 2 {
			continue
		}
		for _, suffix := range service[0] {
			services[suffix] = append([]string(nil), service[1]...)
		}
	}
	if len(services) > 0 {
		client.bootstrap, client.bootstrapAt = services, time.Now()
	}
	return client.bootstrap
}

func merge(result *Result, extra Result) {
	if result.RegisteredAt == "" && extra.RegisteredAt != "" {
		result.RegisteredAt, result.RegisteredSource = extra.RegisteredAt, extra.RegisteredSource
	}
	if extra.ExpiresAt != "" && (result.ExpiresAt == "" || extra.ExpiryKind == "registrar" && result.ExpiryKind != "registrar") {
		result.ExpiresAt, result.ExpiresSource, result.ExpiryKind = extra.ExpiresAt, extra.ExpiresSource, extra.ExpiryKind
	}
	if extra.Registrar != "" {
		result.Registrar = extra.Registrar
	}
	if extra.RegisteredAt != "" || extra.ExpiresAt != "" {
		if result.Source == "" {
			result.Source = extra.Source
		} else if !strings.Contains(result.Source, extra.Source) {
			result.Source += " + " + extra.Source
		}
	}
}

func (client *Client) lookup(ctx context.Context, domain string) Result {
	result := Result{Domain: domain}
	parts := strings.Split(domain, ".")
	tld := parts[len(parts)-1]
	endpoints := append([]string(nil), client.loadBootstrap(ctx)[tld]...)
	sort.SliceStable(endpoints, func(i, j int) bool {
		return strings.HasPrefix(endpoints[i], "https:") && !strings.HasPrefix(endpoints[j], "https:")
	})
	for index, endpoint := range endpoints {
		if index >= 2 || ctx.Err() != nil {
			break
		}
		body, source, err := client.get(ctx, strings.TrimRight(endpoint, "/")+"/domain/"+url.PathEscape(domain))
		if err != nil {
			continue
		}
		parsed, response, err := parseRDAP(body, domain, source)
		if err != nil {
			continue
		}
		merge(&result, parsed)
		// 注册商转介仅跟随一层，公共连接和响应域名均再次校验。
		for _, link := range response.Links {
			if link.Rel != "related" || !strings.HasPrefix(link.Type, "application/rdap+json") {
				continue
			}
			u, err := url.Parse(link.Href)
			if err != nil || !strings.HasSuffix(strings.ToLower(strings.TrimSuffix(u.Path, "/")), "/domain/"+domain) {
				continue
			}
			body, source, err := client.get(ctx, link.Href)
			if err == nil {
				if referred, _, err := parseRDAP(body, domain, source); err == nil {
					merge(&result, referred)
				}
			}
			break
		}
		if result.RegisteredAt != "" && result.ExpiresAt != "" {
			return result
		}
	}
	if ctx.Err() != nil {
		return result
	}
	server := client.servers[tld]
	if time.Now().After(server.until) {
		body, _, err := client.get(ctx, "https://www.iana.org/domains/root/db/"+tld+".html")
		if err == nil {
			server = serverEntry{whoisServerFromHTML(body), time.Now().Add(24 * time.Hour)}
			client.servers[tld] = server
		} else {
			result.Message = "无法读取 IANA 的 WHOIS 服务目录，请检查出站 HTTPS 网络后重试"
		}
	}
	if server.host == "" {
		return result
	}
	if result.Source == "" {
		result.Source = "WHOIS"
	}
	body, err := client.whois(ctx, server.host, domain)
	if err != nil {
		result.Message = "WHOIS 服务查询失败，请检查出站 TCP 43 网络或稍后重试"
		return result
	}
	parsed, referral := parseWHOIS(body, domain, "whois://"+server.host)
	if parsed.ExpiryKind == "whois" {
		parsed.ExpiryKind = "registry"
	}
	merge(&result, parsed)
	if referral != "" && referral != server.host && ctx.Err() == nil {
		if body, err := client.whois(ctx, referral, domain); err == nil {
			parsed, _ := parseWHOIS(body, domain, "whois://"+referral)
			// 转介服务器属于注册商，其到期字段优先于注册局日期。
			if parsed.ExpiresAt != "" {
				parsed.ExpiryKind = "registrar"
			}
			merge(&result, parsed)
		}
	}
	return result
}
