package storage

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"github.com/certimate-go/certimate/internal/securefs"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const planFile = ".opsnote-storage.json"
const lockFile = ".opsnote-storage.lock"
const readyFile = ".opsnote-storage-ready.json"

type Plan struct {
	Current   string `json:"current"`
	Pending   string `json:"pending"`
	UpdatedAt string `json:"updatedAt"`
	Token     string `json:"token,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

var state struct {
	sync.Mutex
	anchor string
	locks  []*os.File
}

func readPlan(anchor string) (Plan, error) {
	p := Plan{Current: anchor}
	b, err := os.ReadFile(filepath.Join(anchor, planFile))
	if os.IsNotExist(err) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	if !filepath.IsAbs(p.Current) || p.Pending != "" && !filepath.IsAbs(p.Pending) {
		return p, fmt.Errorf("存储配置中的路径必须为绝对路径")
	}
	return p, nil
}
func writePlan(anchor string, p Plan) error {
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(anchor, ".opsnote-storage-config-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, filepath.Join(anchor, planFile))
}
func canonical(path string) (string, error) {
	p, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real, nil
	}
	return filepath.Clean(p), nil
}
func within(parent, child string) bool {
	r, err := filepath.Rel(parent, child)
	return err == nil && (r == "." || r != ".." && !strings.HasPrefix(r, ".."+string(os.PathSeparator)) && !filepath.IsAbs(r))
}

// Open 在数据库打开前持有目录锁，完成离线迁移并解析实际数据目录。
func Open(anchor string, worker bool) (string, error) {
	state.Lock()
	defer state.Unlock()
	root, err := canonical(anchor)
	if err != nil {
		return "", err
	}
	if !worker {
		if err = os.MkdirAll(root, 0700); err != nil {
			return "", err
		}
		if err = holdLock(root); err != nil {
			return "", err
		}
	}
	p, err := readPlan(root)
	if err != nil {
		return "", err
	}
	if !worker && p.Current != root {
		if err = holdLock(p.Current); err != nil {
			return "", err
		}
	}
	if !worker && p.Pending != "" {
		err = migrate(p.Current, p.Pending, p.Token)
		copied := err == nil
		if copied {
			err = holdLock(p.Pending)
		}
		if err != nil {
			p.LastError = err.Error()
			// 当前目录会继续提供服务，下一次必须重新复制最新数据。
			if copied {
				_ = os.Remove(filepath.Join(p.Pending, readyFile))
			}
			slog.Error("存储迁移失败，继续使用原数据目录", "error", err)
		} else {
			p.Current = p.Pending
			p.Pending = ""
			p.LastError = ""
		}
		if err = writePlan(root, p); err != nil {
			return "", err
		}
	}
	if _, err = os.Stat(p.Current); err != nil {
		return "", err
	}
	state.anchor = root
	return p.Current, nil
}
func holdLock(root string) error {
	f, err := os.OpenFile(filepath.Join(root, lockFile), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	if err = lockDirectory(f); err != nil {
		f.Close()
		return fmt.Errorf("数据目录正在使用：%s", root)
	}
	state.locks = append(state.locks, f)
	return nil
}
func Close() {
	state.Lock()
	defer state.Unlock()
	for _, f := range state.locks {
		f.Close()
	}
	state.locks = nil
	state.anchor = ""
}
func Anchor(current string) string {
	state.Lock()
	defer state.Unlock()
	if state.anchor != "" {
		return state.anchor
	}
	return current
}
func GetPlan(current string) (Plan, error) { return readPlan(Anchor(current)) }

func validateTarget(current, target string) (string, error) {
	target = strings.TrimSpace(target)
	if !filepath.IsAbs(target) {
		return "", fmt.Errorf("请输入服务器上的绝对路径")
	}
	target = filepath.Clean(target)
	if filepath.Dir(target) == target {
		return "", fmt.Errorf("不能使用磁盘或文件系统根目录")
	}
	if strings.ContainsAny(target, "\x00\r\n") {
		return "", fmt.Errorf("目录格式不正确")
	}
	// 所有已存在的路径段均禁止符号链接，保证校验和复制指向同一位置。
	for p := target; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("目标路径不能包含符号链接")
		}
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	source, err := canonical(current)
	if err != nil {
		return "", err
	}
	if within(source, target) || within(target, source) {
		return "", fmt.Errorf("新目录不能与当前目录相同，也不能互相包含")
	}
	if err = os.MkdirAll(target, 0700); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return "", err
	}
	if len(entries) > 0 {
		return "", fmt.Errorf("目标目录必须为空，避免覆盖已有数据")
	}
	parentProbe, err := os.CreateTemp(filepath.Dir(target), ".opsnote-parent-write-check-")
	if err != nil {
		return "", fmt.Errorf("目标父目录需要可写，以便原子切换：%w", err)
	}
	parentProbeName := parentProbe.Name()
	parentProbe.Close()
	if err = os.Remove(parentProbeName); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(target, ".opsnote-write-check-")
	if err != nil {
		return "", fmt.Errorf("目录不可写：%w", err)
	}
	name := f.Name()
	f.Close()
	if err = os.Remove(name); err != nil {
		return "", err
	}
	return target, nil
}
func SetLocation(ctx context.Context, current, target string) (Plan, error) {
	state.Lock()
	defer state.Unlock()
	if err := ctx.Err(); err != nil {
		return Plan{}, err
	}
	anchor := state.anchor
	if anchor == "" {
		anchor = current
	}
	p, err := readPlan(anchor)
	if err != nil {
		return p, err
	}
	if target == "" {
		p.Pending = ""
		p.LastError = ""
		return p, writePlan(anchor, p)
	}
	target, err = validateTarget(current, target)
	if err != nil {
		return p, err
	}
	p.Current = current
	p.Pending = target
	p.Token = rand.Text()
	p.LastError = ""
	return p, writePlan(anchor, p)
}

func migrate(source, target, token string) error {
	if b, e := os.ReadFile(filepath.Join(target, readyFile)); e == nil {
		var ready struct {
			Source   string
			Token    string
			Complete bool
		}
		if json.Unmarshal(b, &ready) == nil && ready.Source == source && ready.Token == token && ready.Complete {
			return nil
		}
	}
	target, err := validateTarget(source, target)
	if err != nil {
		return err
	}
	// 回收同一迁移在进程中断后留下的、带匹配标记的临时副本。
	parent := filepath.Dir(target)
	prefix := ".opsnote-migration-" + token + "-"
	entries, err := os.ReadDir(parent)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		candidate := filepath.Join(parent, entry.Name())
		b, readErr := os.ReadFile(filepath.Join(candidate, readyFile))
		var marker struct {
			Source string
			Token  string
		}
		if readErr == nil && json.Unmarshal(b, &marker) == nil && marker.Source == source && marker.Token == token {
			if err = os.RemoveAll(candidate); err != nil {
				return err
			}
		}
	}
	usage, err := Scan(context.Background(), source, 0)
	if err != nil {
		return err
	}
	free, _, err := diskSpace(target)
	if err != nil {
		return err
	}
	if free < usage.Bytes+16*1024*1024 {
		return fmt.Errorf("目标磁盘可用空间不足")
	}
	stage, err := os.MkdirTemp(parent, prefix)
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = securefs.Harden(stage, false); err != nil {
		return err
	}
	partial, _ := json.Marshal(struct {
		Source   string
		Token    string
		Complete bool
	}{source, token, false})
	if err = os.WriteFile(filepath.Join(stage, readyFile), partial, 0600); err != nil {
		return err
	}
	err = filepath.WalkDir(source, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if rel == planFile || rel == lockFile || rel == readyFile {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("数据目录包含符号链接，请先处理：%s", rel)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		dest := filepath.Join(stage, rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0700)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("不支持迁移特殊文件：%s", rel)
		}
		return copyFile(path, dest, info.Mode().Perm())
	})
	if err != nil {
		return err
	}
	ready, _ := json.Marshal(struct {
		Source   string
		Token    string
		Complete bool
	}{source, token, true})
	if err = os.WriteFile(filepath.Join(stage, readyFile), ready, 0600); err != nil {
		return err
	}
	// 仅删除已校验的空目标目录；重命名失败时保留原目录并清理本次临时副本。
	if err = os.Remove(target); err != nil {
		return err
	}
	return os.Rename(stage, target)
}
func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode&0700|0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}
