package handlers

import (
	"testing"
	"time"
)

func TestLiveInteractionStore(t *testing.T) {
	ResetLiveInteraction()

	// 初始状态应为空
	if state := GetLatestLiveInteraction(); state != nil {
		t.Fatalf("expected nil state initially, got %+v", state)
	}

	// 模拟第一次同步
	snapshot1 := &LiveInteractionSnapshot{
		LiveID:       "live_1001",
		Anchor:       "科技先锋",
		Title:        "新品发布会直播",
		Status:       "living",
		OnlineCount:    1500,
		LikeCount:      3000,
		RecommendCount: 88,
		ViewerCount:    12000,
		Heat:           227,
		ShareCount:     489,
		ProductCount:   349,
		Messages: []LiveMessage{
			{ID: "m1", Type: "danmaku", Nickname: "用户A", Content: "大家好", Timestamp: time.Now().Unix()},
			{ID: "m2", Type: "enter", Nickname: "用户B", Timestamp: time.Now().Unix()},
		},
	}
	UpdateLiveInteraction(snapshot1)

	state := GetLatestLiveInteraction()
	if state == nil {
		t.Fatal("expected state to be non-nil")
	}
	if state.LiveID != "live_1001" || state.OnlineCount != 1500 {
		t.Fatalf("unexpected state: %+v", state)
	}
	if state.Heat != 227 || state.ShareCount != 489 || state.ProductCount != 349 || state.RecommendCount != 88 {
		t.Fatalf("unexpected stats: heat=%d share=%d product=%d recommend=%d", state.Heat, state.ShareCount, state.ProductCount, state.RecommendCount)
	}
	if len(state.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(state.Messages))
	}

	// 模拟第二次增量同步 (包含重复消息 m2 和新消息 m3)
	snapshot2 := &LiveInteractionSnapshot{
		LiveID:      "live_1001",
		Anchor:      "科技先锋",
		Title:       "新品发布会直播",
		Status:      "living",
		OnlineCount: 2200,
		LikeCount:   5000,
		ViewerCount: 18000,
		Messages: []LiveMessage{
			{ID: "m2", Type: "enter", Nickname: "用户B", Timestamp: time.Now().Unix()},
			{ID: "m3", Type: "like", Nickname: "用户C", LikeCount: 10, Timestamp: time.Now().Unix()},
		},
	}
	UpdateLiveInteraction(snapshot2)

	state = GetLatestLiveInteraction()
	if state.OnlineCount != 2200 || state.LikeCount != 5000 {
		t.Fatalf("expected updated counts, got online=%d like=%d", state.OnlineCount, state.LikeCount)
	}
	if state.RecommendCount != 88 {
		t.Fatalf("expected recommend count to persist, got %d", state.RecommendCount)
	}
	// m2 被去重，总共应有 3 条消息: m1, m2, m3
	if len(state.Messages) != 3 {
		t.Fatalf("expected 3 deduplicated messages, got %d", len(state.Messages))
	}
}

func TestLiveInteraction_PreservesNonZeroStatsOnZeroSnapshot(t *testing.T) {
	ResetLiveInteraction()

	snapshot1 := &LiveInteractionSnapshot{
		LiveID:       "1214318328468018881",
		Anchor:       "KPL王者荣耀职业联赛",
		Title:        "2026王者荣耀洲际争霸赛D3",
		Status:       "living",
		OnlineCount:  8888,
		LikeCount:    66666,
		ViewerCount:  50000,
		Heat:         227,
		ShareCount:   489,
		ProductCount: 349,
		Messages: []LiveMessage{
			{ID: "m1", Type: "danmaku", Content: "冲冲冲"},
		},
	}
	UpdateLiveInteraction(snapshot1)

	// 第三次同步时，某些 API 响应未携带统计字段导致 OnlineCount=0, LikeCount=0
	snapshot2 := &LiveInteractionSnapshot{
		LiveID:      "1214318328468018881",
		Anchor:      "KPL王者荣耀职业联赛",
		OnlineCount: 0,
		LikeCount:   0,
		Messages: []LiveMessage{
			{ID: "m2", Type: "danmaku", Content: "好球！"},
		},
	}
	UpdateLiveInteraction(snapshot2)

	state := GetLatestLiveInteraction()
	if state.OnlineCount != 8888 || state.LikeCount != 66666 || state.ViewerCount != 50000 || state.Heat != 227 || state.ShareCount != 489 || state.ProductCount != 349 {
		t.Fatalf("expected preserved non-zero stats, got online=%d like=%d viewer=%d heat=%d share=%d product=%d",
			state.OnlineCount, state.LikeCount, state.ViewerCount, state.Heat, state.ShareCount, state.ProductCount)
	}
	if state.Title != "2026王者荣耀洲际争霸赛D3" {
		t.Fatalf("expected preserved title, got %s", state.Title)
	}
	if len(state.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(state.Messages))
	}
}

