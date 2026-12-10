// Package liteapp adapts verified native Finder API responses to the assistant's
// existing browse/download records. A response may include preloaded videos;
// it provides no assertion about the currently playing video.
package liteapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	"wx_channel/internal/database"
	"wx_channel/internal/utils"
)

// API captures have no verified page context; retain only their origin.
const PageURL = "https://liteapp.weixin.qq.com"
const maxResponseBytes = 2 << 20

// DecodeResponse preserves JSON integers, including uint64 IDs and decode keys.
// Only complete downloadable videos are admitted; the raw response is discarded.
func DecodeResponse(raw string, observed time.Time) ([]*database.BrowseRecord, error) {
	if len(raw) > maxResponseBytes {
		return nil, errors.New("LiteApp response exceeds size limit")
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, errors.New("invalid LiteApp response JSON")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, errors.New("unexpected trailing LiteApp response data")
	}
	records := make([]*database.BrowseRecord, 0)
	seen := make(map[string]bool)
	nodes := 0
	var visit func(any, int)
	visit = func(value any, depth int) {
		nodes++
		if nodes > 10000 || depth > 12 || len(records) >= 200 {
			return
		}
		switch v := value.(type) {
		case []any:
			for _, child := range v {
				visit(child, depth+1)
			}
		case map[string]any:
			if record := decodeFeed(v, observed); record != nil && !seen[record.ID] {
				seen[record.ID] = true
				records = append(records, record)
			}
			for _, child := range v {
				if _, ok := child.(string); !ok {
					visit(child, depth+1)
				}
			}
		}
	}
	visit(value, 0)
	return records, nil
}

func first(m map[string]any, keys ...string) any {
	for _, key := range keys {
		if v, ok := m[key]; ok && v != nil {
			return v
		}
	}
	return nil
}

func textValue(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	}
	return ""
}

func number(value any) int64 {
	switch v := value.(type) {
	case json.Number:
		n, _ := v.Int64()
		return n
	}
	return 0
}

