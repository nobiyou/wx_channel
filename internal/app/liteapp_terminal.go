package app

import (
	"context"
	"errors"
	"time"

	"wx_channel/internal/liteapp"
	"wx_channel/internal/utils"
)

// One app-owned result per admitted page operation. Raw selections, URLs and
// error text can contain media credentials, so they never enter this summary.
func runLiteAppDownload(request liteapp.PageDownload, info liteapp.DownloadLogInfo, download func() error) error {
	kind := "视频"
	if request.Action == "cover" {
		kind = "封面"
	}
	utils.Info("[页面下载] 开始 | %s | %s | ID=%q", kind, info, request.RecordID)
	started := time.Now()
	err := download()
	elapsed := time.Since(started).Round(time.Millisecond)
	switch {
	case err == nil:
		utils.Info("[页面下载] 完成 | %s | %s | ID=%q | 耗时 %s", kind, info, request.RecordID, elapsed)
	case errors.Is(err, context.Canceled):
		utils.Info("[页面下载] 已取消 | %s | %s | ID=%q", kind, info, request.RecordID)
	case errors.Is(err, context.DeadlineExceeded):
		utils.Warn("[页面下载] 失败 | %s | %s | ID=%q | 请求超时", kind, info, request.RecordID)
	default:
		utils.Warn("[页面下载] 失败 | %s | %s | ID=%q | 请查看页面下载回执", kind, info, request.RecordID)
	}
	return err
}
