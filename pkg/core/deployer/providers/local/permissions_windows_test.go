package local

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/certimate-go/certimate/internal/securefs"
	"golang.org/x/sys/windows"
)

func TestRollbackPreservesWindowsFileACL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "private.key")
	if err := os.WriteFile(path, []byte("old key"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := securefs.Harden(path, false); err != nil {
		t.Fatal(err)
	}
	readACL := func() string {
		t.Helper()
		descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		return descriptor.String()
	}
	wantACL := readACL()
	postError := errors.New("post-command failed")
	err := writeDeploymentFiles(t.Context(), []deploymentFile{{path: path, content: []byte("new key"), private: true}}, func() error {
		if err := os.Rename(path, filepath.Join(dir, "moved.key")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
			t.Fatal(err)
		}
		return postError
	})
	if err != postError {
		t.Fatalf("deployment returned %v, expected only the post-command error", err)
	}
	if got := readACL(); got != wantACL {
		t.Fatalf("restored file ACL %q, want %q", got, wantACL)
	}
}

func TestDeploymentWithNonListableParentDirectory(t *testing.T) {
	base := t.TempDir()
	restrictedDir := filepath.Join(base, "restricted")
	if err := os.Mkdir(restrictedDir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(restrictedDir, "cert.pem")
	if err := os.WriteFile(target, []byte("old certificate"), 0600); err != nil {
		t.Fatal(err)
	}

	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	origSD, err := windows.GetNamedSecurityInfo(restrictedDir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	origDACL, _, err := origSD.DACL()
	if err != nil {
		t.Fatal(err)
	}

	denyList := []windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.FILE_LIST_DIRECTORY,
		AccessMode:        windows.DENY_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(user.User.Sid),
		},
	}}
	newDACL, err := windows.ACLFromEntries(denyList, origDACL)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(restrictedDir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, newDACL, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = windows.SetNamedSecurityInfo(restrictedDir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, origDACL, nil)
	})

	if _, err := os.ReadDir(restrictedDir); err == nil {
		t.Skip("current user/privilege still able to list directory despite DENY ACE")
	}

	if err := writeDeploymentFiles(t.Context(), []deploymentFile{{path: target, content: []byte("new certificate")}}, func() error {
		return nil
	}); err != nil {
		t.Fatalf("deployment failed in non-listable directory: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "new certificate" {
		t.Fatalf("target file not updated: %q, %v", string(got), err)
	}

	postErr := errors.New("post-command failed")
	if err := writeDeploymentFiles(t.Context(), []deploymentFile{{path: target, content: []byte("rolled back certificate")}}, func() error {
		return postErr
	}); !errors.Is(err, postErr) {
		t.Fatalf("expected postErr, got %v", err)
	}
	got, err = os.ReadFile(target)
	if err != nil || string(got) != "new certificate" {
		t.Fatalf("target file not rolled back: %q, %v", string(got), err)
	}
}