func decodeFeed(feed map[string]any, observed time.Time) *database.BrowseRecord {
	desc, _ := first(feed, "object_desc", "objectDesc").(map[string]any)
	contact, _ := feed["contact"].(map[string]any)
	id := textValue(feed["id"])
	if desc == nil || contact == nil || id == "" || len(id) > 200 {
		return nil
	}
	mediaType := number(first(desc, "media_type", "mediaType"))
	if mediaType != 4 && mediaType != 2 {
		return nil
	}
	media, _ := desc["media"].([]any)
	var pictureURLs []string
	var firstPart map[string]any
	var firstURL string
	for _, item := range media {
		part, ok := item.(map[string]any)
		if !ok {
			continue
		}
		mediaURL := utils.JoinURLToken(textValue(part["url"]), textValue(first(part, "url_token", "urlToken")))
		parsed, err := url.Parse(mediaURL)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil {
			continue
		}
		if firstPart == nil {
			firstPart = part
			firstURL = mediaURL
		}
		if mediaType == 2 {
			pictureURLs = append(pictureURLs, mediaURL)
		} else {
			break
		}
	}
	if firstPart == nil {
		return nil
	}
	part := firstPart
	mediaURL := firstURL
	resolution := ""
	width, height := number(part["width"]), number(part["height"])
	if width > 0 && height > 0 {
		resolution = fmt.Sprintf("%dx%d", width, height)
	}
	metrics := map[string]any{}
	duration := number(first(part, "video_play_len", "videoPlayLen")) * 1000
	if specs, ok := part["spec"].([]any); ok && len(specs) > 0 {
		if spec, ok := specs[0].(map[string]any); ok {
			if ms := number(first(spec, "duration_ms", "durationMs")); ms > 0 {
				duration = ms
			}
		}
	}
	var published time.Time
	if seconds := number(first(feed, "createtime", "create_time", "createTime")); seconds > 0 {
		published = time.Unix(seconds, 0).In(time.Local)
	}
	for _, pair := range [][3]string{{"likeCount", "like_count", "likeCount"}, {"commentCount", "comment_count", "commentCount"}, {"favCount", "fav_count", "favCount"}, {"forwardCount", "forward_count", "forwardCount"}} {
		metrics[pair[0]] = first(feed, pair[1], pair[2])
	}
	nonceID := textValue(first(feed, "object_nonce_id", "objectNonceId", "nonceId"))
	authorAvatar := textValue(first(contact, "head_url", "headUrl", "avatar"))
	authorSignature := textValue(first(contact, "signature", "desc"))
	authorAuth := textValue(first(contact, "auth_profession", "authProfession", "auth_info", "authInfo"))
	extTitle, extURL := "", ""
	if ext, ok := first(desc, "ext_reading", "extReading").(map[string]any); ok {
		extTitle = textValue(first(ext, "title", "title_str"))
		extURL = textValue(first(ext, "url", "link", "url_str"))
	}
	musicName, musicSinger, musicURL := "", "", ""
	if followPost, ok := first(desc, "follow_post_info", "followPostInfo").(map[string]any); ok {
		if musicInfo, ok := first(followPost, "music_info", "musicInfo").(map[string]any); ok {
			musicName = textValue(first(musicInfo, "name", "song_name", "songName", "title"))
			musicSinger = textValue(first(musicInfo, "artist", "singer", "author"))
			musicURL = textValue(first(musicInfo, "media_streaming_url", "mediaStreamingUrl", "audio_url", "audioUrl", "url"))
		}
	}
	if audio, ok := first(desc, "audio_info", "audioInfo").(map[string]any); ok {
		if musicName == "" {
			musicName = textValue(first(audio, "song_name", "songName", "name", "title"))
		}
		if musicSinger == "" {
			musicSinger = textValue(first(audio, "author", "singer", "artist"))
		}
		if musicURL == "" {
			musicURL = textValue(first(audio, "audio_url", "audioUrl", "url", "media_streaming_url", "mediaStreamingUrl"))
		}
	}
	var topics []string
	if rawTopics, ok := first(desc, "topic", "topics").([]any); ok {
		for _, t := range rawTopics {
			if topicMap, ok := t.(map[string]any); ok {
				if name := textValue(first(topicMap, "topic", "name", "title")); name != "" {
					topics = append(topics, name)
				}
			} else if str := textValue(t); str != "" {
				topics = append(topics, str)
			}
		}
	}
	return &database.BrowseRecord{
		ID: id, Title: textValue(desc["description"]), Author: textValue(contact["nickname"]),
		AuthorID: textValue(first(contact, "username", "user_name")),
		// The console and legacy capture use milliseconds; native play_len is seconds.
		Duration: duration, Size: number(first(part, "file_size", "fileSize", "cdn_file_size", "cdnFileSize")),
		Resolution: resolution, CoverURL: textValue(first(part, "thumb_url", "thumbUrl", "cover_url", "coverUrl")),
		VideoURL: mediaURL, DecryptKey: textValue(first(part, "decode_key", "decodeKey")),
		BrowseTime: observed, PublishTime: published, PageURL: PageURL,
		LikeCount: number(metrics["likeCount"]), CommentCount: number(metrics["commentCount"]),
		FavCount: number(metrics["favCount"]), ForwardCount: number(metrics["forwardCount"]),
		MetricsSnapshot: database.CaptureVideoMetrics(metrics, "wechat_api", observed),
		NonceID:         nonceID,
		AuthorAvatar:    authorAvatar,
		AuthorSignature: authorSignature,
		AuthorAuthInfo:  authorAuth,
		ExtReadingTitle: extTitle,
		ExtReadingURL:   extURL,
		MusicName:       musicName,
		MusicSinger:     musicSinger,
		MusicURL:        musicURL,
		Topics:          topics,
		MediaType:       mediaType,
		PictureURLs:     pictureURLs,
	}
}

// Store serializes capture writes and uses the same repository the console and
// download APIs already read. It does not create a second video database.
type Store struct {
	mu     sync.Mutex
	repo   *database.BrowseHistoryRepository
	cached map[string]*database.BrowseRecord
}

func NewStore() *Store {
	return &Store{
		repo:   database.NewBrowseHistoryRepository(),
		cached: make(map[string]*database.BrowseRecord),
	}
}

// PrepareDownload admits only the exact feed captured by a page click. It never
// chooses an item from the last API response or from the preloaded browse list.
func (s *Store) PrepareDownload(request PageDownload, observed time.Time) (*database.BrowseRecord, error) {
	if request.RecordID == "" || len(request.Raw) > 65536 {
		return nil, errors.New("invalid LiteApp page selection")
	}
	records, err := DecodeResponse(request.Raw, observed)
	if err != nil || len(records) != 1 || records[0].ID != request.RecordID {
		return nil, errors.New("LiteApp page selection does not match its video")
	}
	if request.SourceURL != "" {
		source, err := finderPageURL(request.SourceURL)
		if err != nil {
			return nil, err
		}
		records[0].PageURL = source
	}
	selected, err := resolvePageOptions(request, *records[0])
	if err != nil {
		return nil, err
	}
	_, err = s.save(records, false)
	return selected, err
}

