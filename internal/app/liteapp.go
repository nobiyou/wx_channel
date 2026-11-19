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
			return websocket.ClientStateBody{PagePath: "native:liteapp", Href: liteapp.PageURL, APIReady: bridge.Snapshot().SearchReady, APIProbeStatus: "deferred", Methods: map[string]bool{"finderSearch": true}}
		}, func(ctx context.Context, key string, body interface{}, timeout time.Duration) (json.RawMessage, error) {
			if key != "key:channels:contact_list" {
				return nil, errors.New("unsupported LiteApp API request")
			}
			request, err := liteAppSearchRequest(body)
			if err != nil {
				return nil, err
			}
			raw, err := bridge.Search(ctx, request, timeout)
			if errors.Is(err, liteapp.ErrSearchUnavailable) {
				return nil, fmt.Errorf("%w: native LiteApp search unavailable", websocket.ErrNoReadyClient)
			}
			return json.RawMessage(raw), err
		})
	}
	if downloadsDir, err := app.Cfg.GetResolvedDownloadsDir(); err == nil {
		downloader := mcpserver.NewLocalVideoDownloader(mcpserver.VideoDownloaderDependencies{Config: app.Cfg, DownloadsDir: downloadsDir, Engine: app.GopeedService})
		bridge.SetPageDownloader(func(ctx context.Context, request liteapp.PageDownload) error {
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
