package app

import (
	"context"

	"wx_channel/internal/liteapp"
	"wx_channel/internal/utils"
)

func (app *App) startNativeCapture(parent context.Context) func() {
	bridge := liteapp.New(app.LiteAppOptions, liteapp.NewStore().Accept)
	app.RuntimeDiagnostics.SetNativeCaptureProvider(bridge.Snapshot)
	if app.LiteAppOptions.Python == "" {
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := bridge.Run(ctx); err != nil {
			utils.Warn("LiteApp 采集停止: %v", err)
		}
	}()
	utils.Info("LiteApp 采集已启用；接口返回的视频可在助手浏览记录中选择下载（可能包含预加载内容）")
	return func() { cancel(); <-done }
}