func TestLiveInteraction_TransitionsFromFallbackID(t *testing.T) {
	ResetLiveInteraction()

	// 模拟首屏暂未解析出实时直播 ID，使用临时 fallback ID 同步
	snapshot1 := &LiveInteractionSnapshot{
		LiveID: "live_1795342478261",
		Anchor: "KPL王者荣耀职业联赛",
		Title:  "2026王者荣耀洲际争霸赛D3",
		Status: "living",
		Messages: []LiveMessage{
			{ID: "m1", Type: "danmaku", Content: "加油"},
		},
	}
	UpdateLiveInteraction(snapshot1)

	// 后续 getLiveMsg 解析出真实 ID 1214318328468018881
	snapshot2 := &LiveInteractionSnapshot{
		LiveID:      "1214318328468018881",
		Anchor:      "KPL王者荣耀职业联赛",
		OnlineCount: 12000,
		Messages: []LiveMessage{
			{ID: "m2", Type: "danmaku", Content: "必胜"},
		},
	}
	UpdateLiveInteraction(snapshot2)

	state := GetLatestLiveInteraction()
	if state.LiveID != "1214318328468018881" {
		t.Fatalf("expected upgraded live ID, got %s", state.LiveID)
	}
	if len(state.Messages) != 2 {
		t.Fatalf("expected messages to be preserved across fallback ID transition, got %d", len(state.Messages))
	}
}

func TestLiveInteraction_AudienceViewerCountDoesNotFakeOnlineCount(t *testing.T) {
	ResetLiveInteraction()

	// 模拟普通观众视角观看他人直播：只有公开的累计观看人次(ViewerCount)和热度(Heat)，没有主播专有的在线人数(OnlineCount)
	snapshot := &LiveInteractionSnapshot{
		LiveID:       "2079009562625728690",
		Anchor:       "金刚熊说康复",
		Title:        "康复训练讲解",
		Status:       "living",
		ViewerCount:  3746,
		Heat:         902,
		OnlineCount:  0,
		ShareCount:   518,
		ProductCount: 0,
		LikeCount:    53000,
	}
	UpdateLiveInteraction(snapshot)

	state := GetLatestLiveInteraction()
	if state == nil {
		t.Fatal("expected non-nil state")
	}
	if state.ViewerCount != 3746 {
		t.Fatalf("expected ViewerCount=3746, got %d", state.ViewerCount)
	}
	if state.OnlineCount != 0 {
		t.Fatalf("expected OnlineCount=0 for audience view, got %d (should NOT fallback to ViewerCount)", state.OnlineCount)
	}
	if state.Heat != 902 || state.ShareCount != 518 || state.LikeCount != 53000 {
		t.Fatalf("unexpected stats: heat=%d share=%d like=%d", state.Heat, state.ShareCount, state.LikeCount)
	}
}

