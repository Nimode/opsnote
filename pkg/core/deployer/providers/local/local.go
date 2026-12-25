package local

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/certimate-go/certimate/pkg/core"
	xcert "github.com/certimate-go/certimate/pkg/utils/cert"
	xcertpfx "github.com/certimate-go/certimate/pkg/utils/cert/pfx"
)

type (
	Provider     = core.Deployer
	DeployResult = core.DeployerDeployResult
)

type DeployerConfig struct {
	// Shell 执行环境。
	// 零值时根据操作系统决定。
	ShellEnv string `json:"shellEnv,omitempty"`
	// 前置命令。
	PreCommand string `json:"preCommand,omitempty"`
	// 后置命令。
	PostCommand string `json:"postCommand,omitempty"`
	// 证书格式。
	FileFormat string `json:"fileFormat"`
	// 私钥文件路径。
	FilePathForKey string `json:"filePathForKey,omitempty"`
	// 证书文件路径。
	FilePathForCrt string `json:"filePathForCrt,omitempty"`
	// 证书文件（仅含服务器证书）路径。
	// 选填。
	FilePathForCrtOnlyServer string `json:"filePathForCrtOnlyServer,omitempty"`
	// 证书文件（仅含中间证书）路径。
	// 选填。
	FilePathForCrtOnlyIntermedia string `json:"filePathForCrtOnlyIntermedia,omitempty"`
	// PFX 导出密码。
	// 证书格式为 [FILE_FORMAT_PFX] 时必填。
	PfxPassword string `json:"pfxPassword,omitempty"`
	// PFX 编码器。
	// 证书格式为 [FILE_FORMAT_PFX] 时可选。
	PfxEncoder string `json:"pfxEncoder,omitempty"`
	// JKS 别名。
	// 证书格式为 [FILE_FORMAT_JKS] 时必填。
	JksAlias string `json:"jksAlias,omitempty"`
	// JKS 密钥密码。
	// 证书格式为 [FILE_FORMAT_JKS] 时必填。
	JksKeypass string `json:"jksKeypass,omitempty"`
	// JKS 存储密码。
	// 证书格式为 [FILE_FORMAT_JKS] 时必填。
	JksStorepass string `json:"jksStorepass,omitempty"`
}

type Deployer struct {
	config *DeployerConfig
	logger *slog.Logger
}

var _ Provider = (*Deployer)(nil)

var errDeploymentProcessesRunning = errors.New("deployment processes may still be running")

func NewDeployer(config *DeployerConfig) (*Deployer, error) {
	if config == nil {
		return nil, fmt.Errorf("the configuration of the deployer provider is nil")
	}

	return &Deployer{
		config: config,
		logger: slog.Default(),
	}, nil
}

func (d *Deployer) SetLogger(logger *slog.Logger) {
	if logger == nil {
		d.logger = slog.New(slog.DiscardHandler)
	} else {
		d.logger = logger
	}
}

func hasDeploymentTarget(config *DeployerConfig) bool {
	if strings.TrimSpace(config.PreCommand) != "" || strings.TrimSpace(config.PostCommand) != "" {
		return true
	}
	switch config.FileFormat {
	case FILE_FORMAT_PFX, FILE_FORMAT_JKS:
		return strings.TrimSpace(config.FilePathForCrt) != ""
	default:
		return strings.TrimSpace(config.FilePathForKey) != "" ||
			strings.TrimSpace(config.FilePathForCrt) != "" ||
			strings.TrimSpace(config.FilePathForCrtOnlyServer) != "" ||
			strings.TrimSpace(config.FilePathForCrtOnlyIntermedia) != ""
	}
}

