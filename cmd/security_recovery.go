package cmd

import (
	"errors"
	"fmt"
	"github.com/certimate-go/certimate/internal/adminsetup"
	"github.com/certimate-go/certimate/internal/security"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"os"
)

func consolePassword(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("请在本机交互终端输入密码")
	}
	fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	defer clear(b)
	return string(b), err
}

func resetPassword(pb core.App, email, password string) error {
	if !adminsetup.Strong(password) {
		return errors.New(adminsetup.Policy)
	}
	return pb.RunInTransaction(func(tx core.App) error {
		r, err := tx.FindAuthRecordByEmail(core.CollectionNameSuperusers, adminsetup.Identity(email))
		if err != nil {
			return errors.New("未找到指定管理员")
		}
		if r.ValidatePassword(password) {
			return errors.New("请使用不同的新密码")
		}
		r.SetPassword(password)
		r.RefreshTokenKey()
		if err = tx.Save(r); err != nil {
			return err
		}
		if tx.HasTable("_opsnote_login_attempts") {
			if _, err = tx.NonconcurrentDB().NewQuery("DELETE FROM _opsnote_login_attempts WHERE account_id={:id}").Bind(dbx.Params{"id": r.Id}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}

func RegisterRecovery(root *cobra.Command, pb core.App) {
	root.AddCommand(&cobra.Command{Use: "security-setup-renew", Short: "为待初始化的新实例重新生成一次性凭证", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		if err := adminsetup.Issue(pb, security.KeyPath(pb), true); err != nil {
			return err
		}
		fmt.Println("初始化凭证已更新，有效期 15 分钟。文件位置", adminsetup.Path(security.KeyPath(pb)))
		return nil
	}})
	root.AddCommand(&cobra.Command{Use: "security-password-reset <管理员账号>", Short: "在本机终端重置指定管理员密码，保留第二因素", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		pass, err := consolePassword("请输入新的管理员密码 ")
		if err != nil {
			return err
		}
		again, err := consolePassword("请再次输入新密码 ")
		if err != nil || pass != again {
			return errors.New("两次输入不一致")
		}
		if err = resetPassword(pb, args[0], pass); err != nil {
			return err
		}
		pb.Logger().Info("本机已重置管理员密码", "account", adminsetup.Identity(args[0]))
		fmt.Println("密码已重置，旧会话已撤销，原第二因素保持有效。")
		return nil
	}})
	root.AddCommand(&cobra.Command{Use: "security-key-restore <恢复包.opsk>", Short: "在本机恢复与当前数据库匹配的主密钥，拒绝覆盖", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		info, err := os.Stat(args[0])
		if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
			return errors.New("无法读取恢复包或文件大小异常")
		}
		bundle, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		pass, err := consolePassword("请输入恢复包的独立密码 ")
		if err != nil {
			return err
		}
		if err = security.RestoreKey(pb, string(bundle), pass); err != nil {
			return err
		}
		fmt.Println("主密钥已恢复，请重启并核对原数据。")
		return nil
	}})
}
