package security

import (
	"context"
	"crypto/tls"
	"fmt"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/hook"
	"github.com/pocketbase/pocketbase/tools/mailer"
	gomail "github.com/wneessen/go-mail"
)

const smtpSecretScope = "system/smtp/password"

// 系统邮件使用强制 TLS 与发送超时，直接发送以避免开发模式输出验证码正文。
func bindSystemMail(pb core.App) {
	pb.OnMailerSend().Bind(&hook.Handler[*core.MailerEvent]{Id: "opsnoteSecureSMTP", Priority: 999, Func: func(e *core.MailerEvent) error {
		client, ok := e.Mailer.(*mailer.SMTPClient)
		if !ok {
			return e.Next()
		}
		password, err := Open(e.App, client.Password, smtpSecretScope)
		if err != nil {
			return fmt.Errorf("SMTP 凭据无法解密")
		}
		options := []gomail.Option{gomail.WithPort(client.Port), gomail.WithTimeout(30 * time.Second), gomail.WithTLSPolicy(gomail.TLSMandatory), gomail.WithTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12, ServerName: client.Host})}
		if client.TLS {
			options = append(options, gomail.WithSSL())
		}
		if client.LocalName != "" {
			options = append(options, gomail.WithHELO(client.LocalName))
		}
		if client.Username != "" || password != "" {
			auth := gomail.SMTPAuthPlain
			if strings.EqualFold(client.AuthMethod, "LOGIN") {
				auth = gomail.SMTPAuthLogin
			}
			options = append(options, gomail.WithSMTPAuth(auth), gomail.WithUsername(client.Username), gomail.WithPassword(password))
		}
		smtp, err := gomail.NewClient(client.Host, options...)
		if err != nil {
			return fmt.Errorf("SMTP 配置无效")
		}
		message, err := systemMailMessage(e.Message)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := smtp.DialAndSendWithContext(ctx, message); err != nil {
			return fmt.Errorf("SMTP 发送失败，请检查服务器、端口、TLS、账号和授权码")
		}
		return nil
	}})
}

func systemMailMessage(source *mailer.Message) (*gomail.Msg, error) {
	message := gomail.NewMsg()
	if err := message.From(source.From.String()); err != nil {
		return nil, err
	}
	to, cc, bcc := []string{}, []string{}, []string{}
	for _, a := range source.To {
		to = append(to, a.String())
	}
	for _, a := range source.Cc {
		cc = append(cc, a.String())
	}
	for _, a := range source.Bcc {
		bcc = append(bcc, a.String())
	}
	if err := message.To(to...); err != nil {
		return nil, err
	}
	if len(cc) > 0 {
		if err := message.Cc(cc...); err != nil {
			return nil, err
		}
	}
	if len(bcc) > 0 {
		if err := message.Bcc(bcc...); err != nil {
			return nil, err
		}
	}
	message.Subject(source.Subject)
	if source.Text != "" {
		message.SetBodyString(gomail.TypeTextPlain, source.Text)
		if source.HTML != "" {
			message.AddAlternativeString(gomail.TypeTextHTML, source.HTML)
		}
	} else {
		message.SetBodyString(gomail.TypeTextHTML, source.HTML)
	}
	for name, value := range source.Headers {
		message.SetGenHeader(gomail.Header(name), value)
	}
	for name, reader := range source.Attachments {
		if err := message.AttachReader(name, reader); err != nil {
			return nil, err
		}
	}
	for name, reader := range source.InlineAttachments {
		if err := message.EmbedReader(name, reader); err != nil {
			return nil, err
		}
	}
	return message, nil
}