func isListResponse(raw string, records []*database.BrowseRecord) bool {
	if strings.Contains(raw, "\"finderUserPage\"") ||
		strings.Contains(raw, "\"userPage\"") ||
		strings.Contains(raw, "\"user_page\"") ||
		strings.Contains(raw, "\"finderSearch\"") ||
		strings.Contains(raw, "\"objectList\"") {
		return true
	}
	return false
}

func (s *Store) Accept(raw string, observed time.Time) (int, error) {
	records, err := DecodeResponse(raw, observed)
	if err != nil {
		return 0, err
	}
	if isListResponse(raw, records) {
		return 0, nil
	}
	s.mu.Lock()
	for _, record := range records {
		s.cached[record.ID] = record
		if existing, _ := s.repo.GetByID(record.ID); existing != nil {
			if record.PageURL == PageURL {
				if source, err := finderPageURL(existing.PageURL); err == nil {
					record.PageURL = source
				}
			}
			record.CreatedAt = existing.CreatedAt
			record.BrowseTime = existing.BrowseTime
			if record.DecryptKey == "" {
				record.DecryptKey = existing.DecryptKey
			}
			if record.VideoURL == "" {
				record.VideoURL = existing.VideoURL
			}
			_ = s.repo.Update(record)
		}
	}
	if len(s.cached) > 2000 {
		count := 0
		for k := range s.cached {
			delete(s.cached, k)
			count++
			if count > 1000 {
				break
			}
		}
	}
	s.mu.Unlock()

	// 单视频响应（详情页直达请求）直接入库
	if len(records) == 1 {
		return s.save(records, true)
	}
	// 推荐流批量多视频响应仅缓存备用，由页面端精准播放信号触发记录
	return 0, nil
}

// RecordActive 精准记录用户当前在页面上实际观看的视频，未播放的预加载视频不入库
func (s *Store) RecordActive(activity pageActivity, observed time.Time) (*database.BrowseRecord, bool, error) {
	if activity.RecordID == "" {
		return nil, false, nil
	}
	if database.GetDB() == nil {
		return nil, false, errors.New("LiteApp browse database is unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var record *database.BrowseRecord
	if cached, ok := s.cached[activity.RecordID]; ok && cached != nil {
		copied := *cached
		record = &copied
	}

	if record == nil && activity.Raw != "" {
		records, err := DecodeResponse(activity.Raw, observed)
		if err == nil && len(records) == 1 && records[0].ID == activity.RecordID {
			record = records[0]
			s.cached[record.ID] = record
		}
	}

	if record == nil {
		return nil, false, nil
	}

	if activity.SourceURL != "" {
		if source, err := finderPageURL(activity.SourceURL); err == nil {
			record.PageURL = source
		}
	}

	existing, err := s.repo.GetByID(record.ID)
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		record.CreatedAt = existing.CreatedAt
		record.BrowseTime = existing.BrowseTime
		if record.DecryptKey == "" {
			record.DecryptKey = existing.DecryptKey
		}
		if record.VideoURL == "" {
			record.VideoURL = existing.VideoURL
		}
		if err := s.repo.Update(record); err != nil {
			return nil, false, err
		}
		return record, false, nil
	}

	if err := s.repo.Create(record); err != nil {
		return nil, false, err
	}
	logCapturedVideo(record)
	return record, true, nil
}

func (s *Store) save(records []*database.BrowseRecord, logCaptures bool) (int, error) {
	if database.GetDB() == nil {
		return 0, errors.New("LiteApp browse database is unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, record := range records {
		existing, err := s.repo.GetByID(record.ID)
		if err != nil {
			return i, errors.New("read LiteApp browse record failed")
		}
		if existing != nil {
			if record.PageURL == PageURL {
				if source, err := finderPageURL(existing.PageURL); err == nil {
					record.PageURL = source
				}
			}
			record.CreatedAt = existing.CreatedAt
			record.BrowseTime = existing.BrowseTime
			if record.DecryptKey == "" {
				record.DecryptKey = existing.DecryptKey
			}
			err = s.repo.Update(record)
		} else {
			err = s.repo.Create(record)
		}
		if err != nil {
			return i, errors.New("save LiteApp browse record failed")
		}
		if logCaptures && existing == nil {
			logCapturedVideo(record)
		}
	}
	return len(records), nil
}
