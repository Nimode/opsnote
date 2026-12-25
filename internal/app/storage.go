package app

import (
	"os"
	"slices"

	"github.com/certimate-go/certimate/internal/storage"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
)

// ConfigureStorage 在注册应用钩子和打开数据库前处理位置配置。
func ConfigureStorage() error {
	args := os.Args[1:]
	if slices.Contains(args, "version") || slices.Contains(args, "security-info") || slices.Contains(args, "--help") || slices.Contains(args, "-h") {
		return nil
	}
	pb := GetApp().(*pocketbase.PocketBase)
	root, err := storage.Open(pb.DataDir(), slices.Contains(args, "intercmd"))
	if err != nil {
		return err
	}
	if root != pb.DataDir() {
		rewritten := []string{os.Args[0]}
		for i := 1; i < len(os.Args); i++ {
			if os.Args[i] == "--dir" {
				i++
				continue
			}
			if len(os.Args[i]) >= 6 && os.Args[i][:6] == "--dir=" {
				continue
			}
			rewritten = append(rewritten, os.Args[i])
		}
		os.Args = append(rewritten, "--dir", root)
		next := pocketbase.NewWithConfig(pocketbase.Config{HideStartBanner: true})
		next.RootCmd.Flags().MarkHidden("encryptionEnv")
		next.RootCmd.Flags().MarkHidden("queryTimeout")
		instance = next
		pb = next
	}
	exclude := func(e *core.BackupEvent) error {
		e.Exclude = append(e.Exclude, ".opsnote-storage.json", ".opsnote-storage.lock", ".opsnote-storage-ready.json")
		return e.Next()
	}
	pb.OnBackupCreate().BindFunc(exclude)
	pb.OnBackupRestore().BindFunc(exclude)
	return nil
}
