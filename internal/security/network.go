package security

import (
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"

	"github.com/certimate-go/certimate/internal/rest/resp"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/hook"
	"github.com/pocketbase/pocketbase/tools/router"
)

const networkSettingsName = "securityNetwork"
const networkStoreKey = "@opsnoteNetwork"
const clientIPKey = "@opsnoteClientIP"
const rawXFFKey = "@opsnoteOriginalXFF"

type NetworkPolicy struct {
	Enabled        bool     `json:"enabled"`
	AllowedIPs     []string `json:"allowedIPs"`
	TrustedProxies []string `json:"trustedProxies"`
}
type compiledNetwork struct {
	policy           NetworkPolicy
	allowed, proxies []netip.Prefix
}
type networkGuard struct {
	sync.RWMutex
	current *compiledNetwork
}

func parseNetworkList(items []string) ([]string, []netip.Prefix, error) {
	if len(items) > 100 {
		return nil, nil, fmt.Errorf("每类最多配置 100 个 IP 或网段")
	}
	clean := []string{}
	prefixes := []netip.Prefix{}
	seen := map[string]bool{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		var prefix netip.Prefix
		if ip, err := netip.ParseAddr(item); err == nil && ip.Zone() == "" {
			ip = ip.Unmap()
			prefix = netip.PrefixFrom(ip, ip.BitLen())
		} else {
			p, err := netip.ParsePrefix(item)
			if err != nil || p.Addr().Zone() != "" {
				return nil, nil, fmt.Errorf("IP 或 CIDR 网段格式不正确：%s", item)
			}
			if p.Addr().Is4In6() {
				if p.Bits() < 96 {
					return nil, nil, fmt.Errorf("IPv4 映射网段不正确")
				}
				p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
			}
			if p.Bits() == 0 {
				return nil, nil, fmt.Errorf("不能用 /0 放行全部地址，请填写明确的 IP 或网段")
			}
			prefix = p.Masked()
		}
		normalized := prefix.String()
		if prefix.Bits() == prefix.Addr().BitLen() {
			normalized = prefix.Addr().String()
		}
		if !seen[normalized] {
			seen[normalized] = true
			clean = append(clean, normalized)
			prefixes = append(prefixes, prefix)
		}
	}
	return clean, prefixes, nil
}
func compileNetwork(policy NetworkPolicy) (*compiledNetwork, error) {
	c := &compiledNetwork{}
	var err error
	c.policy.Enabled = policy.Enabled
	c.policy.AllowedIPs, c.allowed, err = parseNetworkList(policy.AllowedIPs)
	if err != nil {
		return nil, err
	}
	c.policy.TrustedProxies, c.proxies, err = parseNetworkList(policy.TrustedProxies)
	if err != nil {
		return nil, err
	}
	if policy.Enabled && len(c.allowed) == 0 {
		return nil, fmt.Errorf("启用访问限制时至少填写一个允许的 IP 或网段")
	}
	return c, nil
}
func includesIP(prefixes []netip.Prefix, ip netip.Addr) bool {
	for _, p := range prefixes {
		if p.Contains(ip.Unmap()) {
			return true
		}
	}
	return false
}
func resolveClientIP(peer, xff string, c *compiledNetwork) (netip.Addr, error) {
	ip, err := netip.ParseAddr(peer)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("无法识别连接来源 IP")
	}
	ip = ip.Unmap()
	if !includesIP(c.proxies, ip) {
		return ip, nil
	}
	if len(xff) > 4096 || strings.TrimSpace(xff) == "" {
		return netip.Addr{}, fmt.Errorf("可信代理必须提供 X-Forwarded-For 客户端地址")
	}
	parts := strings.Split(xff, ",")
	if len(parts) > 16 {
		return netip.Addr{}, fmt.Errorf("代理链过长")
	}
	chain := make([]netip.Addr, len(parts))
	for i, p := range parts {
		v, e := netip.ParseAddr(strings.TrimSpace(p))
		if e != nil || v.Zone() != "" {
			return netip.Addr{}, fmt.Errorf("代理客户端地址格式错误")
		}
		chain[i] = v.Unmap()
	}
	for i := len(chain) - 1; i >= 0 && includesIP(c.proxies, ip); i-- {
		ip = chain[i]
	}
	return ip, nil
}
func verifiedClientIP(e *core.RequestEvent) string {
	if ip, ok := e.Get(clientIPKey).(string); ok {
		return ip
	}
	return e.RemoteIP()
}
func (g *networkGuard) snapshot() *compiledNetwork { g.RLock(); defer g.RUnlock(); return g.current }

