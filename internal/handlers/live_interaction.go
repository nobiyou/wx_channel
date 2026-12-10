package handlers

import (
	"encoding/json"
	"fmt"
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
	Formatted string `json:"formatted,omitempty"`
}

// LiveInteractionSnapshot 直播实时互动与热度快照
type LiveInteractionSnapshot struct {
	LiveID       string                   `json:"liveId"`
	Anchor       string                   `json:"anchor"`
	Title        string                   `json:"title"`
	Status       string                   `json:"status"` // living, ended, unknown
	StreamURL    string                   `json:"streamUrl,omitempty"`
	OnlineCount    int                      `json:"onlineCount"`
	LikeCount      int                      `json:"likeCount"`
	RecommendCount int                      `json:"recommendCount"`
	ViewerCount    int                      `json:"viewerCount"`
	Heat         int                      `json:"heat"`
	ShareCount   int                      `json:"shareCount"`
	ProductCount int                      `json:"productCount"`
	GoodsList    []map[string]interface{} `json:"goodsList,omitempty"`
	Messages     []LiveMessage            `json:"messages,omitempty"`
	UpdatedAt    time.Time                `json:"updatedAt"`
}

type recentCommentRecord struct {
	nickname string
	seenAt   time.Time
}

var (
	liveStoreMu       sync.RWMutex
	liveLatestState   *LiveInteractionSnapshot
	liveMessageBuffer []LiveMessage
	liveMessageSeen   = make(map[string]struct{})
	recentComments    = make(map[string]recentCommentRecord)
	recentEnters      = make(map[string]time.Time)
	recentLikes       = make(map[string]time.Time)
	recentGifts       = make(map[string]time.Time)
	lastAPIMsgTime    time.Time

	lastStatsMu        sync.Mutex
	lastStatsLiveID    string
	lastStatsViewer    int
	lastStatsLike      int
	lastStatsRecommend int
	lastStatsHeat      int
	lastStatsOnline    int
	lastStatsShare     int
	lastStatsProduct   int
	lastStatsTime      time.Time
)

const maxLiveMessageBufferSize = 5000

// ResetLiveInteraction 重置直播状态（主要用于测试）
func ResetLiveInteraction() {
	liveStoreMu.Lock()
	defer liveStoreMu.Unlock()
	liveLatestState = nil
	liveMessageBuffer = nil
	liveMessageSeen = make(map[string]struct{})
	recentComments = make(map[string]recentCommentRecord)
	recentEnters = make(map[string]time.Time)
	recentLikes = make(map[string]time.Time)
	recentGifts = make(map[string]time.Time)
	lastAPIMsgTime = time.Time{}

	lastStatsMu.Lock()
	lastStatsLiveID = ""
	lastStatsViewer = 0
	lastStatsLike = 0
	lastStatsRecommend = 0
	lastStatsHeat = 0
	lastStatsOnline = 0
	lastStatsShare = 0
	lastStatsProduct = 0
	lastStatsTime = time.Time{}
	lastStatsMu.Unlock()
}

// FormatLiveMessageText 将单条互动消息转换为标准文本描述（例如 "某某某 评论: 太帅了" 或 "某某某 送了 爱心礼物"）
func FormatLiveMessageText(msg *LiveMessage) string {
	nick := strings.TrimSpace(msg.Nickname)
	if nick == "" {
		nick = "观众"
	}
	content := strings.TrimSpace(msg.Content)
	giftName := strings.TrimSpace(msg.GiftName)

	switch msg.Type {
	case "danmaku", "comment":
		if content != "" {
			return fmt.Sprintf("%s 评论: %s", nick, content)
		}
		return fmt.Sprintf("%s 发送了弹幕", nick)

	case "gift":
		countStr := ""
		if msg.GiftCount > 1 {
			countStr = fmt.Sprintf(" x%d", msg.GiftCount)
		}
		if giftName != "" {
			return fmt.Sprintf("%s 送了 %s%s", nick, giftName, countStr)
		}
		if content != "" {
			return fmt.Sprintf("%s %s", nick, content)
		}
		return fmt.Sprintf("%s 送了礼物%s", nick, countStr)

	case "like":
		if msg.LikeCount > 1 {
			return fmt.Sprintf("%s 赞了直播 %d 次", nick, msg.LikeCount)
		}
		if content != "" && !strings.Contains(content, "赞") {
			return fmt.Sprintf("%s %s", nick, content)
		}
		return fmt.Sprintf("%s 赞了直播", nick)

	case "enter":
		if content != "" && (strings.Contains(content, "进") || strings.Contains(content, "来")) {
			return fmt.Sprintf("%s %s", nick, content)
		}
		return fmt.Sprintf("%s 进入了直播间", nick)

	case "reserve":
		if content != "" {
			return fmt.Sprintf("%s %s", nick, content)
		}
		return fmt.Sprintf("%s 预约了下一场直播", nick)

	case "follow":
		return fmt.Sprintf("%s 关注了主播", nick)

	case "share":
		return fmt.Sprintf("%s 分享了直播间", nick)

	case "product":
		if content != "" {
			return fmt.Sprintf("%s %s", nick, content)
		}
		return fmt.Sprintf("%s 正在查看商品", nick)

	default:
		if content != "" {
			return fmt.Sprintf("%s: %s", nick, content)
		}
		return fmt.Sprintf("%s 参与了互动", nick)
	}
}

