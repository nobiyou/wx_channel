package liteapp

import (
	"errors"
	"strings"

	"wx_channel/internal/database"
	"wx_channel/internal/utils"
)

// Page polling carries display metadata and optional active video snapshot.
type pageActivity struct {
	RecordID  string `json:"record_id"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	SourceURL string `json:"source_url"`
	Raw       string `json:"raw,omitempty"`
}

func normalizePageActivity(value pageActivity) (pageActivity, error) {
	if len(value.RecordID) > 32 || len(value.Title) > 4096 || len(value.Author) > 1024 ||
		strings.IndexFunc(value.RecordID, func(r rune) bool { return r < '0' || r > '9' }) >= 0 ||
		(value.RecordID == "" && (value.Title != "" || value.Author != "")) {
		return pageActivity{}, errors.New("invalid LiteApp page activity")
	}
	source, err := finderPageURL(value.SourceURL)
	if err != nil {
		return pageActivity{}, errors.New("invalid LiteApp activity page")
	}
	value.SourceURL = source
	if len(value.Raw) > 65536 {
		value.Raw = ""
	}
	return value, nil
}

func logPageActivity(value pageActivity) {
	if value.RecordID == "" {
		utils.LogFileInfo("[页面访问][LiteApp] 页面=%s", value.SourceURL)
		return
	}
	utils.Info("[视频浏览][LiteApp] 当前视频 | 标题=%q | 作者=%q | ID=%s | 页面=%s",
		activityLogText(value.Title, 300), activityLogText(value.Author, 120), value.RecordID, value.SourceURL)
}

func logCapturedVideo(record *database.BrowseRecord) {
	extra := ""
	if record.MusicName != "" {
		extra += " | BGM=" + record.MusicName
	}
	if len(record.Topics) > 0 {
		extra += " | 话题=" + strings.Join(record.Topics, ",")
	}
	utils.LogFileInfo("[视频采集][LiteApp] 新增 ID=%q | 标题=%q | 作者=%q%s | 来源=接口（可能含预加载）",
		activityLogText(record.ID, 200), activityLogText(record.Title, 300), activityLogText(record.Author, 120), extra)
}

func activityLogText(value string, limit int) string {
	count := 0
	for at := range value {
		if count == limit {
			return value[:at] + "…"
		}
		count++
	}
	return value
}
