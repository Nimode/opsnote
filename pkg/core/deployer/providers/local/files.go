package local

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/certimate-go/certimate/internal/securefs"
)

var deploymentSlot = make(chan struct{}, 1)

type deploymentFile struct {
	path    string
	content []byte
	private bool
}

type openedDeploymentFile struct {
	deploymentFile
	fullPath           string
	direct             bool
	file               *os.File
	info               os.FileInfo
	root               *os.Root
	parent             string
	parentInfo         os.FileInfo
	name               string
	original           []byte
	created            bool
	modified           bool
	restorePermissions func(*os.File) error
}

// Check all destinations before replacing contents. Close the handles before
// the post-command so Windows allows it to rename the deployed files.
func writeDeploymentFiles(ctx context.Context, files []deploymentFile, afterWrite func() error) (err error) {
	var opened []*openedDeploymentFile
	postStarted := false
	defer func() {
		safeToRestore := !errors.Is(err, errDeploymentProcessesRunning)
		for i := len(opened) - 1; i >= 0; i-- {
			entry := opened[i]
			if err != nil && entry.modified && !entry.created {
				var restoreErr error
				if safeToRestore {
					restoreErr = entry.restore()
				} else {
					restoreErr = entry.retainOriginal()
				}
				if restoreErr != nil {
					err = errors.Join(err, fmt.Errorf("restore %q: %w", entry.path, restoreErr))
				}
			}
			if entry.file != nil {
				_ = entry.file.Close()
			}
			if err != nil && entry.created && safeToRestore {
				if removeErr := entry.removeCreated(postStarted); removeErr != nil {
					err = errors.Join(err, fmt.Errorf("remove newly created %q: %w", entry.path, removeErr))
				}
			}
			if entry.root != nil {
				_ = entry.root.Close()
			}
		}
	}()

	for _, target := range files {
		if target.path == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		entry := &openedDeploymentFile{deploymentFile: target}
		opened = append(opened, entry)
		if err := entry.open(); err != nil {
			return fmt.Errorf("open deployment destination %q: %w", target.path, err)
		}
		for _, previous := range opened[:len(opened)-1] {
			if os.SameFile(previous.info, entry.info) {
				return fmt.Errorf("prepare deployment destination %q: destination is also used by %q", target.path, previous.path)
			}
		}
		if !entry.created {
			entry.original, err = io.ReadAll(entry.file)
			if err != nil {
				return fmt.Errorf("read existing deployment file %q: %w", target.path, err)
			}
			entry.restorePermissions = captureRestorePermissions(entry.file, entry.info.Mode().Perm())
		}
	}

	for _, entry := range opened {
		if err := ctx.Err(); err != nil {
			return err
		}
		entry.modified = true
		if err := writeFileContents(entry.file, entry.content); err != nil {
			return fmt.Errorf("write deployment file %q: %w", entry.path, err)
		}
	}
	for _, entry := range opened {
		closeErr := entry.file.Close()
		entry.file = nil
		if closeErr != nil {
			return fmt.Errorf("close deployment file %q: %w", entry.path, closeErr)
		}
		if entry.root != nil {
			_ = entry.root.Close()
			entry.root = nil
		}
	}
	postStarted = true
	if err := afterWrite(); err != nil {
		return err
	}
	return ctx.Err()
}

func resolveDeploymentTarget(path string) (string, string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return filepath.Dir(resolved), filepath.Base(resolved), nil
	}
	if errors.Is(err, os.ErrNotExist) {
		parent := filepath.Dir(path)
		resolvedParent, parentErr := filepath.EvalSymlinks(parent)
		if errors.Is(parentErr, os.ErrNotExist) {
			if mkErr := os.MkdirAll(parent, 0755); mkErr != nil {
				return "", "", mkErr
			}
			resolvedParent, parentErr = filepath.EvalSymlinks(parent)
		}
		if parentErr == nil {
			return resolvedParent, filepath.Base(path), nil
		}
		if errors.Is(parentErr, os.ErrPermission) {
			return parent, filepath.Base(path), nil
		}
		return "", "", parentErr
	}
	if errors.Is(err, os.ErrPermission) {
		// Windows 或 Unix 上级目录禁止列举时，仅使用目标父目录和文件名，通过 os.OpenRoot 以最小权限校验并打开。
		return filepath.Dir(path), filepath.Base(path), nil
	}
	return "", "", err
}

