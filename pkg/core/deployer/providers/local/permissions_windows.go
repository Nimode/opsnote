package local

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

var reopenFile = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReOpenFile")

func captureRestorePermissions(original *os.File, mode os.FileMode) func(*os.File) error {
	descriptor, err := windows.GetSecurityInfo(windows.Handle(original.Fd()), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	return func(staged *os.File) error {
		if errors.Is(err, windows.ERROR_NOT_SUPPORTED) || errors.Is(err, windows.ERROR_INVALID_FUNCTION) {
			return staged.Chmod(mode)
		}
		if err != nil {
			return err
		}
		acl, _, err := descriptor.DACL()
		if err != nil && !errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) {
			return err
		}
		control, _, err := descriptor.Control()
		if err != nil {
			return err
		}
		flags := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION)
		if control&windows.SE_DACL_PROTECTED != 0 {
			flags |= windows.PROTECTED_DACL_SECURITY_INFORMATION
		}
		// Apply the ACL through the staged file handle even if a path component has moved.
		handle, _, err := reopenFile.Call(staged.Fd(), windows.READ_CONTROL|windows.WRITE_DAC,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, 0)
		if windows.Handle(handle) == windows.InvalidHandle {
			return fmt.Errorf("reopen staged file: %w", err)
		}
		defer windows.CloseHandle(windows.Handle(handle))
		return windows.SetSecurityInfo(windows.Handle(handle), windows.SE_FILE_OBJECT, flags, nil, nil, acl, nil)
	}
}
