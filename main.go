package main

import (
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/plugins/migratecmd"
	"github.com/pocketbase/pocketbase/tools/hook"

	"github.com/certimate-go/certimate/cmd"
	"github.com/certimate-go/certimate/internal/app"
	"github.com/certimate-go/certimate/internal/assets"
	"github.com/certimate-go/certimate/internal/rest/routes"
	"github.com/certimate-go/certimate/internal/scheduler"
	"github.com/certimate-go/certimate/internal/security"
	"github.com/certimate-go/certimate/internal/settings"
	"github.com/certimate-go/certimate/internal/storage"
	"github.com/certimate-go/certimate/internal/workflow"
	"github.com/certimate-go/certimate/ui"

	_ "github.com/certimate-go/certimate/migrations"
)

func main() {
	if err := app.ConfigureStorage(); err != nil {
		slog.Error("存储位置初始化失败", "error", err)
		os.Exit(1)
	}
	defer storage.Close()
	pb := app.GetApp().(*pocketbase.PocketBase)
	if len(os.Args) < 2 {
		slog.Error("[CERTIMATE] missing exec args, maybe you forgot the 'serve' command?")
		os.Exit(1)
		return
	}

	migratecmd.MustRegister(pb, pb.RootCmd, migratecmd.Config{
		Automigrate: strings.HasPrefix(os.Args[0], os.TempDir()),
	})

	// 注册台账扩展（网址密码加解密钩子）
	assets.Setup()
	if slices.Contains(os.Args[1:], "intercmd") {
		security.Bind(pb)
	}
	security.BindAuth(pb)

	pb.RootCmd.AddCommand(cmd.NewInternalCommand(pb))
	pb.RootCmd.AddCommand(cmd.NewVersionCommand(pb))
	pb.RootCmd.AddCommand(cmd.NewSecurityInfoCommand())
	pb.RootCmd.AddCommand(cmd.NewNetworkResetCommand(pb))
	pb.RootCmd.AddCommand(cmd.NewMFAResetCommand(pb))
	cmd.RegisterRecovery(pb.RootCmd, pb)
	pb.RootCmd.AddCommand(cmd.NewWinscCommand(pb))
	var watchStdin bool
	pb.RootCmd.PersistentFlags().BoolVar(&watchStdin, "watch-stdin", false, "Exit gracefully when stdin is closed")
	_ = pb.RootCmd.PersistentFlags().MarkHidden("watch-stdin")

	isServeCmd := slices.Contains(os.Args[1:], "serve")

	if isServeCmd {
		pb.OnServe().Bind(&hook.Handler[*core.ServeEvent]{
			Func: func(e *core.ServeEvent) error {
				e.Router.
					GET("/{path...}", apis.Static(ui.DistDirFS, false)).
					Bind(apis.Gzip())
				return e.Next()
			},
			Priority: 999,
		})

		pb.OnServe().BindFunc(func(e *core.ServeEvent) error {
			security.Bind(pb)
			if err := security.Initialize(pb); err != nil {
				return err
			}
			if err := security.ConfigureAuthentication(pb); err != nil {
				return err
			}
			settings.Setup()
			scheduler.Setup()
			workflow.Setup()
			routes.BindRouter(e.Router)

			if err := e.Next(); err != nil {
				return err
			}

			slog.Info("[CERTIMATE] Serving on " + e.Server.Addr)
			if watchStdin {
				cmd.WatchStdin(os.Stdin, func() {
					slog.Info("[CERTIMATE] Stdin closed, shutting down gracefully ...")
					cmd.ShutdownServeGracefully(pb, e.Server)
					os.Exit(0)
				})
			}
			go func() {
				if err := scheduler.CatchUpBackup(pb, time.Now().In(app.SchedulerLocation())); err != nil {
					app.GetLogger().Error("自动备份补做检查失败", "error", err)
				}
			}()
			return nil
		})

		pb.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
			if pb.IsBootstrapped() {
				workflow.Teardown()
			}

			return e.Next()
		})
	}

	if err := cmd.Serve(pb); err != nil {
		if isServeCmd {
			slog.Error("[CERTIMATE] Serve failed.", slog.Any("error", err))
		} else {
			slog.Error("[CERTIMATE] Start failed.", slog.Any("error", err))
		}
		os.Exit(1)
	}
}
