package accesscheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	openapiutil "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	"github.com/alibabacloud-go/tea/dara"
	"github.com/certimate-go/certimate/internal/domain"
	xssh "github.com/certimate-go/certimate/internal/tools/ssh"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	tchttp "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/http"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
)

var Supported = []string{"ssh", "cloudflare", "aliyun", "tencentcloud"}

func IsSupported(provider string) bool {
	for _, p := range Supported {
		if p == provider {
			return true
		}
	}
	return false
}

type Checker struct{ Transport http.RoundTripper }

func New() *Checker { return &Checker{Transport: http.DefaultTransport} }
func decode(config map[string]any, target any) error {
	b, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, target)
}
func (c *Checker) Check(ctx context.Context, provider string, config map[string]any) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	switch provider {
	case "ssh":
		var input domain.AccessConfigForSSH
		if err := decode(config, &input); err != nil {
			return "", err
		}
		server := func(host string, port int32, method, user, password, key, passphrase, certificate, fingerprint string) xssh.ServerConfig {
			return xssh.ServerConfig{Host: host, Port: int(port), AuthMethod: xssh.AuthMethodType(method), Username: user, Password: password, Key: key, KeyPassphrase: passphrase, KeyCertificate: certificate, HostKeyFingerprint: fingerprint}
		}
		cfg := &xssh.Config{ServerConfig: server(input.Host, input.Port, input.AuthMethod, input.Username, input.Password, input.Key, input.KeyPassphrase, input.KeyCertificate, input.HostKeyFingerprint)}
		if input.Host == "" || input.Username == "" || input.HostKeyFingerprint == "" {
			return "", fmt.Errorf("请先填写服务器地址、用户名和 SSH 主机指纹")
		}
		for _, jump := range input.JumpServers {
			cfg.JumpServers = append(cfg.JumpServers, server(jump.Host, jump.Port, jump.AuthMethod, jump.Username, jump.Password, jump.Key, jump.KeyPassphrase, jump.KeyCertificate, jump.HostKeyFingerprint))
		}
		client, err := xssh.NewClientContext(ctx, cfg)
		if err != nil {
			return "", fmt.Errorf("SSH 握手或认证失败，请核对地址、端口、主机指纹和登录凭据")
		}
		defer client.Close()
		return "SSH 握手、主机指纹及登录认证通过，未执行命令或写入文件", nil
	case "cloudflare":
		var input domain.AccessConfigForCloudflare
		if err := decode(config, &input); err != nil {
			return "", err
		}
		if input.ApiToken == "" {
			return "", fmt.Errorf("请先填写 Cloudflare API Token")
		}
		for _, token := range []string{input.ApiToken, input.ApiTokenForZone} {
			if token != "" {
				if err := c.cloudflare(ctx, token); err != nil {
					return "", err
				}
			}
		}
		return "Cloudflare 令牌有效且处于 active 状态，未修改 DNS 记录", nil
	case "aliyun":
		var input domain.AccessConfigForAliyun
		if err := decode(config, &input); err != nil {
			return "", err
		}
		if input.AccessKeyId == "" || input.AccessKeySecret == "" {
			return "", fmt.Errorf("请先填写阿里云 AccessKey ID 和 Secret")
		}
		client, err := openapi.NewClient(&openapiutil.Config{AccessKeyId: dara.String(input.AccessKeyId), AccessKeySecret: dara.String(input.AccessKeySecret), Endpoint: dara.String("alidns.aliyuncs.com"), Protocol: dara.String("HTTPS"), ConnectTimeout: dara.Int(5000), ReadTimeout: dara.Int(15000)})
		if err != nil {
			return "", fmt.Errorf("阿里云客户端初始化失败")
		}
		_, err = client.CallApiWithCtx(ctx, &openapiutil.Params{Action: dara.String("DescribeDomains"), Version: dara.String("2015-01-09"), Protocol: dara.String("HTTPS"), Pathname: dara.String("/"), Method: dara.String("POST"), AuthType: dara.String("AK"), Style: dara.String("RPC"), ReqBodyType: dara.String("formData"), BodyType: dara.String("json")}, &openapiutil.OpenApiRequest{Query: map[string]*string{"PageSize": dara.String("1")}}, &dara.RuntimeOptions{Autoretry: dara.Bool(false)})
		if err != nil {
			return "", fmt.Errorf("阿里云域名列表读取失败，请核对密钥及 alidns:DescribeDomains 权限")
		}
		return "阿里云认证及域名列表读取通过，未修改 DNS 记录", nil
	case "tencentcloud":
		var input domain.AccessConfigForTencentCloud
		if err := decode(config, &input); err != nil {
			return "", err
		}
		if input.SecretId == "" || input.SecretKey == "" {
			return "", fmt.Errorf("请先填写腾讯云 SecretId 和 SecretKey")
		}
		cp := profile.NewClientProfile()
		cp.HttpProfile.Endpoint = "dnspod.tencentcloudapi.com"
		cp.HttpProfile.ReqTimeout = 20
		client := new(common.Client)
		client.Init("").WithCredential(common.NewCredential(input.SecretId, input.SecretKey)).WithProfile(cp).WithHttpTransport(c.Transport)
		request := tchttp.NewCommonRequest("dnspod", "2021-03-23", "DescribeDomainList")
		request.SetContext(ctx)
		if err := request.SetActionParameters(map[string]any{"Limit": 1}); err != nil {
			return "", err
		}
		if err := client.Send(request, tchttp.NewCommonResponse()); err != nil {
			return "", fmt.Errorf("腾讯云域名列表读取失败，请核对密钥及 dnspod:DescribeDomainList 权限")
		}
		return "腾讯云认证及域名列表读取通过，未修改 DNS 记录", nil
	default:
		return "", fmt.Errorf("该提供商尚未提供独立连接测试，请通过实际工作流验证；当前支持 SSH、Cloudflare、阿里云、腾讯云")
	}
}
func (c *Checker) cloudflare(ctx context.Context, token string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.cloudflare.com/client/v4/user/tokens/verify", nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Transport: c.Transport, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("Cloudflare 连接失败，请检查网络和 TLS 信任")
	}
	defer response.Body.Close()
	var out struct {
		Success bool `json:"success"`
		Result  struct {
			Status string `json:"status"`
		} `json:"result"`
	}
	if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&out) != nil || !out.Success || !strings.EqualFold(out.Result.Status, "active") {
		return fmt.Errorf("Cloudflare 令牌无效、未激活或已过期")
	}
	return nil
}
