package cmd

import (
	"errors"
	"os"
	"sync"

	"github.com/pocketbase/pocketbase"
	pcmd "github.com/pocketbase/pocketbase/cmd"
	"github.com/spf13/cobra"
)

// startApp 保留 PocketBase 的引导和信号退出流程，并向调用方传递命令执行错误。
// 当前 PocketBase.Execute 会丢弃 Cobra 的执行错误，需在命令回调中记录。
func startApp(app *pocketbase.PocketBase) error {
	app.RootCmd.AddCommand(pcmd.NewSuperuserCommand(app), pcmd.NewServeCommand(app, false))
	selected, _, findErr := app.RootCmd.Find(os.Args[1:])
	if findErr != nil {
		return findErr
	}
	// 查询版本不应创建数据库，也不要求程序目录可写。
	if (selected.Name() == "version" || selected.Name() == "security-info") && !app.IsBootstrapped() {
		return app.RootCmd.Execute()
	}
	var mu sync.Mutex
	var commandErr error
	record := func(err error) error {
		if err != nil {
			mu.Lock()
			commandErr = errors.Join(commandErr, err)
			mu.Unlock()
		}
		return err
	}
	wrap := func(callback func(*cobra.Command, []string) error) func(*cobra.Command, []string) error {
		if callback == nil {
			return nil
		}
		return func(command *cobra.Command, args []string) error { return record(callback(command, args)) }
	}
	app.RootCmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return record(err) })
	var visit func(*cobra.Command)
	visit = func(command *cobra.Command) {
		command.Args = wrap(command.Args)
		command.PersistentPreRunE = wrap(command.PersistentPreRunE)
		command.PreRunE = wrap(command.PreRunE)
		command.RunE = wrap(command.RunE)
		command.PostRunE = wrap(command.PostRunE)
		command.PersistentPostRunE = wrap(command.PersistentPostRunE)
		for _, child := range command.Commands() {
			visit(child)
		}
	}
	visit(app.RootCmd)
	err := app.Execute()
	mu.Lock()
	defer mu.Unlock()
	return errors.Join(err, commandErr)
}