func (entry *openedDeploymentFile) open() error {
	path, err := filepath.Abs(entry.path)
	if err != nil {
		return err
	}
	entry.parent, entry.name, err = resolveDeploymentTarget(path)
	if err != nil {
		return err
	}
	entry.fullPath = filepath.Join(entry.parent, entry.name)

	entry.root, err = os.OpenRoot(entry.parent)
	if errors.Is(err, os.ErrNotExist) {
		if mkErr := os.MkdirAll(entry.parent, 0755); mkErr != nil {
			return mkErr
		}
		entry.root, err = os.OpenRoot(entry.parent)
	}
	if err != nil {
		if !errors.Is(err, os.ErrPermission) {
			return err
		}
		// 部分最小权限目录（例如 Windows 禁止列举目录）无法使用 os.OpenRoot，回退到父目录身份校验与直开目标文件。
		parentInfo, statErr := os.Stat(entry.parent)
		if statErr != nil {
			return err
		}
		entry.direct = true
		entry.parentInfo = parentInfo
		return entry.openDirect()
	}

	entry.parentInfo, err = entry.root.Stat(".")
	if err != nil {
		return err
	}
	return entry.openTarget(entry.root.Lstat, entry.root.OpenFile, entry.name)
}

func (entry *openedDeploymentFile) openDirect() error {
	return entry.openTarget(os.Lstat, os.OpenFile, entry.fullPath)
}

func (entry *openedDeploymentFile) openTarget(
	lstat func(string) (os.FileInfo, error),
	openFile func(string, int, os.FileMode) (*os.File, error),
	target string,
) error {
	info, statErr := lstat(target)
	var err error
	switch {
	case statErr == nil:
		if !info.Mode().IsRegular() {
			return fmt.Errorf("destination is not a regular file")
		}
		entry.file, err = openFile(target, os.O_RDWR, 0)
	case errors.Is(statErr, os.ErrNotExist):
		mode := os.FileMode(0644)
		if entry.private {
			mode = 0600
		}
		entry.file, err = openFile(target, os.O_RDWR|os.O_CREATE|os.O_EXCL, mode)
		entry.created = err == nil
	default:
		return statErr
	}
	if err != nil {
		return err
	}
	entry.info, err = entry.file.Stat()
	return err
}

func (entry *openedDeploymentFile) verifyDirectParent() error {
	info, err := os.Stat(entry.parent)
	if err != nil {
		return fmt.Errorf("inspect original deployment directory: %w", err)
	}
	if !os.SameFile(entry.parentInfo, info) {
		return fmt.Errorf("original deployment directory changed: %q", entry.parent)
	}
	return nil
}

func (entry *openedDeploymentFile) reopenParent() (*os.Root, error) {
	root, err := os.OpenRoot(entry.parent)
	if err != nil {
		return nil, fmt.Errorf("reopen original deployment directory: %w", err)
	}
	info, err := root.Stat(".")
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("inspect original deployment directory: %w", err)
	}
	if !os.SameFile(entry.parentInfo, info) {
		_ = root.Close()
		return nil, fmt.Errorf("original deployment directory changed: %q", entry.parent)
	}
	return root, nil
}

func (entry *openedDeploymentFile) restore() error {
	if entry.file != nil {
		return writeFileContents(entry.file, entry.original)
	}
	if entry.direct {
		return entry.restoreDirect()
	}
	root, err := entry.reopenParent()
	if err != nil {
		return errors.Join(err, entry.retainOriginal())
	}
	defer root.Close()
	info, err := root.Lstat(entry.name)
	if err == nil && os.SameFile(entry.info, info) {
		file, err := root.OpenFile(entry.name, os.O_WRONLY, 0)
		if err == nil {
			defer file.Close()
			opened, err := file.Stat()
			if err == nil && os.SameFile(entry.info, opened) {
				return writeFileContents(file, entry.original)
			}
			_ = file.Close()
		}
	}
	return entry.restoreReplacement(root)
}

