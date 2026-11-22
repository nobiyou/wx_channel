package liteapp

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wx_channel/internal/database"
)

const feedResponse = `{"data":{"object":[{"id":18446744073709551615,"contact":{"nickname":"测试作者","username":"finder-test"},"like_count":0,"object_desc":{"media_type":4,"description":"测试视频","media":[{"url":"https://example.com/video?x=1","url_token":"&token=fixture","decode_key":18446744073709551614,"video_play_len":11,"file_size":1024,"width":1080,"height":1920}]}}]}}`

func TestDecodeNativeResponsePreservesIntegersAndMetricAbsence(t *testing.T) {
	now := time.Now().UTC()
	records, err := DecodeResponse(feedResponse, now)
	if err != nil || len(records) != 1 {
		t.Fatalf("records=%d err=%v", len(records), err)
	}
	r := records[0]
	if r.ID != "18446744073709551615" || r.DecryptKey != "18446744073709551614" {
		t.Fatal("uint64 precision lost")
	}
	mediaURL, _ := url.Parse(r.VideoURL)
	if mediaURL.Query().Get("token") != "fixture" || mediaURL.Query().Get("x") != "1" || r.AuthorID != "finder-test" || r.Duration != 11000 || r.Resolution != "1080x1920" {
		t.Fatal("download metadata lost")
	}
	m, err := database.ParseVideoMetrics(r.MetricsSnapshot)
	if err != nil || m.LikeCount == nil || *m.LikeCount != 0 || m.CommentCount != nil || m.Source != "wechat_api" {
		t.Fatal("metric absence/provenance lost")
	}
	if r.PageURL != PageURL {
		t.Fatal("API capture must retain its origin without inventing a page path")
	}
}

func TestDecodeNativeResponseUsesPreciseDurationForFilenameTemplate(t *testing.T) {
	raw := strings.Replace(feedResponse, `"video_play_len":11`, `"video_play_len":11,"spec":[{"duration_ms":11450}]`, 1)
	records, err := DecodeResponse(raw, time.Now())
	if err != nil || len(records) != 1 {
		t.Fatalf("decode failed: %v", err)
	}
	if records[0].Duration != 11450 {
		t.Fatalf("duration = %d, want spec duration 11450ms", records[0].Duration)
	}
}

func TestDecodeNativeResponseRejectsNonVideoAndInvalidMedia(t *testing.T) {
	for _, body := range []string{
		strings.Replace(feedResponse, `"media_type":4`, `"media_type":2`, 1),
		strings.Replace(feedResponse, "https://example.com/video?x=1", "file:///C:/private", 1),
		`{"object":{"id":"x","object_desc":{"media_type":4,"media":[]}}}`,
	} {
		records, err := DecodeResponse(body, time.Now())
		if err != nil || len(records) != 0 {
			t.Fatalf("invalid media accepted: count=%d err=%v", len(records), err)
		}
	}
	if _, err := DecodeResponse(`{"bad":`, time.Now()); err == nil {
		t.Fatal("malformed response accepted")
	}
}

func TestNativeResponseStoreDeduplicatesAndFeedsExistingBrowseRepository(t *testing.T) {
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(t.TempDir(), "records.db")}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	s := NewStore()
	for i := 0; i < 2; i++ {
		count, err := s.Accept(feedResponse, time.Now())
		if err != nil || count != 1 {
			t.Fatalf("capture failed: %d %v", count, err)
		}
	}
	repo := database.NewBrowseHistoryRepository()
	count, err := repo.Count()
	if err != nil || count != 1 {
		t.Fatalf("not deduplicated: %d %v", count, err)
	}
	r, err := repo.GetByID("18446744073709551615")
	if err != nil || r == nil || r.VideoURL == "" || r.DecryptKey == "" {
		t.Fatal("existing download entry cannot read captured media")
	}
	firstCapture := r.BrowseTime
	updated := strings.Replace(feedResponse, "18446744073709551614", "18446744073709551613", 1)
	if _, err := s.Accept(updated, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	r, err = repo.GetByID(r.ID)
	if err != nil || r.DecryptKey != "18446744073709551613" || !r.BrowseTime.Equal(firstCapture) {
		t.Fatal("refresh did not retain capture time and latest download key")
	}
}

