//go:build !windows

package local

import "os"

func captureRestorePermissions(_ *os.File, mode os.FileMode) func(*os.File) error {
	return func(staged *os.File) error {
		return staged.Chmod(mode)
	}
}
