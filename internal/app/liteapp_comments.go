package app

import (
	"context"
	"time"

	json "github.com/json-iterator/go"

	"wx_channel/internal/api"
	"wx_channel/internal/liteapp"
	"wx_channel/internal/utils"
	"wx_channel/internal/websocket"
)

func (app *App) exportLiteAppComments(ctx context.Context, request liteapp.PageDownload) error {
	target, err := liteapp.DecodeCommentTarget(request)
	if err != nil {
		return err
	}
	result, err := app.APIRouter.ExportFeedComments(ctx, api.ExportFeedCommentsRequest{ObjectID: target.ObjectID, NonceID: target.NonceID, Title: target.Title, Author: target.Author})
	if err != nil {
		return err
	}
	utils.Info("💬 评论已保存：%s（一级 %d，回复 %d，数据文件 %d 个）", result.RelativePath, result.TopLevelCount, result.ReplyCount, result.FileCount)
	return nil
}

func liteAppCommentListRequest(body interface{}) (liteapp.CommentListRequest, error) {
	var request liteapp.CommentListRequest
	raw, err := json.Marshal(body)
	if err != nil {
		return request, err
	}
	err = json.Unmarshal(raw, &request)
	return request, err
}

func liteAppCall(ctx context.Context, bridge *liteapp.Bridge, key string, body interface{}, timeout time.Duration) (json.RawMessage, error) {
	switch key {
	case "key:channels:contact_list":
		request, err := liteAppSearchRequest(body)
		if err != nil {
			return nil, err
		}
		raw, err := bridge.Search(ctx, request, timeout)
		return json.RawMessage(raw), err
	case "key:channels:fetch_feed_comment_list":
		request, err := liteAppCommentListRequest(body)
		if err != nil {
			return nil, err
		}
		raw, err := bridge.CommentList(ctx, request, timeout)
		return json.RawMessage(raw), err
	default:
		return nil, websocket.ErrNoReadyClient
	}
}
