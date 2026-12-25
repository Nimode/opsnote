package cmd

import (
	"fmt"
	"github.com/certimate-go/certimate/internal/security"
	"github.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
)

// 收信故障时通过服务器控制台恢复；先停止对应实例。
func NewMFAResetCommand(pb core.App) *cobra.Command {
	return &cobra.Command{Use: "security-mfa-reset", Short: "关闭管理员验证器和邮件 MFA，并撤销全部管理员会话", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		if err := pb.RunInTransaction(func(tx core.App) error {
			if err := security.ResetFactors(tx); err != nil {
				return err
			}
			c, err := tx.FindCollectionByNameOrId(core.CollectionNameSuperusers)
			if err != nil {
				return err
			}
			c.MFA.Enabled = false
			c.OTP.Enabled = false
			if err := tx.Save(c); err != nil {
				return err
			}
			admins, err := tx.FindAllRecords(core.CollectionNameSuperusers)
			if err != nil {
				return err
			}
			for _, admin := range admins {
				admin.RefreshTokenKey()
				if err := tx.Save(admin); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		fmt.Println("管理员验证器和邮件 MFA 已关闭，旧会话已撤销；重启后使用当前账号密码及图形验证码登录。")
		return nil
	}}
}
