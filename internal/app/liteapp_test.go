package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wx_channel/internal/api"
	"wx_channel/internal/config"
	"wx_channel/internal/database"
	"wx_channel/internal/liteapp"
	mcpserver "wx_channel/internal/mcp"
	"wx_channel/internal/router"
	"wx_channel/internal/services"
	"wx_channel/internal/websocket"
)

func TestNativeCaptureDisabledByDefault(t *testing.T) {
	app := &App{RuntimeDiagnostics: api.NewRuntimeDiagnostics(&config.Config{})}
	stop := app.startNativeCapture(context.Background())
	defer stop()
	if got := app.RuntimeDiagnostics.Snapshot().NativeCapture.State; got != "disabled" {
		t.Fatalf("unexpected capture state: %s", got)
	}
}

// This opt-in test uses the production startup, repository, console router and
// downloader. It never installs dependencies or changes the proxy/WeChat config.
func TestLiveLiteAppCaptureIntegration(t *testing.T) {
	dll := os.Getenv("WX_CHANNEL_LIVE_LITEAPP_DLL")
	if dll == "" {
		t.Skip("requires explicitly authorized local LiteApp capture runtime")
	}
	dir := os.Getenv("WX_CHANNEL_LIVE_LITEAPP_OUTPUT")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(dir, "records.db")}); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	cfg := &config.Config{Port: 2125, DownloadsDir: dir, DownloadConnections: 1}
	app := &App{Cfg: cfg, LiteAppOptions: liteapp.Options{DLL: dll}, RuntimeDiagnostics: api.NewRuntimeDiagnostics(cfg)}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	stop := app.startNativeCapture(ctx)
	defer stop()
	apiRouter := router.NewAPIRouterWithRuntimeDiagnostics(cfg, websocket.NewHub(), nil, app.RuntimeDiagnostics)
	readyLogged := false
	startedAt := time.Now()
	for {
		status := app.RuntimeDiagnostics.Snapshot().NativeCapture
		if status.State == "ready" && !readyLogged {
			t.Log("LIVE_CAPTURE_READY")
			readyLogged = true
		}
		switch status.State {
		case "unsupported_runtime", "dependency_unavailable", "capture_failed", "helper_failed", "invalid_options", "waiting_restart":
			t.Fatalf("capture unavailable: %s", status.State)
		}
		if status.Responses > 0 && status.Records > 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("no live response captured; last state=%s", status.State)
		case <-time.After(500 * time.Millisecond):
		}
	}
	w := httptest.NewRecorder()
	apiRouter.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/browse?pageSize=50", nil))
	var result struct {
		Success bool `json:"success"`
		Data    struct {
			Items []database.BrowseRecord `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || !result.Success || len(result.Data.Items) == 0 {
		t.Fatal("live captures not available through assistant browse API")
	}
	records := result.Data.Items
	var chosen *database.BrowseRecord
	for _, record := range records {
		if !record.UpdatedAt.Before(startedAt) && (chosen == nil || (record.Duration > 0 && (chosen.Duration <= 0 || record.Duration < chosen.Duration))) {
			copy := record
			chosen = &copy
		}
	}
	if chosen == nil {
		t.Fatal("browse API did not return a capture from this run")
	}
	t.Logf("LIVE_BROWSE_API_OK records=%d sample_author=%s duration_ms=%d", len(records), chosen.Author, chosen.Duration)
	verifyLiveLiteAppDownload(t, ctx, cfg, dir, chosen)
}

func verifyLiveLiteAppDownload(t *testing.T, ctx context.Context, cfg *config.Config, dir string, chosen *database.BrowseRecord) {
	t.Helper()
	if os.Getenv("WX_CHANNEL_LIVE_LITEAPP_DOWNLOAD") != "1" {
		return
	}
	downloadCtx, downloadCancel := context.WithTimeout(ctx, 90*time.Second)
	defer downloadCancel()
	downloader := mcpserver.NewLocalVideoDownloader(mcpserver.VideoDownloaderDependencies{Config: cfg, DownloadsDir: dir, Engine: services.NewGopeedService(dir)})
	download, err := downloader.Download(downloadCtx, mcpserver.VideoDownloadRequest{RecordID: chosen.ID})
	if err != nil {
		t.Fatalf("live download failed: %v", err)
	}
	path := filepath.Join(dir, filepath.FromSlash(download.RelativePath))
	file, err := os.Open(path)
	if err != nil {
		t.Fatal("downloaded file unavailable")
	}
	defer file.Close()
	header := make([]byte, 12)
	if _, err := file.Read(header); err != nil || string(header[4:8]) != "ftyp" {
		t.Fatal("download is not a decrypted MP4")
	}
	t.Logf("LIVE_DOWNLOAD_OK bytes=%d relative_path=%s", download.SizeBytes, download.RelativePath)
}

// Opt-in acceptance check for a real trusted page click, through the original
// app downloader and receipt channel. It only writes to its isolated test dir.
func TestLiveLiteAppPageDownloadIntegration(t *testing.T) {
	dll := os.Getenv("WX_CHANNEL_LIVE_LITEAPP_DLL")
	if dll == "" || os.Getenv("WX_CHANNEL_LIVE_LITEAPP_PAGE") != "1" {
		t.Skip("requires an authorized page-click validation session")
	}
	dir := os.Getenv("WX_CHANNEL_LIVE_LITEAPP_OUTPUT")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(dir, "page-records.db")}); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	cfg := &config.Config{Port: 2125, DownloadsDir: dir, DownloadConnections: 1}
	app := &App{Cfg: cfg, LiteAppOptions: liteapp.Options{DLL: dll}, RuntimeDiagnostics: api.NewRuntimeDiagnostics(cfg)}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	stop := app.startNativeCapture(ctx)
	defer stop()
	ready := false
	verifyMedia := os.Getenv("WX_CHANNEL_LIVE_LITEAPP_MEDIA") == "1"
	for ctx.Err() == nil {
		status := app.RuntimeDiagnostics.Snapshot().NativeCapture
		if status.PageButtons > 0 && !ready {
			ready = true
			t.Log("LIVE_NATIVE_PAGE_CLICK_READY")
		}
		records, err := database.NewDownloadRecordRepository().GetRecent(5)
		if err != nil {
			t.Fatal(err)
		}
		completed := 0
		for _, record := range records {
			if record.Status == database.DownloadStatusFailed {
				t.Fatal("page download failed")
			}
			if record.Status != database.DownloadStatusCompleted {
				continue
			}
			file, err := os.Open(record.FilePath)
			if err != nil {
				t.Fatal("page download file unavailable")
			}
			header := make([]byte, 12)
			_, err = file.Read(header)
			file.Close()
			if err != nil || string(header[4:8]) != "ftyp" {
				t.Fatal("page click did not produce a decrypted MP4")
			}
			completed++
			if verifyMedia {
				continue
			}
			t.Logf("LIVE_NATIVE_PAGE_DOWNLOAD_OK bytes=%d", record.FileSize)
			// Give the real page one receipt cycle before disposing its controls.
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
			return
		}
		if verifyMedia && completed >= 2 {
			covers, err := filepath.Glob(filepath.Join(dir, "*", "*.jpg"))
			if err != nil {
				t.Fatal(err)
			}
			if len(covers) > 0 {
				data, err := os.ReadFile(covers[0])
				if err != nil || !strings.HasPrefix(http.DetectContentType(data), "image/") {
					t.Fatal("cover is not an image")
				}
				t.Logf("LIVE_NATIVE_PAGE_MEDIA_OK videos=%d covers=%d", completed, len(covers))
				time.Sleep(2 * time.Second)
				return
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(250 * time.Millisecond):
		}
	}
	t.Fatalf("no page click completed; mounted=%t", ready)
}