func TestLiveInteraction_EqualOnlineAndViewerCountResetsOnlineToZero(t *testing.T) {
	ResetLiveInteraction()

	// 模拟微信响应中，观众端未提供真实在线人数，第三方数据或旧逻辑将 participantCount=1871 错误当成在线人数传入
	snapshot := &LiveInteractionSnapshot{
		LiveID:       "2079009522389303540",
		Anchor:       "老白-逆水寒-王者世界",
		Title:        "王者千分局教学",
		Status:       "living",
		ViewerCount:  1871,
		OnlineCount:  1871, // 传入与观看人数相同的数值
		Heat:         66,
		ShareCount:   4,
		LikeCount:    2211,
		ProductCount: 0,
	}
	UpdateLiveInteraction(snapshot)

	state := GetLatestLiveInteraction()
	if state == nil {
		t.Fatal("expected non-nil state")
	}
	if state.ViewerCount != 1871 {
		t.Fatalf("expected ViewerCount=1871, got %d", state.ViewerCount)
	}
	if state.OnlineCount != 0 {
		t.Fatalf("expected OnlineCount=0 when it equals ViewerCount (audience view), got %d", state.OnlineCount)
	}
	if state.Heat != 66 || state.ShareCount != 4 || state.LikeCount != 2211 {
		t.Fatalf("unexpected stats: heat=%d share=%d like=%d", state.Heat, state.ShareCount, state.LikeCount)
	}
}

func TestLiveInteraction_MessageFormattingAndRealDataLog(t *testing.T) {
	ResetLiveInteraction()

	// 1. 测试弹幕/评论格式化
	commentMsg := &LiveMessage{
		Type:     "danmaku",
		Nickname: "某某某",
		Content:  "太帅了",
	}
	formattedComment := FormatLiveMessageText(commentMsg)
	if formattedComment != "某某某 评论: 太帅了" {
		t.Fatalf("unexpected comment format: %s", formattedComment)
	}
	logComment := FormatLiveMessageLog(commentMsg)
	if logComment != "[直播互动] [评论] 某某某: 太帅了" {
		t.Fatalf("unexpected comment log: %s", logComment)
	}

	// 2. 测试礼物格式化
	giftMsg := &LiveMessage{
		Type:      "gift",
		Nickname:  "某某某",
		GiftName:  "爱心礼物",
		GiftCount: 1,
	}
	formattedGift := FormatLiveMessageText(giftMsg)
	if formattedGift != "某某某 送了 爱心礼物" {
		t.Fatalf("unexpected gift format: %s", formattedGift)
	}
	logGift := FormatLiveMessageLog(giftMsg)
	if logGift != "[直播互动] [礼物] 某某某 送了 爱心礼物" {
		t.Fatalf("unexpected gift log: %s", logGift)
	}

	// 3. 测试带数量的礼物
	giftMultiMsg := &LiveMessage{
		Type:      "gift",
		Nickname:  "小王",
		GiftName:  "爱心礼物",
		GiftCount: 5,
	}
	if formatted := FormatLiveMessageText(giftMultiMsg); formatted != "小王 送了 爱心礼物 x5" {
		t.Fatalf("unexpected multi gift format: %s", formatted)
	}

	// 4. 测试点赞与进房
	likeMsg := &LiveMessage{
		Type:      "like",
		Nickname:  "雄**",
		LikeCount: 100,
	}
	if logLike := FormatLiveMessageLog(likeMsg); logLike != "[直播互动] [点赞] 雄** 赞了直播 100 次" {
		t.Fatalf("unexpected like log: %s", logLike)
	}

	enterMsg := &LiveMessage{
		Type:     "enter",
		Nickname: "青**",
	}
	if logEnter := FormatLiveMessageLog(enterMsg); logEnter != "[直播互动] [进房] 青** 进入了直播间" {
		t.Fatalf("unexpected enter log: %s", logEnter)
	}

	enterMsg2 := &LiveMessage{
		Type:     "enter",
		Nickname: "六**",
		Content:  "来了",
	}
	if logEnter2 := FormatLiveMessageLog(enterMsg2); logEnter2 != "[直播互动] [进房] 六** 来了" {
		t.Fatalf("unexpected enter log: %s", logEnter2)
	}

	reserveMsg := &LiveMessage{
		Type:     "reserve",
		Nickname: "I**",
	}
	if logReserve := FormatLiveMessageLog(reserveMsg); logReserve != "[直播互动] [预约] I** 预约了下一场直播" {
		t.Fatalf("unexpected reserve log: %s", logReserve)
	}

	// 5. 测试 UpdateLiveInteraction 返回新增消息并填充 Formatted 字段
	snapshot := &LiveInteractionSnapshot{
		LiveID: "live_fmt_test",
		Messages: []LiveMessage{
			*commentMsg,
			*giftMsg,
		},
	}
	newMsgs := UpdateLiveInteraction(snapshot)
	if len(newMsgs) != 2 {
		t.Fatalf("expected 2 new messages, got %d", len(newMsgs))
	}
	if newMsgs[0].Formatted != "某某某 评论: 太帅了" {
		t.Fatalf("expected auto-filled Formatted, got %s", newMsgs[0].Formatted)
	}
	if newMsgs[1].Formatted != "某某某 送了 爱心礼物" {
		t.Fatalf("expected auto-filled Formatted, got %s", newMsgs[1].Formatted)
	}

	// 重复同步时不应重复返回
	newMsgs2 := UpdateLiveInteraction(snapshot)
	if len(newMsgs2) != 0 {
		t.Fatalf("expected 0 new messages on duplicate sync, got %d", len(newMsgs2))
	}
}

