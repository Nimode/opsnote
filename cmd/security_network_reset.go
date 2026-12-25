package cmd

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
)

// 通过服务器控制台恢复管理入口；存储锁要求先停止正在运行的服务。
func NewNetworkResetCommand(pb core.App) *cobra.Command {
	return &cobra.Command{Use: "security-network-reset", Short: "关闭 IP 白名单并清空可信代理配置", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		r, err := pb.FindFirstRecordByData("settings", "name", "securityNetwork")
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if r != nil {
			if err := pb.Delete(r); err != nil {
				return err
			}
		}
		fmt.Println("IP 白名单和可信代理配置已重置；重启服务后生效。")
		return nil
	}}
}
