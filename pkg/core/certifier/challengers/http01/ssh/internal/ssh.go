package internal

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/go-acme/lego/v5/challenge"
	"github.com/go-acme/lego/v5/challenge/http01"
	"github.com/go-acme/lego/v5/log"

	"github.com/certimate-go/certimate/internal/tools/ssh"
	xfilepath "github.com/certimate-go/certimate/pkg/utils/filepath"
	xssh "github.com/certimate-go/certimate/pkg/utils/ssh"
)

var _ challenge.Provider = (*HTTPProvider)(nil)

type Config struct {
	ssh.Config

	UseSCP      bool
	WebRootPath string
}

func NewDefaultConfig() *Config {
	defaultCfg := ssh.NewDefaultConfig()

	return &Config{
		Config: *defaultCfg,
		UseSCP: false,
	}
}

type HTTPProvider struct {
	config *Config
}

func NewHTTPProviderConfig(config *Config) (*HTTPProvider, error) {
	if config == nil {
		return nil, fmt.Errorf("the configuration of the acme challenge provider is nil")
	}

	if config.WebRootPath == "" {
		return nil, fmt.Errorf("ssh: webroot path must be set")
	}

	// SCP 通过远端 POSIX shell 创建目录和清理验证文件。
	if config.UseSCP && (strings.ContainsAny(config.WebRootPath, "'\r\n\x00\\") || strings.HasPrefix(config.WebRootPath, "-")) {
		return nil, fmt.Errorf("ssh: invalid SCP webroot path")
	}

	return &HTTPProvider{
		config: config,
	}, nil
}

func (p *HTTPProvider) Present(ctx context.Context, domain, token, keyAuth string) error {
	client, err := p.connect(ctx, token)
	if err != nil {
		return fmt.Errorf("ssh: failed to create SSH client: %w", err)
	}

	log.Info("ssh: ssh connected")
	defer func() {
		client.Close()
		log.Info("ssh: ssh closed")
	}()

	challengePath := xfilepath.Join(p.config.WebRootPath, http01.ChallengePath(token))
	if p.config.UseSCP {
		if _, _, err := xssh.RunCommand(client.RawClient(), "mkdir -p -- '"+xfilepath.Dir(challengePath)+"'"); err != nil {
			return fmt.Errorf("ssh: failed to prepare challenge directory: %w", err)
		}
	}
	if err := xssh.WriteRemoteString(client.RawClient(), challengePath, keyAuth, p.config.UseSCP); err != nil {
		return fmt.Errorf("ssh: failed to write file for HTTP challenge: %w", err)
	}

	log.Info("ssh: authz file uploaded", slog.String("path", challengePath))

	return nil
}

func (p *HTTPProvider) CleanUp(ctx context.Context, domain, token, keyAuth string) error {
	client, err := p.connect(ctx, token)
	if err != nil {
		return fmt.Errorf("ssh: failed to create SSH client: %w", err)
	}

	log.Info("ssh: ssh connected")
	defer func() {
		client.Close()
		log.Info("ssh: ssh closed")
	}()

	// 删除质询文件
	challengePath := xfilepath.Join(p.config.WebRootPath, http01.ChallengePath(token))
	if err := xssh.RemoveRemote(client.RawClient(), challengePath, p.config.UseSCP); err != nil {
		return fmt.Errorf("ssh: failed to remove file after HTTP challenge: %w", err)
	}

	log.Info("ssh: authz file removed", slog.String("path", challengePath))

	return nil
}

func (p *HTTPProvider) connect(ctx context.Context, token string) (*ssh.Client, error) {
	if token == "" || strings.ContainsAny(token, "/\\'\r\n\x00") || token == "." || token == ".." {
		return nil, fmt.Errorf("ssh: invalid challenge token")
	}
	return ssh.NewClientContext(ctx, &p.config.Config)
}
