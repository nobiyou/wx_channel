package app

import (
	"context"
	"time"

	json "github.com/json-iterator/go"

	"wx_channel/internal/api"
	"wx_channel/internal/liteapp"
	"wx_channel/internal/websocket"
)

func (app *App) exportLiteAppComments(ctx context.Context, request liteapp.PageDownload) error {
	target, err := liteapp.DecodeCommentTarget(request)
	if err != nil {
		return err
	}
	_, err = app.APIRouter.ExportFeedComments(ctx, api.ExportFeedCommentsRequest{ObjectID: target.ObjectID, NonceID: target.NonceID, Title: target.Title, Author: target.Author})
	return err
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

func liteAppFeedListRequest(body interface{}) (liteapp.UserPageRequest, error) {
	var request liteapp.UserPageRequest
	raw, err := json.Marshal(body)
	if err != nil {
		return request, err
	}
	err = json.Unmarshal(raw, &request)
	return request, err
}

func liteAppFeedProfileRequest(body interface{}) (liteapp.FeedProfileRequest, error) {
	var request liteapp.FeedProfileRequest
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
	case "key:channels:feed_list":
		request, err := liteAppFeedListRequest(body)
		if err != nil {
			return nil, err
		}
		raw, err := bridge.UserPage(ctx, request, timeout)
		return json.RawMessage(raw), err
	case "key:channels:feed_profile", "key:channels:shared_feed_profile", "key:channels:shared_feed_resolve":
		request, err := liteAppFeedProfileRequest(body)
		if err != nil {
			return nil, err
		}
		if request.ObjectID == "" {
			return nil, websocket.ErrNoReadyClient
		}
		raw, err := bridge.FeedProfile(ctx, request, timeout)
		return json.RawMessage(raw), err
	default:
		return nil, websocket.ErrNoReadyClient
	}
}
