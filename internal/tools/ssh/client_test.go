package ssh

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	gossh "golang.org/x/crypto/ssh"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientContextCancelsHandshake(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		buffer := make([]byte, 256)
		for {
			if _, err := conn.Read(buffer); err != nil {
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = NewClientContext(ctx, &Config{ServerConfig: ServerConfig{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Username: "fixture", AuthMethod: AuthMethodTypePassword, Password: "fixture", HostKeyFingerprint: "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}})
	if err == nil {
		t.Fatal("silent SSH peer accepted")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("context did not interrupt SSH handshake")
	}
	<-done
}

func TestHostFingerprintBeforePassword(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := gossh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"valid", "wrong", "missing"} {
		t.Run(kind, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			var attempts atomic.Int32
			done := make(chan struct{})
			go func() {
				defer close(done)
				conn, e := listener.Accept()
				if e != nil {
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				cfg := &gossh.ServerConfig{PasswordCallback: func(_ gossh.ConnMetadata, _ []byte) (*gossh.Permissions, error) { attempts.Add(1); return nil, nil }}
				cfg.AddHostKey(signer)
				server, _, _, e := gossh.NewServerConn(conn, cfg)
				if e == nil {
					_ = server.Wait()
				}
			}()
			conn, err := net.Dial("tcp", listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			fingerprint := gossh.FingerprintSHA256(signer.PublicKey())
			if kind == "wrong" {
				fingerprint = "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
			}
			if kind == "missing" {
				fingerprint = ""
			}
			cfg := &ServerConfig{Host: "127.0.0.1", Port: 22, AuthMethod: AuthMethodTypePassword, Username: "test", Password: "fixture-password", HostKeyFingerprint: fingerprint}
			client, err := createSshClientWithConn(cfg, conn)
			if kind == "valid" {
				if err != nil {
					t.Fatal(err)
				}
				client.Close()
			} else if err == nil {
				t.Fatal("untrusted fingerprint accepted")
			}
			conn.Close()
			<-done
			if kind == "valid" && attempts.Load() != 1 {
				t.Fatal("valid login not completed")
			}
			if kind != "valid" && attempts.Load() != 0 {
				t.Fatal("password sent before verifying host")
			}
		})
	}
}
