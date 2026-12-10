package api

import (
	"testing"
)

func TestClassifySentimentAndIntent(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantIntent  string
		wantSent    string
		wantPur     bool
	}{
		{
			name:        "purchase inquiry price",
			content:     "请问这个多少钱？在哪里可以买到？",
			wantIntent:  "购买/咨询意向",
			wantSent:    "疑问/痛点",
			wantPur:     true,
		},
		{
			name:        "purchase inquiry link",
			content:     "求个链接，已拍！",
			wantIntent:  "购买/咨询意向",
			wantSent:    "疑问/痛点",
			wantPur:     true,
		},
		{
			name:        "trouble seeking help",
			content:     "小白请问一下这个怎么弄？遇到报错了",
			wantIntent:  "痛点/求助提问",
			wantSent:    "疑问/痛点",
			wantPur:     false,
		},
		{
			name:        "positive praise",
			content:     "太棒了！非常实用的干货，学到了，感谢分享！",
			wantIntent:  "正向夸赞/认同",
			wantSent:    "正向夸赞",
			wantPur:     false,
		},
		{
			name:        "negative criticism",
			content:     "根本不行，纯属智商税，千万别买，骗人的！",
			wantIntent:  "避坑/负面质疑",
			wantSent:    "负面质疑/吐槽",
			wantPur:     false,
		},
		{
			name:        "neutral daily chat",
			content:     "今天天气真不错，打卡看看",
			wantIntent:  "日常闲聊/打卡",
			wantSent:    "中性互动",
			wantPur:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotSent, gotIntent, gotPur, _ := ClassifySentimentAndIntent(tt.content)
			if gotIntent != tt.wantIntent {
				t.Errorf("intent = %v, want %v", gotIntent, tt.wantIntent)
			}
			if gotSent != tt.wantSent {
				t.Errorf("sentiment = %v, want %v", gotSent, tt.wantSent)
			}
			if gotPur != tt.wantPur {
				t.Errorf("hasPurchase = %v, want %v", gotPur, tt.wantPur)
			}
		})
	}
}