func TestConsumePreservesPrivateResponseAndReportsCaptureState(t *testing.T) {
	stamp := time.Now().UTC().Truncate(time.Millisecond)
	called := 0
	bridge := New(Options{}, func(raw string, observed time.Time) (int, error) {
		called++
		if raw != feedResponse || !observed.Equal(stamp) {
			t.Fatal("private response changed in transit")
		}
		return 1, nil
	})
	response, _ := json.Marshal(map[string]any{"kind": "response", "raw": feedResponse, "observed_at": stamp.Format(time.RFC3339Nano)})
	input := "{\"kind\":\"ready\",\"pid\":123}\n" + string(response) + "\n{\"kind\":\"health\",\"read_failures\":2}\n"
	if err := bridge.consume(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
	status := bridge.Snapshot()
	if called != 1 || status.State != "ready" || status.PID != 123 || status.Responses != 1 || status.Records != 1 || status.ReadFailures != 2 {
		t.Fatalf("capture state incorrect: %+v", status)
	}
	encoded, _ := json.Marshal(status)
	if strings.Contains(string(encoded), "fixture") || strings.Contains(string(encoded), "decode_key") {
		t.Fatal("sensitive source leaked in status")
	}
}

func TestConsumeDoesNotExposeRawPayloadOnError(t *testing.T) {
	bridge := New(Options{}, func(string, time.Time) (int, error) { return 0, nil })
	if err := bridge.consume(strings.NewReader("{\"kind\":\"response\",\"raw\":\"token=secret malformed\"}\n")); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal("missing safe protocol error")
	}
}

func TestDecodeNativeResponseEnrichedMetadata(t *testing.T) {
	enrichedResponse := `{
		"data": {
			"object": [{
				"id": 18446744073709551615,
				"object_nonce_id": "nonce_xyz_123",
				"contact": {
					"nickname": "测试作者",
					"username": "finder-test",
					"head_url": "https://example.com/avatar.jpg",
					"signature": "这是一条作者个性签名",
					"auth_profession": "微信认证知名博主"
				},
				"object_desc": {
					"media_type": 4,
					"description": "测试视频与扩展字段",
					"media": [{
						"url": "https://example.com/video?x=1",
						"url_token": "&token=fixture",
						"decode_key": 18446744073709551614,
						"video_play_len": 15,
						"file_size": 2048,
						"width": 1080,
						"height": 1920
					}],
					"ext_reading": {
						"title": "深度图文解读文章",
						"url": "https://mp.weixin.qq.com/s/article_123"
					},
					"audio_info": {
						"song_name": "经典背景音乐",
						"author": "著名音乐人",
						"audio_url": "https://example.com/bgm.mp3"
					},
					"topic": [
						{"topic": "视频号精选"},
						{"name": "科技数码"}
					]
				}
			}]
		}
	}`

	records, err := DecodeResponse(enrichedResponse, time.Now())
	if err != nil || len(records) != 1 {
		t.Fatalf("records=%d err=%v", len(records), err)
	}
	r := records[0]
	if r.NonceID != "nonce_xyz_123" {
		t.Errorf("expected NonceID nonce_xyz_123, got %s", r.NonceID)
	}
	if r.AuthorAvatar != "https://example.com/avatar.jpg" {
		t.Errorf("expected AuthorAvatar https://example.com/avatar.jpg, got %s", r.AuthorAvatar)
	}
	if r.AuthorSignature != "这是一条作者个性签名" {
		t.Errorf("expected AuthorSignature 这是一条作者个性签名, got %s", r.AuthorSignature)
	}
	if r.AuthorAuthInfo != "微信认证知名博主" {
		t.Errorf("expected AuthorAuthInfo 微信认证知名博主, got %s", r.AuthorAuthInfo)
	}
	if r.ExtReadingTitle != "深度图文解读文章" || r.ExtReadingURL != "https://mp.weixin.qq.com/s/article_123" {
		t.Errorf("expected ExtReading 深度图文解读文章 / https://mp.weixin.qq.com/s/article_123, got %s / %s", r.ExtReadingTitle, r.ExtReadingURL)
	}
	if r.MusicName != "经典背景音乐" || r.MusicSinger != "著名音乐人" || r.MusicURL != "https://example.com/bgm.mp3" {
		t.Errorf("expected Music 经典背景音乐 / 著名音乐人 / https://example.com/bgm.mp3, got %s / %s / %s", r.MusicName, r.MusicSinger, r.MusicURL)
	}
	if len(r.Topics) != 2 || r.Topics[0] != "视频号精选" || r.Topics[1] != "科技数码" {
		t.Errorf("expected Topics [视频号精选 科技数码], got %v", r.Topics)
	}
}