func (entry *openedDeploymentFile) restoreDirect() error {
	if err := entry.verifyDirectParent(); err != nil {
		return errors.Join(err, entry.retainOriginal())
	}
	info, err := os.Lstat(entry.fullPath)
	if err == nil && os.SameFile(entry.info, info) {
		file, err := os.OpenFile(entry.fullPath, os.O_WRONLY, 0)
		if err == nil {
			defer file.Close()
			opened, err := file.Stat()
			if err == nil && os.SameFile(entry.info, opened) {
				return writeFileContents(file, entry.original)
			}
			_ = file.Close()
		}
	}
	name := ".certimate-rollback-" + rand.Text()
	stagedPath := filepath.Join(entry.parent, name)
	staged, err := os.OpenFile(stagedPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.Join(err, entry.retainOriginal())
	}
	keepForRecovery := false
	defer func() {
		_ = staged.Close()
		if !keepForRecovery {
			_ = os.Remove(stagedPath)
		}
	}()
	if err := entry.restorePermissions(staged); err != nil {
		return errors.Join(fmt.Errorf("restore file permissions: %w", err), entry.retainOriginal())
	}
	if err := writeFileContents(staged, entry.original); err != nil {
		return errors.Join(err, entry.retainOriginal())
	}
	if err := staged.Close(); err != nil {
		return errors.Join(err, entry.retainOriginal())
	}
	if err := os.Rename(stagedPath, entry.fullPath); err != nil {
		keepForRecovery = true
		return fmt.Errorf("original contents retained at %q: %w", stagedPath, err)
	}
	return nil
}

func (entry *openedDeploymentFile) restoreReplacement(root *os.Root) error {
	// Replace the directory entry so rollback cannot write through a new link.
	name := ".certimate-rollback-" + rand.Text()
	staged, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	keepForRecovery := false
	defer func() {
		_ = staged.Close()
		if !keepForRecovery {
			_ = root.Remove(name)
		}
	}()
	if err := entry.restorePermissions(staged); err != nil {
		return fmt.Errorf("restore file permissions: %w", err)
	}
	if err := writeFileContents(staged, entry.original); err != nil {
		return err
	}
	if err := staged.Close(); err != nil {
		return err
	}
	if err := root.Rename(name, entry.name); err != nil {
		keepForRecovery = true
		return fmt.Errorf("original contents retained at %q: %w", filepath.Join(root.Name(), name), err)
	}
	return nil
}

func (entry *openedDeploymentFile) retainOriginal() error {
	recoveryDir, err := os.MkdirTemp("", "certimate-rollback-")
	if err != nil {
		return fmt.Errorf("create recovery directory: %w", err)
	}
	if err := securefs.Harden(recoveryDir, false); err != nil {
		_ = os.Remove(recoveryDir)
		return fmt.Errorf("protect recovery directory: %w", err)
	}
	path := filepath.Join(recoveryDir, "original")
	if err := os.WriteFile(path, entry.original, 0600); err != nil {
		_ = os.Remove(path)
		_ = os.Remove(recoveryDir)
		return fmt.Errorf("write original contents: %w", err)
	}
	return fmt.Errorf("original contents retained at %q", path)
}

func (entry *openedDeploymentFile) removeCreated(postStarted bool) error {
	var lstat func(string) (os.FileInfo, error)
	var remove func(string) error
	var target string
	if entry.direct {
		if err := entry.verifyDirectParent(); err != nil {
			return err
		}
		lstat, remove, target = os.Lstat, os.Remove, entry.fullPath
	} else {
		root, err := entry.reopenParent()
		if err != nil {
			return err
		}
		defer root.Close()
		lstat, remove, target = root.Lstat, root.Remove, entry.name
	}
	info, err := lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !postStarted && !os.SameFile(entry.info, info) {
		return fmt.Errorf("destination was replaced after deployment")
	}
	if !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("destination is no longer a file")
	}
	return remove(target)
}

func writeFileContents(file *os.File, contents []byte) error {
	if _, err := file.WriteAt(contents, 0); err != nil {
		return err
	}
	if err := file.Truncate(int64(len(contents))); err != nil {
		return err
	}
	return file.Sync()
}
