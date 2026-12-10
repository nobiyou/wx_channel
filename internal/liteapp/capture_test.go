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

func TestDecodeNativeResponseRejectsUnsupportedAndInvalidMedia(t *testing.T) {
	for _, body := range []string{
		strings.Replace(feedResponse, `"media_type":4`, `"media_type":9`, 1),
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

func TestDecodeNativeResponseExtractsPictureAndFollowPostMusic(t *testing.T) {
	raw := `{
		"object": {
			"id": "15072504235561392284",
			"contact": {"nickname": "小橙子听书", "username": "u_pic"},
			"objectDesc": {
				"mediaType": 2,
				"description": "你知道过日子9条不能犯的人生大忌吗?",
				"media": [
					{"url": "https://finder.example/p1", "thumbUrl": "https://finder.example/t1", "width": 1152, "height": 2048},
					{"url": "https://finder.example/p2", "thumbUrl": "https://finder.example/t2", "width": 1150, "height": 2048}
				],
				"followPostInfo": {
					"musicInfo": {
						"name": "时光书屋62的背景声音",
						"artist": "时光书屋62",
						"mediaStreamingUrl": "https://finder.example/audio.mp3"
					}
				}
			}
		}
	}`
	records, err := DecodeResponse(raw, time.Now())
	if err != nil || len(records) != 1 {
		t.Fatalf("decode picture failed: count=%d err=%v", len(records), err)
	}
	rec := records[0]
	if rec.MediaType != 2 || len(rec.PictureURLs) != 2 {
		t.Fatalf("unexpected picture metadata: mediaType=%d pictures=%v", rec.MediaType, rec.PictureURLs)
	}
	if rec.MusicName != "时光书屋62的背景声音" || rec.MusicSinger != "时光书屋62" || rec.MusicURL != "https://finder.example/audio.mp3" {
		t.Fatalf("unexpected music metadata: name=%q singer=%q url=%q", rec.MusicName, rec.MusicSinger, rec.MusicURL)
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

const testLiteAppHomeURL = "https://liteapp.weixin.qq.com/a/finder/wxalite28e098851253e34f4777f7ca024236fd/pages/lite/home"

func TestNativeResponseStoreTwoStageRecordActive(t *testing.T) {
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(t.TempDir(), "test.db")}); err != nil {
		t.Fatalf("init db: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	store := NewStore()
	repo := database.NewBrowseHistoryRepository()

	// 推荐页/Feed流多视频批量响应：仅缓存，不直接写入数据库（避免把未观看的预加载视频计入浏览历史）
	multiFeed := "{\"data\":{\"object\":[" +
		"{\"id\":1001,\"contact\":{\"nickname\":\"作者\",\"username\":\"u1\"},\"object_desc\":{\"media_type\":4,\"description\":\"v1\",\"media\":[{\"url\":\"https://example.com/1\",\"video_play_len\":10,\"file_size\":100,\"width\":720,\"height\":1280}]}}," +
		"{\"id\":1002,\"contact\":{\"nickname\":\"作者\",\"username\":\"u1\"},\"object_desc\":{\"media_type\":4,\"description\":\"v2\",\"media\":[{\"url\":\"https://example.com/2\",\"video_play_len\":10,\"file_size\":100,\"width\":720,\"height\":1280}]}}" +
		"]}}"
	count, err := store.Accept(multiFeed, time.Now())
	if err != nil {
		t.Fatalf("accept multi feed: %v", err)
	}
	if count != 0 {
		t.Fatalf("multi feed should be cached without immediate DB write, got count=%d", count)
	}

	total, err := repo.Count()
	if err != nil || total != 0 {
		t.Fatalf("unwatched preloaded videos must not be in database, got count=%d err=%v", total, err)
	}

	// 用户真正观看视频 1001（页面 active === true 上报 page_activity）
	rec1, isNew, err := store.RecordActive(pageActivity{RecordID: "1001", SourceURL: testLiteAppHomeURL}, time.Now())
	if err != nil || rec1 == nil || !isNew {
		t.Fatalf("record active video 1001 failed: rec=%v isNew=%v err=%v", rec1, isNew, err)
	}
	total, err = repo.Count()
	if err != nil || total != 1 {
		t.Fatalf("watched video must be saved into database, got count=%d", total)
	}
	r1, err := repo.GetByID("1001")
	if err != nil || r1 == nil || r1.Title != "v1" || r1.VideoURL != "https://example.com/1" {
		t.Fatalf("video 1001 metadata mismatch: %+v", r1)
	}
	// 视频 1002 用户尚未观看，绝对不能出现在数据库中
	r2, _ := repo.GetByID("1002")
	if r2 != nil {
		t.Fatalf("unwatched video 1002 should NOT be in database")
	}

	// 用户滑动到视频 1002 观看
	rec2, isNew2, err := store.RecordActive(pageActivity{RecordID: "1002", SourceURL: testLiteAppHomeURL}, time.Now())
	if err != nil || rec2 == nil || !isNew2 {
		t.Fatalf("record active video 1002 failed: rec=%v isNew=%v err=%v", rec2, isNew2, err)
	}
	total, err = repo.Count()
	if err != nil || total != 2 {
		t.Fatalf("watched video 1002 should be saved into database, got count=%d", total)
	}

	// 用户又滑回视频 1001：更新已有记录，isNew 应为 false，且总数不变
	rec1Again, isNew1Again, err := store.RecordActive(pageActivity{RecordID: "1001", SourceURL: testLiteAppHomeURL}, time.Now())
	if err != nil || rec1Again == nil || isNew1Again {
		t.Fatalf("re-watching video 1001 should update not duplicate: isNew=%v err=%v", isNew1Again, err)
	}
	total, _ = repo.Count()
	if total != 2 {
		t.Fatalf("re-watching must not increase database count, got count=%d", total)
	}

	// 页面快照回退支持：如果视频未经过预加载缓存，通过 pageActivity.Raw 解析入库
	snapshotRaw := "{\"id\":\"2001\",\"contact\":{\"nickname\":\"作者2\",\"username\":\"u2\"},\"objectDesc\":{\"mediaType\":4,\"description\":\"v_snapshot\",\"media\":[{\"url\":\"https://example.com/snap\",\"videoPlayLen\":15,\"fileSize\":200,\"width\":1080,\"height\":1920}]}}"
	recSnap, isNewSnap, err := store.RecordActive(pageActivity{RecordID: "2001", Raw: snapshotRaw, SourceURL: testLiteAppHomeURL}, time.Now())
	if err != nil || recSnap == nil || !isNewSnap {
		t.Fatalf("record active from snapshot raw failed: rec=%v isNew=%v err=%v", recSnap, isNewSnap, err)
	}
	total, _ = repo.Count()
	if total != 3 {
		t.Fatalf("snapshot raw record should be added, got count=%d", total)
	}

	// 个人主页（finderUserPage / objectList）响应应该被过滤，不应作为浏览记录
	userPageFeed := "{\"continueFlag\":1,\"finderUserPage\":1,\"data\":{\"objectList\":[{\"id\":1004,\"contact\":{\"nickname\":\"作者\",\"username\":\"u1\"},\"object_desc\":{\"media_type\":4,\"description\":\"v4\",\"media\":[{\"url\":\"https://example.com/4\",\"video_play_len\":10,\"file_size\":100,\"width\":720,\"height\":1280}]}}]}}"
	count, err = store.Accept(userPageFeed, time.Now())
	if err != nil {
		t.Fatalf("accept user page: %v", err)
	}
	if count != 0 {
		t.Fatalf("user page feed should be ignored, got count=%d", count)
	}

	// 搜索结果列表（finderSearch / objectList）响应也应该被过滤
	searchFeed := "{\"finderSearch\":1,\"data\":{\"objectList\":[{\"id\":1005,\"contact\":{\"nickname\":\"作者\",\"username\":\"u1\"},\"object_desc\":{\"media_type\":4,\"description\":\"v5\",\"media\":[{\"url\":\"https://example.com/5\",\"video_play_len\":10,\"file_size\":100,\"width\":720,\"height\":1280}]}}]}}"
	count, err = store.Accept(searchFeed, time.Now())
	if err != nil {
		t.Fatalf("accept search feed: %v", err)
	}
	if count != 0 {
		t.Fatalf("search feed should be ignored, got count=%d", count)
	}

	// 详情页单视频直达流正常记录
	count, err = store.Accept(feedResponse, time.Now())
	if err != nil {
		t.Fatalf("accept normal feed: %v", err)
	}
	if count != 1 {
		t.Fatalf("normal single feed should be accepted, got count=%d", count)
	}
}

func TestBridgeRecordsActiveVideoViaPageActivity(t *testing.T) {
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(t.TempDir(), "bridge_test.db")}); err != nil {
		t.Fatalf("init db: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	store := NewStore()
	bridge := New(Options{}, store.Accept)
	bridge.SetActivityRecorder(store.RecordActive)

	multiFeed := "{\"data\":{\"object\":[" +
		"{\"id\":3001,\"contact\":{\"nickname\":\"作者\",\"username\":\"u1\"},\"object_desc\":{\"media_type\":4,\"description\":\"v1\",\"media\":[{\"url\":\"https://example.com/1\",\"video_play_len\":10,\"file_size\":100,\"width\":720,\"height\":1280}]}}," +
		"{\"id\":3002,\"contact\":{\"nickname\":\"作者\",\"username\":\"u1\"},\"object_desc\":{\"media_type\":4,\"description\":\"v2\",\"media\":[{\"url\":\"https://example.com/2\",\"video_play_len\":10,\"file_size\":100,\"width\":720,\"height\":1280}]}}" +
		"]}}"

	// 收到网络批量响应
	respEvent, _ := json.Marshal(map[string]any{
		"kind":        "response",
		"raw":         multiFeed,
		"observed_at": time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err := bridge.consumeEvent(respEvent); err != nil {
		t.Fatalf("consume response event failed: %v", err)
	}

	// Responses 增加，但 Records 不增加（因为是批量预加载流）
	status := bridge.Snapshot()
	if status.Responses != 1 || status.Records != 0 {
		t.Fatalf("status after multi feed response: responses=%d records=%d", status.Responses, status.Records)
	}

	// 收到页面播放上报事件 3001
	activityEvent, _ := json.Marshal(map[string]any{
		"kind": "page_activity",
		"activity": map[string]any{
			"record_id":  "3001",
			"title":      "v1",
			"author":     "作者",
			"source_url": testLiteAppHomeURL,
		},
	})
	if err := bridge.consumeEvent(activityEvent); err != nil {
		t.Fatalf("consume page_activity failed: %v", err)
	}

	status = bridge.Snapshot()
	if status.Records != 1 {
		t.Fatalf("status after playing 3001: records=%d, want 1", status.Records)
	}

	// 再次上报 3001（用户仍在看或滑回），Records 计数不应重复增加
	if err := bridge.consumeEvent(activityEvent); err != nil {
		t.Fatalf("consume repeated page_activity failed: %v", err)
	}
	status = bridge.Snapshot()
	if status.Records != 1 {
		t.Fatalf("status after repeated 3001: records=%d, want 1", status.Records)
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
