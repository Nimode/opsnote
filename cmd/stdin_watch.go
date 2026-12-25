package cmd

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/certimate-go/certimate/internal/storage"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
)

// WatchStdin 在输入流关闭（例如桌面宿主进程退出）时触发一次优雅停机回调。
func WatchStdin(r io.Reader, onEOF func()) {
	if r == nil || onEOF == nil {
		return
	}
	go func() {
		_, _ = io.Copy(io.Discard, r)
		onEOF()
	}()
}

// ShutdownServeGracefully 关闭 HTTP 监听并触发 PocketBase 终结钩子，保证调度器与目录锁正常释放。
func ShutdownServeGracefully(pb *pocketbase.PocketBase, server *http.Server) {
	if server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = server.Shutdown(ctx)
		cancel()
	}
	if pb != nil {
		event := new(core.TerminateEvent)
		event.App = pb
		_ = pb.OnTerminate().Trigger(event, func(e *core.TerminateEvent) error {
			return e.App.ResetBootstrapState()
		})
	}
	storage.Close()
}
