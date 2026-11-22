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
		OnlineCount:  1500,
		LikeCount:    3000,
		ViewerCount:  12000,
		Heat:         227,
		ShareCount:   489,
		ProductCount: 349,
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
	if state.Heat != 227 || state.ShareCount != 489 || state.ProductCount != 349 {
		t.Fatalf("unexpected stats: heat=%d share=%d product=%d", state.Heat, state.ShareCount, state.ProductCount)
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
