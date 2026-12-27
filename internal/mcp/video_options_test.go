package mcpserver

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"wx_channel/internal/config"
	"wx_channel/internal/database"
)

func TestCapturedVideoFormatsHaveIndependentFilesAndCompletion(t *testing.T) {
	cleanup := setupMCPDatabase(t)
	defer cleanup()
	root := t.TempDir()
	engine := &fakeVideoDownloadEngine{}
	downloader := NewLocalVideoDownloader(VideoDownloaderDependencies{DownloadsDir: root, Engine: engine})
	record := database.BrowseRecord{ID: "18446744073709551615", Title: "视频", Author: "作者", VideoURL: "https://example.test/video?token=a%2Fb", BrowseTime: time.Now()}
	if err := database.NewBrowseHistoryRepository().Create(&record); err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, format := range []string{"original", "xWT111", "xWT98"} {
		record.FileFormat = format
		record.Resolution = "720x1280"
		result, err := downloader.DownloadCaptured(context.Background(), record, false)
		if err != nil {
			t.Fatal(err)
		}
		if result.Skipped || paths[result.RelativePath] {
			t.Fatal("another format's completion suppressed the selected download")
		}
		paths[result.RelativePath] = true
		parsed, _ := url.Parse(engine.url)
		expected := format
		if format == "original" {
			expected = ""
		}
		if parsed.Query().Get("X-snsvideoflag") != expected || !strings.Contains(engine.url, "token=a%2Fb") {
			t.Fatal("selected format or signed query lost")
		}
		if format != "original" && !strings.Contains(result.RelativePath, format) {
			t.Fatal("format suffix missing")
		}
	}
	repeated, err := downloader.DownloadCaptured(context.Background(), record, false)
	if err != nil || !repeated.Skipped {
		t.Fatal("same format completion was not reused")
	}
	original, err := downloader.Download(context.Background(), VideoDownloadRequest{RecordID: record.ID})
	if err != nil || !original.Skipped || strings.Contains(original.RelativePath, "xWT") {
		t.Fatal("MCP default selected a rendition completion")
	}
	record.Title, record.FileFormat, record.Resolution = record.ID, "xWT156", "1280x960"
	untitled, err := downloader.DownloadCaptured(context.Background(), record, false)
	if err != nil || filepath.Base(untitled.RelativePath) != record.ID+"_xWT156_1280x960.mp4" {
		t.Fatal("untitled page video did not retain the legacy ID and quality filename")
	}
}

func TestCapturedVideoUsesLegacyFilenameRulesAndCustomTemplates(t *testing.T) {
	cleanup := setupMCPDatabase(t)
	defer cleanup()
	for _, tc := range []struct {
		name, title, template, format, resolution, want string
		includeID                                       bool
	}{
		{name: "title by default", title: "原始视频标题", format: "xWT111", resolution: "720x1280", want: "原始视频标题_xWT111_720x1280.mp4"},
		{name: "original uses legacy quality label", title: "原始视频标题", format: "original", resolution: "1080x1920", want: "原始视频标题_quality_1080x1920.mp4"},
		{name: "resolution already in title", title: "视频_720x1280", format: "xWT111", resolution: "720x1280", want: "视频_720x1280.mp4"},
		{name: "template extension", title: "视频", template: "{author}_{title}.mp4", format: "xWT111", resolution: "720x1280", want: "作者_视频_xWT111_720x1280.mp4"},
		{name: "custom template overrides ID toggle", title: "原始视频标题", template: "{author}_{title}_{duration}_{size}", format: "xWT111", resolution: "720x1280", includeID: true, want: "作者_原始视频标题_12s_3.00 MB_xWT111_720x1280.mp4"},
		{name: "missing publication date stays absent", title: "原始视频标题", template: "{date}_{author}_{title}", format: "xWT111", resolution: "720x1280", want: "作者_原始视频标题_xWT111_720x1280.mp4"},
		{name: "explicit video ID template", title: "原始视频标题", template: "{title}_{video_id}", format: "xWT111", resolution: "720x1280", want: "原始视频标题_video-123_xWT111_720x1280.mp4"},
		{name: "optional video ID", title: "原始视频标题", includeID: true, format: "xWT111", resolution: "720x1280", want: "原始视频标题_video-123_xWT111_720x1280.mp4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings := database.DefaultSettings()
			settings.DownloadFilenameWithVideoID = tc.includeID
			if err := database.NewSettingsRepository().Save(settings); err != nil {
				t.Fatal(err)
			}
			d := NewLocalVideoDownloader(VideoDownloaderDependencies{
				Config: &config.Config{DownloadFilenameTemplate: tc.template}, DownloadsDir: t.TempDir(), Engine: &fakeVideoDownloadEngine{},
			})
			record := database.BrowseRecord{ID: "video-123", Title: tc.title, Author: "作者", Duration: 12000, Size: 3 * 1024 * 1024,
				VideoURL: "https://example.test/video", FileFormat: tc.format, Resolution: tc.resolution, BrowseTime: time.Now()}
			result, err := d.DownloadCaptured(context.Background(), record, true)
			if err != nil {
				t.Fatal(err)
			}
			if got := filepath.Base(result.RelativePath); got != tc.want {
				t.Fatalf("filename = %q, want %q", got, tc.want)
			}
			stored, err := database.NewDownloadRecordRepository().GetByID(result.DownloadRecordID)
			if err != nil || stored == nil || stored.Title != tc.title {
				t.Fatal("filename projection replaced the source title")
			}
		})
	}
}

func TestCapturedCoverDoesNotCompleteOrDecryptTheVideo(t *testing.T) {
	cleanup := setupMCPDatabase(t)
	defer cleanup()
	root := t.TempDir()
	engine := &fakeVideoDownloadEngine{}
	downloader := NewLocalVideoDownloader(VideoDownloaderDependencies{DownloadsDir: root, Engine: engine})
	record := database.BrowseRecord{ID: "1", Title: "封面", Author: "../作者", CoverURL: "https://example.test/cover.jpg?token=a%2Fb", DecryptKey: "invalid-for-images"}
	if err := downloader.DownloadCover(context.Background(), record, false); err != nil {
		t.Fatal(err)
	}
	images, err := filepath.Glob(filepath.Join(root, "*", "*.jpg"))
	if err != nil || len(images) != 1 {
		t.Fatal("cover was not saved under the downloads directory")
	}
	if data, err := os.ReadFile(images[0]); err != nil || string(data) != "video" {
		t.Fatal("cover unexpectedly decrypted or modified")
	}
	if result, err := database.NewDownloadRecordRepository().GetByVideoID("1"); err != nil || result != nil {
		t.Fatal("cover incorrectly marked a video as downloaded")
	}
	engine.url = ""
	if err := downloader.DownloadCover(context.Background(), record, false); err != nil || engine.url != "" {
		t.Fatal("existing cover was not reused")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := downloader.DownloadCover(ctx, record, true); !errors.Is(err, context.Canceled) {
		t.Fatal("cover download ignored cancellation")
	}
}
