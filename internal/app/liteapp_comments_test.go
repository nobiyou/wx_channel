package app

import (
	"context"
	json "github.com/json-iterator/go"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wx_channel/internal/config"
	"wx_channel/internal/liteapp"
	"wx_channel/internal/router"
	"wx_channel/internal/websocket"
)

func TestLiteAppCommentExportUsesExistingPaginationRepliesAndConfiguredDirectory(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{Port: 2125, DownloadsDir: dir}
	hub := websocket.NewHub()
	calls := 0
	remove := hub.RegisterLocalClient("comments-test", func() websocket.ClientStateBody {
		return websocket.ClientStateBody{APIReady: true, PagePath: "native:liteapp", APIProbeStatus: "deferred", Methods: map[string]bool{"finderGetCommentList": true}}
	}, func(ctx context.Context, key string, body interface{}, timeout time.Duration) (json.RawMessage, error) {
		request := body.(websocket.FeedCommentListBody)
		if key != "key:channels:fetch_feed_comment_list" || request.ObjectID != "18446744073709551615" {
			t.Error("existing comment request identity lost")
		}
		calls++
		if request.CommentID != "" {
			if request.CommentID != "18446744073709551614" {
				t.Error("wrong root comment")
			}
			return json.RawMessage(`{"errCode":0,"data":{"commentInfo":[{"commentId":"18446744073709551612","content":"二级回复"}],"lastBuffer":""}}`), nil
		}
		if request.NonceID != "nonce-exact" {
			t.Error("video nonce changed")
		}
		if request.NextMarker == "" {
			return json.RawMessage(`{"errCode":0,"data":{"commentInfo":[{"commentId":"18446744073709551614","content":"一级评论","expandCommentCount":1}],"countInfo":{"commentCount":3},"lastBuffer":"next%2B"}}`), nil
		}
		if request.NextMarker != "next%2B" {
			t.Error("pagination cursor changed")
		}
		return json.RawMessage(`{"errCode":0,"data":{"commentInfo":[{"commentId":"18446744073709551613","content":"下一页评论"}],"lastBuffer":""}}`), nil
	})
	defer remove()
	app := &App{Cfg: cfg, WSHub: hub, APIRouter: router.NewAPIRouter(cfg, hub, nil)}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := app.exportLiteAppComments(ctx, liteapp.PageDownload{Action: "comments", RecordID: "18446744073709551615", Raw: `{"id":"18446744073709551615","objectNonceId":"nonce-exact","contact":{"nickname":"作者"},"objectDesc":{"description":"当前视频"}}`})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Fatalf("API pages = %d, want top-level pages and replies", calls)
	}
	var exported []string
	if err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".json") {
			exported = append(exported, path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, path := range exported {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "一级评论") && strings.Contains(string(raw), "二级回复") && strings.Contains(string(raw), "下一页评论") {
			found = true
		}
	}
	if !found {
		t.Fatal("original exporter did not persist all comment levels under configured downloads")
	}
}

func TestLiteAppCommentRequestAcceptsLegacyHTTPAndCloudBodies(t *testing.T) {
	for _, body := range []any{websocket.FeedCommentListBody{ObjectID: "1", NonceID: "n", CommentID: "2", NextMarker: "cursor%2B"}, json.RawMessage(`{"object_id":"1","nonce_id":"n","comment_id":"2","next_marker":"cursor%2B"}`)} {
		request, err := liteAppCommentListRequest(body)
		if err != nil || request.ObjectID != "1" || request.CommentID != "2" || request.NextMarker != "cursor%2B" {
			t.Fatal("legacy comment request changed", err)
		}
	}
}

func TestLiteAppFeedListAndProfileRequests(t *testing.T) {
	for _, body := range []any{websocket.FeedListBody{Username: "user_a", NextMarker: "marker_a"}, json.RawMessage(`{"username":"user_a","next_marker":"marker_a"}`)} {
		req, err := liteAppFeedListRequest(body)
		if err != nil || req.Username != "user_a" || req.NextMarker != "marker_a" {
			t.Fatalf("feed list request decoding failed: %v, req: %+v", err, req)
		}
	}

	for _, body := range []any{websocket.FeedProfileBody{ObjectID: "obj_1", NonceID: "nonce_1"}, json.RawMessage(`{"object_id":"obj_1","nonce_id":"nonce_1"}`)} {
		req, err := liteAppFeedProfileRequest(body)
		if err != nil || req.ObjectID != "obj_1" || req.NonceID != "nonce_1" {
			t.Fatalf("feed profile request decoding failed: %v, req: %+v", err, req)
		}
	}
}
