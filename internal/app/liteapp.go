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
	bridge.SetActivityRecorder(store.RecordActive)
	app.RuntimeDiagnostics.SetNativeCaptureProvider(bridge.Snapshot)
	if app.LiteAppOptions.DLL == "" {
		return func() {}
	}
	removeSearch := func() {}
	if app.WSHub != nil {
		removeSearch = app.WSHub.RegisterLocalClient("native-liteapp", func() websocket.ClientStateBody {
			status := bridge.Snapshot()
			return websocket.ClientStateBody{
				PagePath:       "native:liteapp",
				Href:           liteapp.PageURL,
				APIReady:       status.SearchReady || status.CommentsReady || status.UserPageReady || status.DetailReady,
				APIProbeStatus: "deferred",
				Methods: map[string]bool{
					"finderSearch":           status.SearchReady,
					"finderGetCommentList":   status.CommentsReady,
					"finderUserPage":         status.UserPageReady,
					"finderGetCommentDetail": status.DetailReady,
				},
			}
		}, func(ctx context.Context, key string, body interface{}, timeout time.Duration) (json.RawMessage, error) {
			raw, err := liteAppCall(ctx, bridge, key, body, timeout)
			if errors.Is(err, liteapp.ErrSearchUnavailable) || errors.Is(err, liteapp.ErrCommentsUnavailable) || errors.Is(err, liteapp.ErrUserPageUnavailable) || errors.Is(err, liteapp.ErrDetailUnavailable) {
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
			record, err := store.PrepareDownload(request, time.Now())
			if err != nil {
				utils.Warn("[页面下载] 失败 | ID=%q | 页面视频数据不可用", request.RecordID)
				return err
			}
			info := liteapp.DownloadLogInfo{Title: record.Title, Format: record.FileFormat}
			if request.Action == "cover" {
				info.Format = "jpg"
			} else if record.MediaType == 2 || len(record.PictureURLs) > 0 {
				info.Format = "zip"
			}
			if request.OnPrepared != nil {
				request.OnPrepared(info)
			}
			return runLiteAppDownload(request, info, func() error {
				downloader := mcpserver.NewLocalVideoDownloader(mcpserver.VideoDownloaderDependencies{Config: app.Cfg, DownloadsDir: downloadsDir, Engine: app.GopeedService, OnProgress: request.OnProgress})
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
	utils.Info("LiteApp 原生采集已启动；连接、API 状态和当前视频显示在终端，采集明细写入日志文件")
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
