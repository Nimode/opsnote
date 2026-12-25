package security

import (
	"bufio"
	"fmt"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/tools/mailer"
)

func TestSystemSMTPRequiresTLS(t *testing.T) {
	pb, _ := attemptTestApp(t)
	bindSystemMail(pb)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	commands := make(chan string, 10)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = fmt.Fprint(conn, "220 localhost fixture\r\n")
		reader := bufio.NewReader(conn)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			commands <- line
			if strings.HasPrefix(line, "EHLO") {
				_, _ = fmt.Fprint(conn, "250-localhost\r\n250 AUTH PLAIN\r\n")
			} else {
				_, _ = fmt.Fprint(conn, "221 bye\r\n")
				return
			}
		}
	}()
	_, portString, _ := net.SplitHostPort(listener.Addr().String())
	port, _ := strconv.Atoi(portString)
	pb.Settings().SMTP.Enabled = true
	pb.Settings().SMTP.Host = "127.0.0.1"
	pb.Settings().SMTP.Port = port
	pb.Settings().SMTP.TLS = false
	pb.Settings().SMTP.Username = "fixture"
	pb.Settings().SMTP.Password = "fixture-secret"
	message := &mailer.Message{From: mail.Address{Address: "sender@example.test"}, To: []mail.Address{{Address: "admin@example.test"}}, Subject: "Fixture", Text: "fixture code 123456"}
	if err := pb.NewMailClient().Send(message); err == nil {
		t.Fatal("plaintext SMTP was accepted")
	}
	<-done
	close(commands)
	for command := range commands {
		if strings.Contains(command, "AUTH ") || strings.Contains(command, "123456") || strings.Contains(command, "fixture-secret") {
			t.Fatal("credentials or verification mail sent before TLS")
		}
	}
}
