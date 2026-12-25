package local

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestWriteDeploymentFilesRestoresPreviousContents(t *testing.T) {
	dir := t.TempDir()
	existing, created := filepath.Join(dir, "existing.key"), filepath.Join(dir, "created.crt")
	if err := os.WriteFile(existing, []byte("old key"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := writeDeploymentFiles(ctx, []deploymentFile{
		{path: existing, content: []byte("new and longer key"), private: true},
		{path: created, content: []byte("new certificate")},
	}, func() error {
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("deployment returned %v", err)
	}
	data, err := os.ReadFile(existing)
	if err != nil || string(data) != "old key" {
		t.Fatalf("original deployment file was not restored: %v", err)
	}
	if _, err := os.Stat(created); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new deployment file was not cleaned up: %v", err)
	}
}

func TestPostCommandCanMoveDeploymentFile(t *testing.T) {
	for _, postErr := range []error{nil, errors.New("post-command failed")} {
		name := "success"
		if postErr != nil {
			name = "rollback"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path, moved := filepath.Join(dir, "leaf.crt"), filepath.Join(dir, "moved.crt")
			if err := os.WriteFile(path, []byte("old certificate"), 0600); err != nil {
				t.Fatal(err)
			}
			err := writeDeploymentFiles(t.Context(), []deploymentFile{{path: path, content: []byte("new certificate")}}, func() error {
				if err := os.Rename(path, moved); err != nil {
					t.Fatalf("post-command could not move the deployed file: %v", err)
				}
				return postErr
			})
			if !errors.Is(err, postErr) {
				t.Fatalf("deployment returned %v, expected %v", err, postErr)
			}
			if postErr == nil {
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("original path should have been moved: %v", err)
				}
			} else {
				data, err := os.ReadFile(path)
				if err != nil || string(data) != "old certificate" {
					t.Fatalf("configured path was not restored: %v", err)
				}
			}
			data, err := os.ReadFile(moved)
			if err != nil || string(data) != "new certificate" {
				t.Fatalf("post-command did not move the new certificate: %v", err)
			}
		})
	}
}

func TestPostCommandFailureRestoresReplacedPaths(t *testing.T) {
	dir := t.TempDir()
	existing, created := filepath.Join(dir, "existing.key"), filepath.Join(dir, "created.crt")
	movedExisting, movedCreated := filepath.Join(dir, "moved.key"), filepath.Join(dir, "moved.crt")
	unrelated := filepath.Join(dir, "unrelated.key")
	for path, contents := range map[string]string{existing: "old key", unrelated: "unrelated content"} {
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	postError := errors.New("post-command failed")
	err := writeDeploymentFiles(t.Context(), []deploymentFile{
		{path: existing, content: []byte("new key"), private: true},
		{path: created, content: []byte("new certificate")},
	}, func() error {
		for source, dest := range map[string]string{existing: movedExisting, created: movedCreated} {
			if err := os.Rename(source, dest); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(unrelated, source); err != nil {
				t.Fatal(err)
			}
		}
		return postError
	})
	if err != postError {
		t.Fatalf("deployment returned %v, expected only the post-command error", err)
	}
	for path, expected := range map[string]string{existing: "old key", unrelated: "unrelated content"} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != expected {
			t.Fatalf("unexpected file content at %q: %v", path, err)
		}
	}
	if _, err := os.Lstat(created); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new deployment path was not cleared: %v", err)
	}
	staged, err := filepath.Glob(filepath.Join(dir, ".certimate-rollback-*"))
	if err != nil || len(staged) != 0 {
		t.Fatalf("rollback left staging files: %v, %v", staged, err)
	}
}

func TestRollbackRetainsOriginalWhenDirectoryBlocksRestoration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "certificate.pem")
	if err := os.WriteFile(path, []byte("old certificate"), 0600); err != nil {
		t.Fatal(err)
	}
	postError := errors.New("post-command failed")
	err := writeDeploymentFiles(t.Context(), []deploymentFile{{path: path, content: []byte("new certificate")}}, func() error {
		if err := os.Rename(path, filepath.Join(dir, "moved.pem")); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "keep.txt"), []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
		return postError
	})
	if !errors.Is(err, postError) {
		t.Fatalf("deployment did not report the post-command error: %v", err)
	}
	staged, findErr := filepath.Glob(filepath.Join(dir, ".certimate-rollback-*"))
	if findErr != nil || len(staged) != 1 || !strings.Contains(err.Error(), strconv.Quote(staged[0])) {
		t.Fatalf("deployment did not report a recoverable file: %v, %v, %v", staged, findErr, err)
	}
	data, err := os.ReadFile(staged[0])
	if err != nil || string(data) != "old certificate" {
		t.Fatalf("wrong recovery content: %v", err)
	}
	data, err = os.ReadFile(filepath.Join(path, "keep.txt"))
	if err != nil || string(data) != "keep" {
		t.Fatalf("rollback modified the directory that blocked restoration: %v", err)
	}
}

func TestRollbackKeepsReplacementDirectoryUntouched(t *testing.T) {
	base := t.TempDir()
	active, moved := filepath.Join(base, "active"), filepath.Join(base, "moved")
	if err := os.Mkdir(active, 0700); err != nil {
		t.Fatal(err)
	}
	existing, created := filepath.Join(active, "existing.pem"), filepath.Join(active, "first.key")
	if err := os.WriteFile(existing, []byte("old contents"), 0600); err != nil {
		t.Fatal(err)
	}
	err := writeDeploymentFiles(t.Context(), []deploymentFile{
		{path: existing, content: []byte("new certificate")},
		{path: created, content: []byte("new key"), private: true},
	}, func() error {
		if err := os.Rename(active, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(active, 0700); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{existing, created} {
			if err := os.WriteFile(path, []byte("replacement directory contents"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		return errors.New("post-command failed")
	})
	if err == nil {
		t.Fatal("deployment did not report the post-command failure")
	}
	_, reported, ok := strings.Cut(err.Error(), "original contents retained at ")
	if !ok {
		t.Fatalf("rollback did not report its recovery file: %v", err)
	}
	recovery, err := strconv.Unquote(strings.SplitN(reported, "\n", 2)[0])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Remove(recovery)
		_ = os.Remove(filepath.Dir(recovery))
	})
	for path, expected := range map[string]string{
		recovery: "old contents", existing: "replacement directory contents", created: "replacement directory contents",
	} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != expected {
			t.Fatalf("unexpected content at %q: %v", path, err)
		}
	}
}

func TestLocalDeployRejectsEmptyConfig(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "empty.example.test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))

	for _, format := range []string{FILE_FORMAT_PEM, FILE_FORMAT_PFX, FILE_FORMAT_JKS} {
		d, err := NewDeployer(&DeployerConfig{FileFormat: format})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Deploy(t.Context(), certPEM, keyPEM); err == nil {
			t.Fatalf("expected error for empty local deployment config (%s)", format)
		}
	}
}
