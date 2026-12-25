package ssh

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// 测试只在回环地址建立 SSH 连接，跳板机只能转发到指定的测试服务器。
func serveSSH(t *testing.T, handle func(ssh.NewChannel)) ServerConfig {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(10 * time.Second))
				server, chans, reqs, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				defer server.Close()
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					go handle(ch)
				}
			}()
		}
	}()
	return ServerConfig{SshHost: "127.0.0.1", SshPort: int32(ln.Addr().(*net.TCPAddr).Port), SshUsername: "fixture", SshHostKeyFingerprint: ssh.FingerprintSHA256(signer.PublicKey())}
}

func TestChallengeSSH(t *testing.T) {
	const file = "/www/.well-known/acme-challenge/token"
	fs := sftp.InMemHandler()
	commands := make(chan string, 8)
	target := serveSSH(t, func(in ssh.NewChannel) {
		ch, reqs, err := in.Accept()
		if err != nil {
			return
		}
		defer ch.Close()
		for req := range reqs {
			var msg struct{ Command string }
			if err := ssh.Unmarshal(req.Payload, &msg); err != nil {
				return
			}
			req.Reply(true, nil)
			if req.Type == "subsystem" && msg.Command == "sftp" {
				srv := sftp.NewRequestServer(ch, fs)
				defer srv.Close()
				srv.Serve()
				return
			}
			if req.Type != "exec" {
				return
			}
			commands <- msg.Command
			if strings.HasPrefix(msg.Command, "scp ") {
				r := bufio.NewReader(ch)
				ch.Write([]byte{0})
				header, _ := r.ReadString('\n')
				if !strings.HasSuffix(header, " 7 token\n") {
					return
				}
				ch.Write([]byte{0})
				data := make([]byte, 8)
				if _, err := io.ReadFull(r, data); err != nil || string(data) != "fixture\x00" {
					return
				}
				ch.Write([]byte{0})
				r.ReadString('\n')
				ch.Write([]byte{0})
			}
			ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
			return
		}
	})
	jump := serveSSH(t, func(in ssh.NewChannel) {
		if in.ChannelType() != "direct-tcpip" {
			in.Reject(ssh.UnknownChannelType, "test")
			return
		}
		conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", target.SshPort))
		if err != nil {
			in.Reject(ssh.ConnectionFailed, "test")
			return
		}
		defer conn.Close()
		ch, reqs, err := in.Accept()
		if err != nil {
			return
		}
		defer ch.Close()
		go ssh.DiscardRequests(reqs)
		go func() { io.Copy(conn, ch); conn.Close() }()
		io.Copy(ch, conn)
	})
	for _, tc := range []struct {
		name                          string
		scp, jump, badTarget, badJump bool
	}{
		{name: "direct"}, {name: "jump", jump: true}, {name: "scp", scp: true},
		{name: "wrong target", badTarget: true}, {name: "wrong jump", jump: true, badJump: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &ChallengerConfig{ServerConfig: target, WebRootPath: "/www/", UseSCP: tc.scp}
			if tc.jump {
				cfg.JumpServers = []ServerConfig{jump}
			}
			if tc.badTarget {
				cfg.SshHostKeyFingerprint = jump.SshHostKeyFingerprint
			}
			if tc.badJump {
				cfg.JumpServers[0].SshHostKeyFingerprint = target.SshHostKeyFingerprint
			}
			p, err := NewChallenger(cfg)
			if err != nil {
				t.Fatal(err)
			}
			err = p.Present(t.Context(), "example.org", "token", "fixture")
			if tc.badTarget || tc.badJump {
				if err == nil || !strings.Contains(err.Error(), "指纹不匹配") {
					t.Fatalf("expected fingerprint mismatch, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			read := func() (io.ReaderAt, error) { return fs.FileGet.Fileread(&sftp.Request{Filepath: file, Flags: 1}) }
			if !tc.scp {
				r, err := read()
				if err != nil {
					t.Fatal(err)
				}
				data := make([]byte, 7)
				if _, err := r.ReadAt(data, 0); err != nil || string(data) != "fixture" {
					t.Fatalf("unexpected challenge content %q: %v", data, err)
				}
			}
			if err := p.CleanUp(t.Context(), "example.org", "token", "fixture"); err != nil {
				t.Fatal(err)
			}
			if tc.scp {
				for _, want := range []string{"mkdir -p -- '/www/.well-known/acme-challenge'", "scp -q -t '/www/.well-known/acme-challenge'", "rm -f -- '" + file + "'"} {
					select {
					case got := <-commands:
						if got != want {
							t.Fatalf("got %q, want %q", got, want)
						}
					default:
						t.Fatalf("missing %q", want)
					}
				}
			} else if _, err := read(); err == nil {
				t.Fatal("challenge file still present")
			}
		})
	}
}
