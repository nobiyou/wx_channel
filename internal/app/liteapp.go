package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	json "github.com/json-iterator/go"
	"wx_channel/internal/liteapp"
	mcpserver "wx_channel/internal/mcp"
	"wx_channel/internal/utils"
	"wx_channel/internal/websocket"
)

func (app *App) startNativeCapture(parent context.Context) func() {
	store := liteapp.NewStore()
	bridge := liteapp.New(app.LiteAppOptions, store.Accept)
	app.RuntimeDiagnostics.SetNativeCaptureProvider(bridge.Snapshot)
	if app.LiteAppOptions.DLL == "" {
		return func() {}
	}
	removeSearch := func() {}
	if app.WSHub != nil {
		removeSearch = app.WSHub.RegisterLocalClient("native-liteapp", func() websocket.ClientStateBody {
			status := bridge.Snapshot()
			return websocket.ClientStateBody{PagePath: "native:liteapp", Href: liteapp.PageURL, APIReady: status.SearchReady || status.CommentsReady, APIProbeStatus: "deferred", Methods: map[string]bool{"finderSearch": status.SearchReady, "finderGetCommentList": status.CommentsReady}}
		}, func(ctx context.Context, key string, body interface{}, timeout time.Duration) (json.RawMessage, error) {
			raw, err := liteAppCall(ctx, bridge, key, body, timeout)
			if errors.Is(err, liteapp.ErrSearchUnavailable) || errors.Is(err, liteapp.ErrCommentsUnavailable) {
				return nil, fmt.Errorf("%w: native LiteApp API unavailable", websocket.ErrNoReadyClient)
			}
			return json.RawMessage(raw), err
		})
	}
	if downloadsDir, err := app.Cfg.GetResolvedDownloadsDir(); err == nil {
		bridge.SetPageDownloader(func(ctx context.Context, request liteapp.PageDownload) error {
			if request.Action == "comments" {
				return app.exportLiteAppComments(ctx, request)
			}
			return runLiteAppDownload(request, func() error {
				downloader := mcpserver.NewLocalVideoDownloader(mcpserver.VideoDownloaderDependencies{Config: app.Cfg, DownloadsDir: downloadsDir, Engine: app.GopeedService, OnProgress: request.OnProgress})
				record, err := store.PrepareDownload(request, time.Now())
				if err != nil {
					return err
				}
				if request.Action == "cover" {
					return downloader.DownloadCover(ctx, *record, request.ForceRedownload)
				}
				_, err = downloader.DownloadCaptured(ctx, *record, request.ForceRedownload)
				return err
			})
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
	utils.Info("LiteApp 原生采集已启动；连接和 API 状态变化显示在终端，浏览明细写入日志文件")
	return func() { removeSearch(); cancel(); <-done }
}

// HTTP/MCP pass SearchContactBody; the cloud connector forwards raw JSON.
// Decode both at the app adapter without duplicating any search behavior.
func liteAppSearchRequest(body interface{}) (liteapp.SearchRequest, error) {
	var request liteapp.SearchRequest
	raw, err := json.Marshal(body)
	if err != nil || json.Unmarshal(raw, &request) != nil {
		return request, errors.New("invalid LiteApp search request body")
	}
	return request, nil
}
