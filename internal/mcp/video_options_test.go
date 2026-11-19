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
