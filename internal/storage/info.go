package storage

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/pocketbase/pocketbase/core"
)

type Usage struct {
	Bytes    uint64 `json:"bytes"`
	Files    int    `json:"files"`
	Complete bool   `json:"complete"`
}
type Item struct {
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Usage  Usage  `json:"usage"`
	Remote bool   `json:"remote"`
}
type Info struct {
	Current            string `json:"current"`
	Anchor             string `json:"anchor"`
	Pending            string `json:"pending"`
	Free               uint64 `json:"free"`
	Total              uint64 `json:"total"`
	Usage              Usage  `json:"usage"`
	Items              []Item `json:"items"`
	ScannedAt          string `json:"scannedAt"`
	Warning            string `json:"warning,omitempty"`
	LastError          string `json:"lastError,omitempty"`
	OfflineRestoreOnly bool   `json:"offlineRestoreOnly"`
}

func Scan(ctx context.Context, root string, max int) (Usage, error) {
	u := Usage{Complete: true}
	count := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		count++
		if max > 0 && count > max {
			return fmt.Errorf("目录条目较多，占用统计未完成")
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		s, err := d.Info()
		if err != nil {
			return err
		}
		if s.Mode().IsRegular() {
			u.Bytes += uint64(s.Size())
			u.Files++
		}
		return nil
	})
	if err != nil {
		u.Complete = false
	}
	return u, err
}
func Inspect(ctx context.Context, pb core.App) (Info, error) {
	root := pb.DataDir()
	p, err := GetPlan(root)
	if err != nil {
		return Info{}, err
	}
	info := Info{Current: root, Anchor: Anchor(root), Pending: p.Pending, LastError: p.LastError, ScannedAt: time.Now().UTC().Format(time.RFC3339), OfflineRestoreOnly: runtime.GOOS == "windows"}
	info.Free, info.Total, err = diskSpace(root)
	if err != nil {
		return info, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	info.Usage, err = Scan(ctx, root, 100000)
	if err != nil {
		info.Warning = err.Error()
	}
	for _, kind := range []string{"database", "logs", "backups", "storage", "temporary"} {
		path := filepath.Join(root, map[string]string{"database": "data.db", "logs": "auxiliary.db", "backups": core.LocalBackupsDirName, "storage": core.LocalStorageDirName, "temporary": core.LocalTempDirName}[kind])
		item := Item{Kind: kind, Path: path}
		item.Usage, err = Scan(ctx, path, 100000)
		if err != nil {
			info.Warning = err.Error()
		}
		if kind == "database" || kind == "logs" {
			for _, suffix := range []string{"-wal", "-shm"} {
				if s, e := os.Stat(path + suffix); e == nil {
					item.Usage.Bytes += uint64(s.Size())
					item.Usage.Files++
				}
			}
		}
		if kind == "backups" {
			item.Remote = pb.Settings().Backups.S3.Enabled
		}
		if kind == "storage" {
			item.Remote = pb.Settings().S3.Enabled
		}
		info.Items = append(info.Items, item)
	}
	return info, nil
}
