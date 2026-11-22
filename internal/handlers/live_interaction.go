package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"wx_channel/internal/utils"

	"github.com/qtgolang/SunnyNet/SunnyNet"
)

// LiveMessage 单条直播互动消息 (弹幕/进房/点赞/打赏/关注/带货)
type LiveMessage struct {
	ID        string `json:"id,omitempty"`
	Type      string `json:"type"` // danmaku, enter, like, gift, follow, product, system
	Nickname  string `json:"nickname"`
	HeadURL   string `json:"headUrl,omitempty"`
	Content   string `json:"content,omitempty"`
	GiftName  string `json:"giftName,omitempty"`
	GiftCount int    `json:"giftCount,omitempty"`
	LikeCount int    `json:"likeCount,omitempty"`
	Timestamp int64  `json:"timestamp"`
}

// LiveInteractionSnapshot 直播实时互动与热度快照
type LiveInteractionSnapshot struct {
	LiveID       string                   `json:"liveId"`
	Anchor       string                   `json:"anchor"`
	Title        string                   `json:"title"`
	Status       string                   `json:"status"` // living, ended, unknown
	StreamURL    string                   `json:"streamUrl,omitempty"`
	OnlineCount  int                      `json:"onlineCount"`
	LikeCount    int                      `json:"likeCount"`
	ViewerCount  int                      `json:"viewerCount"`
	Heat         int                      `json:"heat"`
	ShareCount   int                      `json:"shareCount"`
	ProductCount int                      `json:"productCount"`
	GoodsList    []map[string]interface{} `json:"goodsList,omitempty"`
	Messages     []LiveMessage            `json:"messages,omitempty"`
	UpdatedAt    time.Time                `json:"updatedAt"`
}

var (
	liveStoreMu       sync.RWMutex
	liveLatestState   *LiveInteractionSnapshot
	liveMessageBuffer []LiveMessage
	liveMessageSeen   = make(map[string]struct{})
)

const maxLiveMessageBufferSize = 5000

// ResetLiveInteraction 重置直播状态（主要用于测试）
func ResetLiveInteraction() {
	liveStoreMu.Lock()
	defer liveStoreMu.Unlock()
	liveLatestState = nil
	liveMessageBuffer = nil
	liveMessageSeen = make(map[string]struct{})
}

// UpdateLiveInteraction 更新实时直播状态与追加互动消息
func UpdateLiveInteraction(snapshot *LiveInteractionSnapshot) {
	if snapshot == nil {
		return
	}
	liveStoreMu.Lock()
	defer liveStoreMu.Unlock()

	if snapshot.UpdatedAt.IsZero() {
		snapshot.UpdatedAt = time.Now()
	}

	isSameLive := liveLatestState != nil && (liveLatestState.LiveID == snapshot.LiveID ||
		(strings.HasPrefix(liveLatestState.LiveID, "live_") && !strings.HasPrefix(snapshot.LiveID, "live_") &&
			(snapshot.Anchor == liveLatestState.Anchor || liveLatestState.Anchor == "" || snapshot.Anchor == "")))

	if !isSameLive {
		liveMessageBuffer = make([]LiveMessage, 0, 500)
		liveMessageSeen = make(map[string]struct{})
	} else {
		// 保留并继承先前已捕获的有效统计与元数据，防止某次同步瞬时空缺覆盖有效值
		if snapshot.OnlineCount == 0 && liveLatestState.OnlineCount > 0 {
			snapshot.OnlineCount = liveLatestState.OnlineCount
		}
		if snapshot.LikeCount == 0 && liveLatestState.LikeCount > 0 {
			snapshot.LikeCount = liveLatestState.LikeCount
		}
		if snapshot.ViewerCount == 0 && liveLatestState.ViewerCount > 0 {
			snapshot.ViewerCount = liveLatestState.ViewerCount
		}
		if snapshot.Heat == 0 && liveLatestState.Heat > 0 {
			snapshot.Heat = liveLatestState.Heat
		}
		if snapshot.ShareCount == 0 && liveLatestState.ShareCount > 0 {
			snapshot.ShareCount = liveLatestState.ShareCount
		}
		if snapshot.ProductCount == 0 && liveLatestState.ProductCount > 0 {
			snapshot.ProductCount = liveLatestState.ProductCount
		}
		if snapshot.Anchor == "" && liveLatestState.Anchor != "" {
			snapshot.Anchor = liveLatestState.Anchor
		}
		if snapshot.Title == "" && liveLatestState.Title != "" {
			snapshot.Title = liveLatestState.Title
		}
		if snapshot.StreamURL == "" && liveLatestState.StreamURL != "" {
			snapshot.StreamURL = liveLatestState.StreamURL
		}
		if len(snapshot.GoodsList) == 0 && len(liveLatestState.GoodsList) > 0 {
			snapshot.GoodsList = liveLatestState.GoodsList
		}
	}

	if snapshot.ViewerCount == 0 && snapshot.OnlineCount > 0 {
		snapshot.ViewerCount = snapshot.OnlineCount
	}
	if snapshot.OnlineCount == 0 && snapshot.ViewerCount > 0 {
		snapshot.OnlineCount = snapshot.ViewerCount
	}

	// 记录并去重消息
	for _, msg := range snapshot.Messages {
		if msg.ID != "" {
			if _, exists := liveMessageSeen[msg.ID]; exists {
				continue
			}
			liveMessageSeen[msg.ID] = struct{}{}
		}
		liveMessageBuffer = append(liveMessageBuffer, msg)
	}

	// 保持最大缓冲区
	if len(liveMessageBuffer) > maxLiveMessageBufferSize {
		excess := len(liveMessageBuffer) - maxLiveMessageBufferSize
		liveMessageBuffer = liveMessageBuffer[excess:]
	}

	snapshotCopy := *snapshot
	snapshotCopy.Messages = make([]LiveMessage, len(liveMessageBuffer))
	copy(snapshotCopy.Messages, liveMessageBuffer)
	liveLatestState = &snapshotCopy
}