func bindNetwork(pb core.App) {
	g := &networkGuard{}
	pb.OnServe().BindFunc(func(e *core.ServeEvent) error {
		var policy NetworkPolicy
		r, err := e.App.FindFirstRecordByData("settings", "name", networkSettingsName)
		if err == nil {
			if err = DecodeJSON(e.App, r, "content", &policy); err != nil {
				return err
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		g.current, err = compileNetwork(policy)
		if err != nil {
			return err
		}
		e.App.Store().Set(networkStoreKey, g)
		e.Router.Bind(&hook.Handler[*core.RequestEvent]{Id: "opsnoteNetworkAccess", Priority: -2000, Func: func(r *core.RequestEvent) error {
			c := g.snapshot()
			peer := r.RemoteIP()
			raw := strings.Join(r.Request.Header.Values("X-Forwarded-For"), ",")
			r.Set(rawXFFKey, raw)
			for _, h := range append([]string{"X-Forwarded-For", "X-Real-IP", "Forwarded", "CF-Connecting-IP", "True-Client-IP"}, r.App.Settings().TrustedProxy.Headers...) {
				r.Request.Header.Del(h)
			}
			// 仅保留本机健康检查，业务及登录接口均受白名单约束。
			if ip, err := netip.ParseAddr(peer); err == nil && ip.IsLoopback() && r.Request.URL.Path == "/api/health" {
				r.Set(clientIPKey, ip.Unmap().String())
				r.Request.Header.Set("X-Forwarded-For", ip.Unmap().String())
				return r.Next()
			}
			ip, err := resolveClientIP(peer, raw, c)
			if err != nil {
				return r.ForbiddenError("无法验证客户端来源，请检查可信代理设置", nil)
			}
			r.Set(clientIPKey, ip.String())
			r.Request.Header.Set("X-Forwarded-For", ip.String())
			if c.policy.Enabled && !includesIP(c.allowed, ip) {
				return r.ForbiddenError("当前 IP 不允许访问", nil)
			}
			return r.Next()
		}})
		return e.Next()
	})
}
func networkFor(pb core.App) (*networkGuard, error) {
	g, ok := pb.Store().Get(networkStoreKey).(*networkGuard)
	if !ok {
		return nil, fmt.Errorf("网络安全设置未初始化")
	}
	return g, nil
}
func bindNetworkRoutes(group *router.RouterGroup[*core.RequestEvent]) {
	group.GET("/network", func(e *core.RequestEvent) error {
		g, err := networkFor(e.App)
		if err != nil {
			return err
		}
		return resp.Ok(e, map[string]any{"policy": g.snapshot().policy, "currentIP": verifiedClientIP(e), "peerIP": e.RemoteIP()})
	})
	group.POST("/network", func(e *core.RequestEvent) error {
		var policy NetworkPolicy
		if err := e.BindBody(&policy); err != nil {
			return e.BadRequestError("配置格式不正确", nil)
		}
		c, err := compileNetwork(policy)
		if err != nil {
			return e.BadRequestError(err.Error(), nil)
		}
		raw, _ := e.Get(rawXFFKey).(string)
		ip, err := resolveClientIP(e.RemoteIP(), raw, c)
		if err != nil {
			return e.BadRequestError(err.Error(), nil)
		}
		if c.policy.Enabled && !includesIP(c.allowed, ip) {
			return e.BadRequestError("配置未允许当前客户端 IP，已拒绝保存以避免锁定管理入口", nil)
		}
		g, err := networkFor(e.App)
		if err != nil {
			return err
		}
		g.Lock()
		defer g.Unlock()
		r, err := e.App.FindFirstRecordByData("settings", "name", networkSettingsName)
		if errors.Is(err, sql.ErrNoRows) {
			collection, e2 := e.App.FindCollectionByNameOrId("settings")
			if e2 != nil {
				return e2
			}
			r = core.NewRecord(collection)
			r.Set("name", networkSettingsName)
		} else if err != nil {
			return err
		}
		r.Set("content", c.policy)
		if err = e.App.Save(r); err != nil {
			return e.InternalServerError("网络安全设置保存失败", nil)
		}
		g.current = c
		return resp.Ok(e, map[string]any{"policy": c.policy, "currentIP": ip.String(), "peerIP": e.RemoteIP()})
	}).Bind(apis.BodyLimit(16384))
}