func TestLiveInteraction_DeduplicatesAcrossApiAndDomAndBadgePrefixes(t *testing.T) {
	ResetLiveInteraction()

	// 1. 网络接口推送真实消息
	apiSnapshot := &LiveInteractionSnapshot{
		LiveID: "live_dedup_test",
		Messages: []LiveMessage{
			{ID: "net_1001", Type: "danmaku", Nickname: "笑而不语.", Content: "不露脸 不是本人玩的"},
			{ID: "net_1002", Type: "danmaku", Nickname: "悠然0028", Content: "幻想圣域90级解锁惊喜"},
			{ID: "net_1003", Type: "enter", Nickname: "A**"},
			{ID: "net_1004", Type: "danmaku", Nickname: "张三", Content: "666"},
		},
	}
	newMsgs := UpdateLiveInteraction(apiSnapshot)
	if len(newMsgs) != 4 {
		t.Fatalf("expected 4 initial API messages, got %d", len(newMsgs))
	}

	// 2. 模拟随后通过 DOM 抓取重复提交的消息（包含相同的普通评论、带粉丝团前缀的评论、以及重复进房）
	domSnapshot := &LiveInteractionSnapshot{
		LiveID: "live_dedup_test",
		Messages: []LiveMessage{
			// DOM 普通重复评论
			{ID: "dom:comment:笑而不语.:不露脸 不是本人玩的", Type: "danmaku", Nickname: "笑而不语.", Content: "不露脸 不是本人玩的"},
			// DOM 带粉丝团标签前缀的昵称变体
			{ID: "dom:comment:白家团悠然0028:幻想圣域90级解锁惊喜", Type: "danmaku", Nickname: "白家团悠然0028", Content: "幻想圣域90级解锁惊喜"},
			// DOM 重复进房
			{ID: "dom:enter:A**", Type: "enter", Nickname: "A**"},
			// 不同用户发送的相同简短弹幕（应当保留，不应误杀）
			{ID: "net_1005", Type: "danmaku", Nickname: "李四", Content: "666"},
		},
	}
	newMsgs2 := UpdateLiveInteraction(domSnapshot)

	// 仅“李四”的 666 应该作为新消息被保留，其余 3 条 DOM 重复项应被完全过滤
	if len(newMsgs2) != 1 {
		t.Fatalf("expected only 1 valid new message (李四), got %d: %+v", len(newMsgs2), newMsgs2)
	}
	if newMsgs2[0].Nickname != "李四" || newMsgs2[0].Content != "666" {
		t.Fatalf("unexpected preserved message: %+v", newMsgs2[0])
	}
}