// GetLatestLiveInteraction 获取最新直播状态与互动消息
func GetLatestLiveInteraction() *LiveInteractionSnapshot {
	liveStoreMu.RLock()
	defer liveStoreMu.RUnlock()
	if liveLatestState == nil {
		return nil
	}
	res := *liveLatestState
	res.Messages = make([]LiveMessage, len(liveMessageBuffer))
	copy(res.Messages, liveMessageBuffer)
	return &res
}

// HandleLiveInteraction 处理来自 live.js 前端的直播互动数据同步请求
func (h *UploadHandler) HandleLiveInteraction(conn *SunnyNet.HttpConn) bool {
	if conn == nil || conn.Request == nil || conn.Request.URL == nil || conn.Request.URL.Path != "/__wx_channels_api/live_interaction" {
		return false
	}

	cfg := h.getConfig()
	if cfg != nil && cfg.SecretToken != "" && conn.Request.Header.Get("X-Local-Auth") != cfg.SecretToken {
		conn.StopRequest(http.StatusUnauthorized, `{"success":false,"error":"unauthorized"}`, jsonHeaders())
		return true
	}

	if conn.Request.Method == http.MethodGet {
		state := GetLatestLiveInteraction()
		if state == nil {
			h.sendJSONResponse(conn, http.StatusOK, map[string]interface{}{
				"success": true,
				"data":    nil,
				"message": "尚未捕获到正在进行的直播数据",
			})
			return true
		}
		h.sendJSONResponse(conn, http.StatusOK, map[string]interface{}{
			"success": true,
			"data":    state,
		})
		return true
	}

	if conn.Request.Method == http.MethodPost {
		if conn.Request.Body == nil {
			h.sendErrorResponse(conn, http.ErrBodyNotAllowed)
			return true
		}
		var snapshot LiveInteractionSnapshot
		if err := json.NewDecoder(conn.Request.Body).Decode(&snapshot); err != nil {
			h.sendErrorResponse(conn, err)
			return true
		}
		_ = conn.Request.Body.Close()

		UpdateLiveInteraction(&snapshot)
		utils.Info("[直播互动] 收到状态同步: 场次=%s 观看=%d 点赞=%d 热度=%d 在线=%d 分享=%d 带货=%d 消息增量=%d",
			snapshot.LiveID, snapshot.ViewerCount, snapshot.LikeCount, snapshot.Heat, snapshot.OnlineCount, snapshot.ShareCount, snapshot.ProductCount, len(snapshot.Messages))

		h.sendJSONResponse(conn, http.StatusOK, map[string]interface{}{
			"success": true,
			"message": "ok",
		})
		return true
	}

	h.sendErrorResponse(conn, http.ErrNotSupported)
	return true
}
