package app

import (
	"context"
	"time"

	"wx_channel/internal/liteapp"
	mcpserver "wx_channel/internal/mcp"
	"wx_channel/internal/utils"
)

func (app *App) startNativeCapture(parent context.Context) func() {
	store := liteapp.NewStore()
	bridge := liteapp.New(app.LiteAppOptions, store.Accept)
	app.RuntimeDiagnostics.SetNativeCaptureProvider(bridge.Snapshot)
	if app.LiteAppOptions.Python == "" {
		return func() {}
	}
	if downloadsDir, err := app.Cfg.GetResolvedDownloadsDir(); err == nil {
		downloader := mcpserver.NewLocalVideoDownloader(mcpserver.VideoDownloaderDependencies{Config: app.Cfg, DownloadsDir: downloadsDir, Engine: app.GopeedService})
		bridge.SetPageDownloader(func(ctx context.Context, request liteapp.PageDownload) error {
			if err := store.PrepareDownload(request.RecordID, request.Raw, time.Now()); err != nil {
				return err
			}
			_, err := downloader.Download(ctx, mcpserver.VideoDownloadRequest{RecordID: request.RecordID})
			return err
		})
	} else {
		utils.Warn("LiteApp 页面下载按钮未启用：下载目录不可用")
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := bridge.Run(ctx); err != nil {
			utils.Warn("LiteApp 采集停止: %v", err)
		}
	}()
	utils.Info("LiteApp 采集和页面下载已启用；页面按钮按点击时的活动视频下载，浏览列表可能包含预加载内容")
	return func() { cancel(); <-done }
}