// FormatLiveMessageLog 格式化为带有分类前缀的控制台日志输出
func FormatLiveMessageLog(msg *LiveMessage) string {
	nick := strings.TrimSpace(msg.Nickname)
	if nick == "" {
		nick = "观众"
	}
	content := strings.TrimSpace(msg.Content)
	giftName := strings.TrimSpace(msg.GiftName)

	switch msg.Type {
	case "danmaku", "comment":
		if content != "" {
			return fmt.Sprintf("[直播互动] [评论] %s: %s", nick, content)
		}
		return fmt.Sprintf("[直播互动] [评论] %s 发送了弹幕", nick)

	case "gift":
		countStr := ""
		if msg.GiftCount > 1 {
			countStr = fmt.Sprintf(" x%d", msg.GiftCount)
		}
		if giftName != "" {
			return fmt.Sprintf("[直播互动] [礼物] %s 送了 %s%s", nick, giftName, countStr)
		}
		if content != "" {
			return fmt.Sprintf("[直播互动] [礼物] %s %s", nick, content)
		}
		return fmt.Sprintf("[直播互动] [礼物] %s 送了礼物%s", nick, countStr)

	case "like":
		if msg.LikeCount > 1 {
			return fmt.Sprintf("[直播互动] [点赞] %s 赞了直播 %d 次", nick, msg.LikeCount)
		}
		return fmt.Sprintf("[直播互动] [点赞] %s 赞了直播", nick)

	case "enter":
		if content != "" && strings.Contains(content, "来") {
			return fmt.Sprintf("[直播互动] [进房] %s %s", nick, content)
		}
		return fmt.Sprintf("[直播互动] [进房] %s 进入了直播间", nick)

	case "reserve":
		if content != "" {
			return fmt.Sprintf("[直播互动] [预约] %s %s", nick, content)
		}
		return fmt.Sprintf("[直播互动] [预约] %s 预约了下一场直播", nick)

	case "follow":
		return fmt.Sprintf("[直播互动] [关注] %s 关注了主播", nick)

	case "share":
		return fmt.Sprintf("[直播互动] [分享] %s 分享了直播间", nick)

	case "product":
		if content != "" {
			return fmt.Sprintf("[直播互动] [带货] %s %s", nick, content)
		}
		return fmt.Sprintf("[直播互动] [带货] %s 正在查看商品", nick)

	default:
		if content != "" {
			return fmt.Sprintf("[直播互动] [互动] %s: %s", nick, content)
		}
		return fmt.Sprintf("[直播互动] [互动] %s 参与了互动", nick)
	}
}

func cleanNickname(nick string) string {
	nick = strings.TrimSpace(nick)
	if len(nick) > 0 && (nick[0] == '+' || nick[0] == '*' || nick[0] == '#') {
		if idx := strings.IndexAny(nick, " \t"); idx >= 0 {
			nick = strings.TrimSpace(nick[idx+1:])
		}
	}
	if idx := strings.LastIndexAny(nick, " \t"); idx >= 0 {
		sub := strings.TrimSpace(nick[idx+1:])
		if len(sub) > 0 {
			return sub
		}
	}
	return nick
}

