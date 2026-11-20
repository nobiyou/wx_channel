package mcpserver

import (
	"context"
	"testing"

	"wx_channel/internal/database"
)

type progressVideoEngine struct{ fakeVideoDownloadEngine }

func (e *progressVideoEngine) DownloadSync(ctx context.Context, url, path string, connections int, headers map[string]string, progress func(float64, int64, int64)) (string, error) {
	if progress != nil {
		progress(.5, 50, 100)
		progress(1, 100, 100)
	}
	return e.fakeVideoDownloadEngine.DownloadSync(ctx, url, path, connections, headers, nil)
}

func TestPageVideoAndCoverForwardEngineProgressWithoutChangingCompletion(t *testing.T) {
	cleanup := setupMCPDatabase(t)
	defer cleanup()
	var calls int
	d := NewLocalVideoDownloader(VideoDownloaderDependencies{DownloadsDir: t.TempDir(), Engine: &progressVideoEngine{},
		OnProgress: func(fraction float64, downloaded, total int64) {
			calls++
			if fraction != float64(downloaded)/float64(total) {
				t.Error("engine progress was changed")
			}
		},
	})
	record := database.BrowseRecord{ID: "1", Title: "测试", Author: "作者", VideoURL: "https://example.test/video", CoverURL: "https://example.test/cover"}
	if result, err := d.DownloadCaptured(context.Background(), record, false); err != nil || result.Status != database.DownloadStatusCompleted {
		t.Fatal("video completion changed", result, err)
	}
	if err := d.DownloadCover(context.Background(), record, false); err != nil {
		t.Fatal(err)
	}
	if calls != 4 {
		t.Fatalf("video/cover progress callbacks did not reach the app: %d", calls)
	}
	if _, err := d.DownloadCaptured(context.Background(), record, false); err != nil {
		t.Fatal(err)
	}
	if calls != 4 {
		t.Fatal("skipped existing file invented transfer progress")
	}
}
