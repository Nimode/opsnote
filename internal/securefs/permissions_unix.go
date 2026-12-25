//go:build !windows

package securefs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func Harden(path string, recursive bool) error {
	apply := func(p string, d fs.DirEntry) error {
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("受保护目录中不允许符号链接")
		}
		if d.IsDir() {
			return os.Chmod(p, 0700)
		}
		return os.Chmod(p, 0600)
	}
	if !recursive {
		s, e := os.Lstat(path)
		if e != nil {
			return e
		}
		return apply(path, fs.FileInfoToDirEntry(s))
	}
	return filepath.WalkDir(path, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		return apply(p, d)
	})
}