// UpdateLiveInteraction 更新实时直播状态与追加互动消息，并返回本次新增去重后的互动消息
func UpdateLiveInteraction(snapshot *LiveInteractionSnapshot) []LiveMessage {
	if snapshot == nil {
		return nil
	}
	liveStoreMu.Lock()
	defer liveStoreMu.Unlock()

	now := time.Now()
	if snapshot.UpdatedAt.IsZero() {
		snapshot.UpdatedAt = now
	}

	// 观众视角观看他人直播时，微信响应不包含实时在线人数（仅主播可见），
	// 若 OnlineCount 等于 ViewerCount 或为 0，视为无公开在线数据，重置为 0
	if snapshot.OnlineCount > 0 && snapshot.ViewerCount > 0 && snapshot.OnlineCount == snapshot.ViewerCount {
		snapshot.OnlineCount = 0
	}

	isSameLive := liveLatestState != nil && (liveLatestState.LiveID == snapshot.LiveID ||
		(strings.HasPrefix(liveLatestState.LiveID, "live_") && !strings.HasPrefix(snapshot.LiveID, "live_") &&
			(snapshot.Anchor == liveLatestState.Anchor || liveLatestState.Anchor == "" || snapshot.Anchor == "")))

	if !isSameLive {
		liveMessageBuffer = make([]LiveMessage, 0, 500)
		liveMessageSeen = make(map[string]struct{})
		recentComments = make(map[string]recentCommentRecord)
		recentEnters = make(map[string]time.Time)
		recentLikes = make(map[string]time.Time)
		recentGifts = make(map[string]time.Time)
		lastAPIMsgTime = time.Time{}
	} else {
		// 保留并继承先前已捕获的有效统计与元数据，防止某次同步瞬时空缺覆盖有效值
		if snapshot.OnlineCount == 0 && liveLatestState.OnlineCount > 0 &&
			liveLatestState.OnlineCount != snapshot.ViewerCount &&
			liveLatestState.OnlineCount != liveLatestState.ViewerCount {
			snapshot.OnlineCount = liveLatestState.OnlineCount
		}
		if snapshot.LikeCount == 0 && liveLatestState.LikeCount > 0 {
			snapshot.LikeCount = liveLatestState.LikeCount
		}
		if snapshot.RecommendCount == 0 && liveLatestState.RecommendCount > 0 {
			snapshot.RecommendCount = liveLatestState.RecommendCount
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

	// 定期清理过期去重索引，防止长直播内存无限增长
	if len(recentComments) > 3000 {
		for k, v := range recentComments {
			if now.Sub(v.seenAt) > 60*time.Second {
				delete(recentComments, k)
			}
		}
	}
	if len(recentEnters) > 1000 {
		for k, t := range recentEnters {
			if now.Sub(t) > 60*time.Second {
				delete(recentEnters, k)
			}
		}
	}
	if len(liveMessageSeen) > 10000 {
		count := 0
		for k := range liveMessageSeen {
			delete(liveMessageSeen, k)
			count++
			if count > 5000 {
				break
			}
		}
	}

	// 记录并去重消息
	var newMessages []LiveMessage
	for i := range snapshot.Messages {
		msg := &snapshot.Messages[i]
		if msg.Formatted == "" {
			msg.Formatted = FormatLiveMessageText(msg)
		}
		msgID := msg.ID
		if msgID == "" {
			msgID = fmt.Sprintf("%s:%s:%s:%s:%d", msg.Type, msg.Nickname, msg.Content, msg.GiftName, msg.Timestamp)
		}

		// 1. 唯一 ID 重复过滤
		if _, exists := liveMessageSeen[msgID]; exists {
			continue
		}

		// 2. 网络 API 活跃时，忽略 DOM 抓取产生的重复消息
		isDomMsg := strings.HasPrefix(msgID, "dom:")
		if !isDomMsg {
			lastAPIMsgTime = now
		} else if !lastAPIMsgTime.IsZero() && now.Sub(lastAPIMsgTime) < 20*time.Second {
			continue
		}

		// 3. 内容级别与短时间滑动窗口去重（兼容带粉丝团/等级标签的昵称变体）
		cleanNick := cleanNickname(msg.Nickname)
		cleanContent := strings.TrimSpace(msg.Content)

		switch msg.Type {
		case "danmaku", "comment":
			if cleanContent != "" {
				if rec, exists := recentComments[cleanContent]; exists && now.Sub(rec.seenAt) < 15*time.Second {
					if rec.nickname == cleanNick ||
						strings.HasSuffix(cleanNick, rec.nickname) ||
						strings.HasSuffix(rec.nickname, cleanNick) ||
						cleanNickname(rec.nickname) == cleanNick {
						continue
					}
				}
				recentComments[cleanContent] = recentCommentRecord{
					nickname: cleanNick,
					seenAt:   now,
				}
			}

		case "enter":
			if cleanNick != "" && cleanNick != "观众" {
				if seenTime, exists := recentEnters[cleanNick]; exists && now.Sub(seenTime) < 30*time.Second {
					continue
				}
				recentEnters[cleanNick] = now
			}

		case "like":
			if cleanNick != "" {
				likeKey := fmt.Sprintf("%s:%d", cleanNick, msg.LikeCount)
				if seenTime, exists := recentLikes[likeKey]; exists && now.Sub(seenTime) < 10*time.Second {
					continue
				}
				recentLikes[likeKey] = now
			}

		case "gift":
			if cleanNick != "" && (msg.GiftName != "" || cleanContent != "") {
				giftKey := fmt.Sprintf("%s:%s:%d", cleanNick, msg.GiftName, msg.GiftCount)
				if seenTime, exists := recentGifts[giftKey]; exists && now.Sub(seenTime) < 5*time.Second {
					continue
				}
				recentGifts[giftKey] = now
			}
		}

		liveMessageSeen[msgID] = struct{}{}
		liveMessageBuffer = append(liveMessageBuffer, *msg)
		newMessages = append(newMessages, *msg)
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

	return newMessages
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

		newMsgs := UpdateLiveInteraction(&snapshot)

		// 打印新增互动真实数据（评论、礼物、点赞、进房、关注等明细）
		for _, msg := range newMsgs {
			utils.Info("%s", FormatLiveMessageLog(&msg))
		}

		lastStatsMu.Lock()
		shouldLogStats := lastStatsLiveID != snapshot.LiveID ||
			lastStatsViewer != snapshot.ViewerCount ||
			lastStatsLike != snapshot.LikeCount ||
			lastStatsRecommend != snapshot.RecommendCount ||
			lastStatsHeat != snapshot.Heat ||
			lastStatsOnline != snapshot.OnlineCount ||
			lastStatsShare != snapshot.ShareCount ||
			lastStatsProduct != snapshot.ProductCount ||
			time.Since(lastStatsTime) >= 15*time.Second

		if shouldLogStats {
			lastStatsLiveID = snapshot.LiveID
			lastStatsViewer = snapshot.ViewerCount
			lastStatsLike = snapshot.LikeCount
			lastStatsRecommend = snapshot.RecommendCount
			lastStatsHeat = snapshot.Heat
			lastStatsOnline = snapshot.OnlineCount
			lastStatsShare = snapshot.ShareCount
			lastStatsProduct = snapshot.ProductCount
			lastStatsTime = time.Now()
			lastStatsMu.Unlock()

			onlineDisplay := "-(仅主播可见)"
			if snapshot.OnlineCount > 0 && snapshot.OnlineCount != snapshot.ViewerCount {
				onlineDisplay = fmt.Sprintf("%d", snapshot.OnlineCount)
			}
			utils.Info("[直播互动] 状态数据: 场次=%s 观看=%d 点赞=%d 推荐=%d 热度=%d 在线=%s 分享=%d 带货=%d",
				snapshot.LiveID, snapshot.ViewerCount, snapshot.LikeCount, snapshot.RecommendCount, snapshot.Heat, onlineDisplay, snapshot.ShareCount, snapshot.ProductCount)
		} else {
			lastStatsMu.Unlock()
		}

		h.sendJSONResponse(conn, http.StatusOK, map[string]interface{}{
			"success": true,
			"message": "ok",
		})
		return true
	}

	h.sendErrorResponse(conn, http.ErrNotSupported)
	return true
}
