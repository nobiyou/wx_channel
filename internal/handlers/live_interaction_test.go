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
		LiveID:      "live_1001",
		Anchor:      "科技先锋",
		Title:       "新品发布会直播",
		Status:      "living",
		OnlineCount: 1500,
		LikeCount:   3000,
		ViewerCount: 12000,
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
