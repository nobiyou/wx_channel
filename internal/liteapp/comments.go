package liteapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var ErrCommentsUnavailable = errors.New("LiteApp comment API is unavailable")

type CommentListRequest struct {
	ObjectID   string `json:"object_id"`
	NonceID    string `json:"nonce_id"`
	CommentID  string `json:"comment_id"`
	NextMarker string `json:"next_marker"`
}

func (r CommentListRequest) valid() bool {
	return r.ObjectID != "" && len(r.ObjectID) <= 200 && (r.NonceID != "" || r.CommentID != "") && len(r.NonceID) <= 512 && len(r.CommentID) <= 200 && len(r.NextMarker) <= 8192
}

func (b *Bridge) CommentList(ctx context.Context, request CommentListRequest, timeout time.Duration) (json.RawMessage, error) {
	if !request.valid() {
		return nil, errors.New("invalid LiteApp comment request")
	}
	return b.callPageAPI(ctx, searchCommand{Comments: &request}, timeout)
}

type CommentTarget struct{ ObjectID, NonceID, Title, Author string }

// DecodeCommentTarget uses only the exact page click, never a preloaded record.
func DecodeCommentTarget(request PageDownload) (CommentTarget, error) {
	var feed struct {
		ID         string `json:"id"`
		NonceID    string `json:"objectNonceId"`
		ObjectDesc struct {
			Description string `json:"description"`
		} `json:"objectDesc"`
		Contact struct {
			Nickname string `json:"nickname"`
		} `json:"contact"`
	}
	if request.Action != "comments" || len(request.Raw) > 65536 || json.Unmarshal([]byte(request.Raw), &feed) != nil || feed.ID == "" || len(feed.ID) > 32 || feed.ID != request.RecordID || strings.IndexFunc(feed.ID, func(r rune) bool { return r < '0' || r > '9' }) >= 0 || feed.NonceID == "" || len(feed.NonceID) > 512 {
		return CommentTarget{}, errors.New("LiteApp comment target is incomplete or no longer matches the page")
	}
	if request.SourceURL != "" {
		if _, err := finderPageURL(request.SourceURL); err != nil {
			return CommentTarget{}, err
		}
	}
	return CommentTarget{feed.ID, feed.NonceID, feed.ObjectDesc.Description, feed.Contact.Nickname}, nil
}
