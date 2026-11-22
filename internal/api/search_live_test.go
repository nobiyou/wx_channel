package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"wx_channel/internal/handlers"
	"wx_channel/internal/websocket"
)

func TestGetLiveFeedList(t *testing.T) {
	service := NewSearchService(nil)
	service.callAPI = func(key string, body interface{}, timeout time.Duration) ([]byte, error) {
		if key != "key:channels:live_feed_list" {
			t.Fatalf("expected key key:channels:live_feed_list, got %s", key)
		}
		feedBody, ok := body.(websocket.FeedListBody)
		if !ok || feedBody.Username != "test_author" {
			t.Fatalf("unexpected body: %+v", body)
		}
		return []byte(`{"errCode":0,"errMsg":"ok","data":{"object":[{"id":"101","liveInfo":{"liveId":"live_1","duration":3600}}]}}`), nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/channels/contact/live/list?username=test_author", nil)
	w := httptest.NewRecorder()

	service.GetLiveFeedList(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", w.Code)
	}

	var resp struct {
		Code int                    `json:"code"`
		Data map[string]interface{} `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	innerData, ok := resp.Data["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected data.data in response, got %+v", resp.Data)
	}
	objects, ok := innerData["object"].([]interface{})
	if !ok || len(objects) != 1 {
		t.Fatalf("expected 1 live replay, got %+v", innerData["object"])
	}
}

func TestGetLiveInteraction(t *testing.T) {
	handlers.ResetLiveInteraction()
	handlers.UpdateLiveInteraction(&handlers.LiveInteractionSnapshot{
		LiveID:      "live_999",
		Anchor:      "测试主播",
		Title:       "实时互动测试",
		Status:      "living",
		OnlineCount: 888,
		LikeCount:   6666,
		Messages: []handlers.LiveMessage{
			{ID: "msg_1", Type: "danmaku", Nickname: "观众1", Content: "弹幕测试"},
		},
	})

	service := NewSearchService(nil)
	// WebSocket caller 返回错误，触发回退到本地缓存
	service.callAPIContext = nil
	service.callAPI = nil

	req := httptest.NewRequest(http.MethodGet, "/api/channels/live/interaction", nil)
	w := httptest.NewRecorder()

	service.GetLiveInteraction(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", w.Code)
	}

	var resp struct {
		Code int                             `json:"code"`
		Data handlers.LiveInteractionSnapshot `json:"data"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if resp.Data.LiveID != "live_999" || resp.Data.OnlineCount != 888 {
		t.Fatalf("unexpected live data: %+v", resp.Data)
	}
	if len(resp.Data.Messages) != 1 || resp.Data.Messages[0].Content != "弹幕测试" {
		t.Fatalf("unexpected messages: %+v", resp.Data.Messages)
	}
}
