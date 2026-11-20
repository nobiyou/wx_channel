package api

import (
	"context"
	"errors"
	"time"

	"wx_channel/internal/utils"
)

type commentProgressThrottle struct {
	last CommentExportProgress
	at   time.Time
}

func (t *commentProgressThrottle) report(progress CommentExportProgress, now time.Time) bool {
	if progress == t.last || (!t.at.IsZero() && progress.Stage == t.last.Stage && now.Sub(t.at) < 5*time.Second) {
		return false
	}
	t.last, t.at = progress, now
	return true
}

func logCommentProgress(progress CommentExportProgress) {
	stage := "获取一级评论"
	switch progress.Stage {
	case "replies":
		stage = "获取回复"
	case "saving":
		stage = "保存文件"
	}
	utils.Info("[评论导出] %s | 一级 %d 条 | 回复 %d 条 | 已完成回复串 %d/%d",
		stage, progress.TopLevelCount, progress.ReplyCount, progress.CompletedReplies, progress.TotalReplies)
}

func logCommentExportResult(request ExportFeedCommentsRequest, progress CommentExportProgress, result *ExportFeedCommentsResult, err error) {
	if err == nil && result != nil {
		utils.Info("[评论导出] 完成 | ID=%q | 视频=%q | 一级 %d 条 | 回复 %d 条 | 数据文件 %d 个 | 文件=%q",
			terminalLogText(request.ObjectID, 100), terminalLogText(request.Title, 160), result.TopLevelCount, result.ReplyCount, result.FileCount, terminalLogText(result.RelativePath, 300))
		return
	}
	reason := "请求或文件保存失败，请查看导出状态"
	switch {
	case errors.Is(err, context.Canceled):
		reason = "已取消"
	case errors.Is(err, context.DeadlineExceeded):
		reason = "请求超时"
	case isClientUnavailableError(err):
		reason = "评论 API 能力未就绪或已失效"
	}
	utils.Warn("[评论导出] 失败 | ID=%q | 视频=%q | 一级 %d 条 | 回复 %d 条 | 原因=%s",
		terminalLogText(request.ObjectID, 100), terminalLogText(request.Title, 160), progress.TopLevelCount, progress.ReplyCount, reason)
}

func terminalLogText(value string, limit int) string {
	count := 0
	for at := range value {
		if count == limit {
			return value[:at] + "…"
		}
		count++
	}
	return value
}