func (d *Deployer) Deploy(ctx context.Context, certPEM, privkeyPEM string) (*DeployResult, error) {
	if !hasDeploymentTarget(d.config) {
		return nil, fmt.Errorf("local deployment requires at least one output file path or command")
	}

	select {
	case deploymentSlot <- struct{}{}:
		defer func() { <-deploymentSlot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	serverCertPEM, issuerCertPEM, err := xcert.ExtractCertificatesFromPEM(certPEM)
	if err != nil {
		return nil, fmt.Errorf("failed to extract certs: %w", err)
	}
	if err := d.runCommand(ctx, "pre", d.config.PreCommand); err != nil {
		return nil, err
	}

	var files []deploymentFile
	switch d.config.FileFormat {
	case FILE_FORMAT_PEM:
		files = []deploymentFile{
			{path: d.config.FilePathForKey, content: []byte(privkeyPEM), private: true},
			{path: d.config.FilePathForCrt, content: []byte(certPEM)},
			{path: d.config.FilePathForCrtOnlyServer, content: []byte(serverCertPEM)},
			{path: d.config.FilePathForCrtOnlyIntermedia, content: []byte(issuerCertPEM)},
		}
	case FILE_FORMAT_PFX:
		if d.config.PfxPassword == "" {
			return nil, fmt.Errorf("config `pfxPassword` is required")
		}
		encoder, err := xcertpfx.ResolvePfxEncoder(d.config.PfxEncoder)
		if err != nil {
			return nil, fmt.Errorf("config `pfxEncoder` is invalid: %w", err)
		}
		data, err := xcert.TransformCertificateFromPEMToPFX(certPEM, privkeyPEM, d.config.PfxPassword, encoder)
		if err != nil {
			return nil, fmt.Errorf("failed to transform certificate to PFX: %w", err)
		}
		files = []deploymentFile{{path: d.config.FilePathForCrt, content: data, private: true}}
	case FILE_FORMAT_JKS:
		for _, field := range []struct{ name, value string }{
			{"jksAlias", d.config.JksAlias}, {"jksKeypass", d.config.JksKeypass}, {"jksStorepass", d.config.JksStorepass},
		} {
			if field.value == "" {
				return nil, fmt.Errorf("config %q is required", field.name)
			}
		}
		data, err := xcert.TransformCertificateFromPEMToJKS(certPEM, privkeyPEM, d.config.JksAlias, d.config.JksKeypass, d.config.JksStorepass)
		if err != nil {
			return nil, fmt.Errorf("failed to transform certificate to JKS: %w", err)
		}
		files = []deploymentFile{{path: d.config.FilePathForCrt, content: data, private: true}}
	default:
		return nil, fmt.Errorf("unsupported file format '%s'", d.config.FileFormat)
	}

	if err := writeDeploymentFiles(ctx, files, func() error {
		return d.runCommand(ctx, "post", d.config.PostCommand)
	}); err != nil {
		return nil, err
	}
	for _, file := range files {
		if file.path != "" {
			d.logger.Info("ssl file saved", slog.String("path", file.path))
		}
	}
	return &DeployResult{}, nil
}

func (d *Deployer) runCommand(ctx context.Context, phase, command string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if command == "" {
		return nil
	}
	stdout, stderr, err := execCommand(ctx, command, *d.config)
	d.logger.Debug("run "+phase+"-command", slog.String("stdout", stdout), slog.String("stderr", stderr))
	if err != nil {
		return fmt.Errorf("failed to execute %s-command (stdout: %s, stderr: %s): %w", phase, stdout, stderr, err)
	}
	return nil
}

func execCommand(ctx context.Context, command string, config DeployerConfig) (string, string, error) {
	command = strings.ReplaceAll(command, "${CERTIMATE_DEPLOYER_CMDVAR_CERTIFICATE_PATH}", config.FilePathForCrt)
	command = strings.ReplaceAll(command, "${CERTIMATE_DEPLOYER_CMDVAR_CERTIFICATE_SERVER_PATH}", config.FilePathForCrtOnlyServer)
	command = strings.ReplaceAll(command, "${CERTIMATE_DEPLOYER_CMDVAR_CERTIFICATE_INTERMEDIA_PATH}", config.FilePathForCrtOnlyIntermedia)
	command = strings.ReplaceAll(command, "${CERTIMATE_DEPLOYER_CMDVAR_PRIVATEKEY_PATH}", config.FilePathForKey)
	command = strings.ReplaceAll(command, "${CERTIMATE_DEPLOYER_CMDVAR_PFX_PASSWORD}", config.PfxPassword)
	command = strings.ReplaceAll(command, "${CERTIMATE_DEPLOYER_CMDVAR_JKS_ALIAS}", config.JksAlias)
	command = strings.ReplaceAll(command, "${CERTIMATE_DEPLOYER_CMDVAR_JKS_KEYPASS}", config.JksKeypass)
	command = strings.ReplaceAll(command, "${CERTIMATE_DEPLOYER_CMDVAR_JKS_STOREPASS}", config.JksStorepass)

	var cmd *exec.Cmd
	switch config.ShellEnv {
	case "":
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(ctx, "cmd", "/C", command)
		} else {
			cmd = exec.CommandContext(ctx, "sh", "-c", command)
		}

	case SHELL_ENV_SH:
		cmd = exec.CommandContext(ctx, "sh", "-c", command)

	case SHELL_ENV_CMD:
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)

	case SHELL_ENV_POWERSHELL:
		cmd = exec.CommandContext(ctx, "powershell", "-Command", command)

	default:
		return "", "", fmt.Errorf("unsupported shell env '%s'", config.ShellEnv)
	}

	stdoutBuf := bytes.NewBuffer(nil)
	cmd.Stdout = stdoutBuf
	stderrBuf := bytes.NewBuffer(nil)
	cmd.Stderr = stderrBuf
	cmd.WaitDelay = time.Second
	err := runDeploymentCommand(ctx, cmd)
	if ctx.Err() != nil {
		if errors.Is(err, errDeploymentProcessesRunning) {
			return stdoutBuf.String(), stderrBuf.String(), errors.Join(ctx.Err(), err)
		}
		return stdoutBuf.String(), stderrBuf.String(), ctx.Err()
	}
	if err != nil {
		return stdoutBuf.String(), stderrBuf.String(), fmt.Errorf("failed to execute command: %w", err)
	}

	return stdoutBuf.String(), stderrBuf.String(), nil
}
