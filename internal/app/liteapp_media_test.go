package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"wx_channel/internal/config"
	"wx_channel/internal/database"
	"wx_channel/internal/liteapp"
	mcpserver "wx_channel/internal/mcp"
	"wx_channel/internal/services"
)

func TestLiveLiteAppMediaOptionsViaAssistant(t *testing.T) {
	base := os.Getenv("WX_CHANNEL_LIVE_MEDIA_ASSISTANT_URL")
	if base == "" {
		t.Skip("requires an already running authorized local test assistant")
	}
	parsed, err := url.Parse(base)
	if err != nil || parsed.Scheme != "http" || parsed.Hostname() != "127.0.0.1" {
		t.Fatal("live media test requires a loopback assistant")
	}
	dir := os.Getenv("WX_CHANNEL_LIVE_LITEAPP_OUTPUT")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(dir, "media.db")}); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/channels/feed/search?keyword="+url.QueryEscape("中国新闻"), nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal("local assistant search unavailable")
	}
	defer response.Body.Close()
	var result struct {
		Code int `json:"code"`
		Data struct {
			Data struct {
				Objects []json.RawMessage `json:"objectList"`
			} `json:"data"`
		} `json:"data"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&result) != nil || result.Code != 0 || len(result.Data.Data.Objects) == 0 {
		t.Fatal("local assistant returned no live video search results")
	}
	verifyLiveLiteAppMediaOptions(t, ctx, &config.Config{DownloadsDir: dir, DownloadConnections: 1}, dir, result.Data.Data.Objects)
}

// Opt-in live coverage: native finderSearch -> app selection validation -> real
// rendition downloads and cover, without relying on a manual page click.
func verifyLiveLiteAppMediaOptions(t *testing.T, ctx context.Context, cfg *config.Config, dir string, feeds []json.RawMessage) {
	t.Helper()
	var chosen *database.BrowseRecord
	var selectedMedia map[string]json.RawMessage
	var selectedSpecs []map[string]json.RawMessage
	field := func(object map[string]json.RawMessage, keys ...string) json.RawMessage {
		for _, key := range keys {
			if len(object[key]) > 0 {
				return object[key]
			}
		}
		return nil
	}
	for _, raw := range feeds {
		records, err := liteapp.DecodeResponse(string(raw), time.Now())
		if err != nil || len(records) != 1 || records[0].CoverURL == "" || records[0].Duration <= 0 {
			continue
		}
		var feed, desc map[string]json.RawMessage
		var media []map[string]json.RawMessage
		var specs []map[string]json.RawMessage
		if json.Unmarshal(raw, &feed) != nil || json.Unmarshal(field(feed, "objectDesc", "object_desc"), &desc) != nil || json.Unmarshal(desc["media"], &media) != nil || len(media) == 0 || json.Unmarshal(media[0]["spec"], &specs) != nil || len(specs) < 2 {
			continue
		}
		if chosen == nil || records[0].Duration < chosen.Duration {
			chosen = records[0]
			selectedMedia = media[0]
			selectedSpecs = specs
		}
	}
	if chosen == nil {
		t.Fatal("live search returned no video with two formats and a cover")
	}
	specs := make([]map[string]json.RawMessage, 0, len(selectedSpecs))
	for _, spec := range selectedSpecs {
		specs = append(specs, map[string]json.RawMessage{"fileFormat": field(spec, "fileFormat", "file_format"), "width": spec["width"], "height": spec["height"]})
	}
	media := map[string]any{"url": chosen.VideoURL, "decodeKey": chosen.DecryptKey, "thumbUrl": chosen.CoverURL, "videoPlayLen": chosen.Duration / 1000, "spec": specs}
	if full := field(selectedMedia, "fullUrl", "full_url"); len(full) > 0 {
		media["fullUrl"] = full
	}
	snapshot, err := json.Marshal(map[string]any{"id": chosen.ID, "contact": map[string]any{"nickname": chosen.Author}, "objectDesc": map[string]any{"mediaType": 4, "description": chosen.Title, "media": []any{media}}})
	if err != nil {
		t.Fatal(err)
	}
	store := liteapp.NewStore()
	downloader := mcpserver.NewLocalVideoDownloader(mcpserver.VideoDownloaderDependencies{Config: cfg, DownloadsDir: dir, Engine: services.NewGopeedService(dir)})
	for index := 0; index < 2; index++ {
		var format string
		if json.Unmarshal(specs[index]["fileFormat"], &format) != nil || format == "" {
			t.Fatal("live format identifier unavailable")
		}
		record, err := store.PrepareDownload(liteapp.PageDownload{RecordID: chosen.ID, Raw: string(snapshot), FileFormat: format, Action: "video"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		result, err := downloader.DownloadCaptured(ctx, *record, false)
		if err != nil || result.Skipped {
			t.Fatalf("live rendition download failed: %v", err)
		}
		file, err := os.Open(filepath.Join(dir, filepath.FromSlash(result.RelativePath)))
		if err != nil {
			t.Fatal(err)
		}
		header := make([]byte, 12)
		_, err = file.Read(header)
		file.Close()
		if err != nil || string(header[4:8]) != "ftyp" {
			t.Fatal("live rendition is not a decrypted MP4")
		}
		t.Logf("LIVE_MEDIA_FORMAT_OK format=%s bytes=%d", format, result.SizeBytes)
	}
	record, err := store.PrepareDownload(liteapp.PageDownload{RecordID: chosen.ID, Raw: string(snapshot), Action: "cover"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := downloader.DownloadCover(ctx, *record, false); err != nil {
		t.Fatal(err)
	}
	images, _ := filepath.Glob(filepath.Join(dir, "*", "*.jpg"))
	if len(images) == 0 {
		t.Fatal("live cover file missing")
	}
	image, err := os.ReadFile(images[0])
	if err != nil || !strings.HasPrefix(http.DetectContentType(image), "image/") {
		t.Fatal("live cover is not an image")
	}
	t.Logf("LIVE_MEDIA_COVER_OK bytes=%d", len(image))
}
