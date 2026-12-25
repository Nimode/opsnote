package email

import (
	"strings"
	"testing"

	"github.com/certimate-go/certimate/internal/tools/smtp"
)

func TestAlertFormats(t *testing.T) {
	cfg := &NotifierConfig{SenderAddress: "ops@example.org", ReceiverAddress: "admin@example.org", MessageFormat: MESSAGE_FORMAT_HTML}
	n, err := NewNotifier(cfg)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := n.buildMessage("到期提醒", "<p>服务器 &amp; 域名<br>证书 &#34;cdn.example.org&#34;</p><script>ignored()</script>")
	if err != nil {
		t.Fatal(err)
	}
	parts := msg.GetParts()
	if len(parts) != 2 || parts[0].GetContentType() != smtp.MIMETypeTextPlain || parts[1].GetContentType() != smtp.MIMETypeTextHTML {
		t.Fatal("expected plain text then HTML")
	}
	text, err := parts[0].GetContent()
	if err != nil || string(text) != "服务器 & 域名\n证书 \"cdn.example.org\"" {
		t.Fatalf("plain text %q: %v", text, err)
	}
	html, err := parts[1].GetContent()
	if err != nil || !strings.Contains(string(html), "<br") || strings.Contains(string(html), "ignored") {
		t.Fatalf("HTML %q: %v", html, err)
	}
	cfg.MessageFormat = MESSAGE_FORMAT_PLAIN
	msg, err = n.buildMessage("通知", "<server> & status")
	if err != nil || len(msg.GetParts()) != 1 {
		t.Fatalf("expected a plain text body: %v", err)
	}
	text, err = msg.GetParts()[0].GetContent()
	if err != nil || string(text) != "<server> & status" {
		t.Fatalf("plain message changed: %q %v", text, err)
	}
}
