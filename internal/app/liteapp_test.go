package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	python, fridaDir := os.Getenv("WX_CHANNEL_LIVE_LITEAPP_PYTHON"), os.Getenv("WX_CHANNEL_LIVE_LITEAPP_FRIDA")
	if python == "" || fridaDir == "" {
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
	app := &App{Cfg: cfg, LiteAppOptions: liteapp.Options{Python: python, FridaDir: fridaDir}, RuntimeDiagnostics: api.NewRuntimeDiagnostics(cfg)}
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
