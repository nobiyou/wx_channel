package app

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"wx_channel/internal/api"
	"wx_channel/internal/config"
	"wx_channel/internal/database"
	"wx_channel/internal/liteapp"
	mcpserver "wx_channel/internal/mcp"
	"wx_channel/internal/router"
	"wx_channel/internal/websocket"
)

func TestLiteAppSearchRequestAcceptsExistingCallers(t *testing.T) {
	for name, body := range map[string]any{
		"http-mcp": websocket.SearchContactBody{Keyword: "测试", Type: 3, NextMarker: "cursor%2B"},
		"cloud":    json.RawMessage(`{"keyword":"测试","type":3,"next_marker":"cursor%2B"}`),
	} {
		t.Run(name, func(t *testing.T) {
			request, err := liteAppSearchRequest(body)
			if err != nil || request.Keyword != "测试" || request.Type != 3 || request.NextMarker != "cursor%2B" {
				t.Fatal("existing caller's search request changed")
			}
		})
	}
	if _, err := liteAppSearchRequest(json.RawMessage(`{"type":"video"}`)); err == nil {
		t.Fatal("malformed search request accepted")
	}
}

// Opt-in: exercises the real app startup and unchanged HTTP search handlers,
// through the private helper pipe and native page's original finderSearch.
func TestLiveLiteAppSearchIntegration(t *testing.T) {
	dll := os.Getenv("WX_CHANNEL_LIVE_LITEAPP_DLL")
	if dll == "" {
		t.Skip("requires authorized local LiteApp runtime")
	}
	dir := os.Getenv("WX_CHANNEL_LIVE_LITEAPP_OUTPUT")
	if dir == "" {
		dir = t.TempDir()
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(dir, "search-records.db")}); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	cfg := &config.Config{Port: 2125, DownloadsDir: dir}
	hub := websocket.NewHub()
	app := &App{Cfg: cfg, WSHub: hub, LiteAppOptions: liteapp.Options{DLL: dll}, RuntimeDiagnostics: api.NewRuntimeDiagnostics(cfg)}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	stop := app.startNativeCapture(ctx)
	defer stop()
	routes := router.NewAPIRouterWithRuntimeDiagnostics(cfg, hub, nil, app.RuntimeDiagnostics)
	deadline := time.NewTimer(60 * time.Second)
	defer deadline.Stop()
	for {
		if _, err := hub.GetClientForKey("key:channels:contact_list"); err == nil {
			break
		}
		select {
		case <-deadline.C:
			t.Fatalf("native search not ready: %+v", app.RuntimeDiagnostics.Snapshot().NativeCapture)
		case <-ctx.Done():
			t.Fatal("capture deadline exceeded")
		case <-time.After(250 * time.Millisecond):
		}
	}
	t.Log("LIVE_SEARCH_READY")
	type feed struct {
		ID      string `json:"id"`
		Contact struct {
			Username string `json:"username"`
		} `json:"contact"`
	}
	type result struct {
		Code int `json:"code"`
		Data struct {
			ErrCode int `json:"errCode"`
			Data    struct {
				Base struct {
					Ret int `json:"Ret"`
				} `json:"BaseResponse"`
				Info    []feed `json:"infoList"`
				Objects []feed `json:"objectList"`
				Cursor  string `json:"lastBuff"`
			} `json:"data"`
		} `json:"data"`
	}
	for _, spec := range []struct{ kind, keyword, path string }{{"video", "中国新闻", "feed"}, {"account", "央视新闻", "contact"}} {
		seen := map[string]bool{}
		cursor := ""
		for page := 1; page <= 2; page++ {
			query := url.Values{"keyword": {spec.keyword}, "page_size": {"5"}, "next_marker": {cursor}}
			request := httptest.NewRequest(http.MethodGet, "/api/channels/"+spec.path+"/search?"+query.Encode(), nil).WithContext(ctx)
			w := httptest.NewRecorder()
			routes.ServeHTTP(w, request)
			var r result
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Code != 0 || r.Data.ErrCode != 0 || r.Data.Data.Base.Ret != 0 {
				t.Fatalf("search failed: kind=%s page=%d HTTP=%d", spec.kind, page, w.Code)
			}
			items := r.Data.Data.Objects
			if spec.kind == "account" {
				items = r.Data.Data.Info
			}
			added := 0
			for _, item := range items {
				id := item.ID
				if spec.kind == "account" {
					id = item.Contact.Username
				}
				if id != "" && !seen[id] {
					seen[id] = true
					added++
				}
			}
			if len(items) == 0 || added == 0 {
				t.Fatalf("empty/repeated results: kind=%s page=%d", spec.kind, page)
			}
			t.Logf("LIVE_SEARCH_HTTP_OK kind=%s page=%d count=%d new=%d", spec.kind, page, len(items), added)
			if spec.kind == "video" && page == 1 && os.Getenv("WX_CHANNEL_LIVE_LITEAPP_MEDIA") == "1" {
				var sources struct {
					Data struct {
						Data struct {
							Objects []json.RawMessage `json:"objectList"`
						} `json:"data"`
					} `json:"data"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &sources); err != nil {
					t.Fatal(err)
				}
				verifyLiveLiteAppMediaOptions(t, ctx, cfg, dir, sources.Data.Data.Objects)
			}
			cursor = r.Data.Data.Cursor
			if page == 1 && cursor == "" {
				t.Fatal("search pagination cursor missing")
			}
		}
	}
	verifyLiveMCPSearch(t, ctx, cfg, hub, dir)
	records, err := database.NewBrowseHistoryRepository().GetRecent(500)
	status := app.RuntimeDiagnostics.Snapshot().NativeCapture
	if err != nil || len(records) == 0 || status.Responses == 0 || status.Records == 0 {
		t.Fatalf("native API capture did not reach the original browse repository: responses=%d records=%d err=%v", status.Responses, len(records), err)
	}
	var chosen *database.BrowseRecord
	for index := range records {
		record := &records[index]
		if record.Duration > 0 && record.VideoURL != "" && (chosen == nil || record.Duration < chosen.Duration) {
			chosen = record
		}
	}
	if chosen == nil {
		t.Fatal("no captured video has usable download metadata")
	}
	t.Logf("LIVE_NATIVE_CAPTURE_OK responses=%d records=%d buttons=%d shortest_duration_ms=%d", status.Responses, len(records), status.PageButtons, chosen.Duration)
	verifyLiveLiteAppDownload(t, ctx, cfg, dir, chosen)
	stop()
	if state := app.RuntimeDiagnostics.Snapshot().NativeCapture.State; state != "stopped" {
		t.Fatalf("native bridge did not stop cleanly: %s", state)
	}
	if hub.ClientCount() != 0 {
		t.Fatal("native search client survived shutdown")
	}
}

func verifyLiveMCPSearch(t *testing.T, ctx context.Context, cfg *config.Config, hub *websocket.Hub, dir string) {
	t.Helper()
	// The isolated listener uses a test-only credential and never reads the
	// running assistant's token or creates a token file.
	t.Setenv("WX_CHANNEL_MCP_TOKEN", "")
	mcpCfg := *cfg
	mcpCfg.MCPPort, mcpCfg.MCPToken = 2147, "liteapp-integration-test-only"
	server, err := mcpserver.NewServer(mcpserver.Dependencies{Config: &mcpCfg, DownloadsDir: dir, Hub: hub})
	if err != nil {
		t.Fatal("cannot initialize isolated MCP server")
	}
	serverCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- server.Start(serverCtx) }()
	defer func() {
		cancel()
		shutdownCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := server.Shutdown(shutdownCtx); err != nil {
			t.Error("isolated MCP shutdown failed")
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error("isolated MCP listener failed")
			}
		case <-shutdownCtx.Done():
			t.Error("isolated MCP listener survived shutdown")
		}
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		connection, err := net.DialTimeout("tcp", "127.0.0.1:2147", 100*time.Millisecond)
		if err == nil {
			connection.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("isolated MCP listener not ready")
		}
		time.Sleep(50 * time.Millisecond)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "liteapp-integration", Version: "test"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: server.Endpoint(), HTTPClient: &http.Client{Transport: liteappTestBearer{token: mcpCfg.MCPToken}},
	}, nil)
	if err != nil {
		t.Fatal("isolated MCP connection failed")
	}
	defer session.Close()
	for _, spec := range []struct{ kind, keyword, tool, id string }{
		{"video", "中国新闻", "search_channel_videos", "object_id"},
		{"account", "央视新闻", "search_channel_accounts", "username"},
	} {
		seen := map[string]bool{}
		cursor := ""
		for page := 1; page <= 2; page++ {
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: spec.tool, Arguments: map[string]any{"keyword": spec.keyword, "next_marker": cursor}})
			if err != nil || result.IsError {
				t.Fatalf("MCP search failed: kind=%s page=%d", spec.kind, page)
			}
			encoded, err := json.Marshal(result.StructuredContent)
			if err != nil {
				t.Fatal("invalid MCP structured content")
			}
			for _, forbidden := range []string{`"decodeKey"`, `"videoUrl"`, `"cookie"`, `"token"`, "/stodownload?"} {
				if strings.Contains(string(encoded), forbidden) {
					t.Fatal("private fields leaked through MCP search")
				}
			}
			var output struct {
				Source    string `json:"source"`
				Freshness string `json:"freshness"`
				Data      struct {
					Items      []map[string]any `json:"items"`
					Count      int              `json:"count"`
					HasMore    bool             `json:"has_more"`
					NextMarker string           `json:"next_marker"`
				} `json:"data"`
			}
			if json.Unmarshal(encoded, &output) != nil || output.Source != "live_wechat_page" || output.Freshness != "live" || output.Data.Count != len(output.Data.Items) {
				t.Fatal("MCP live search contract changed")
			}
			added := 0
			for _, item := range output.Data.Items {
				if id, ok := item[spec.id].(string); ok && id != "" && !seen[id] {
					seen[id] = true
					added++
				}
			}
			if len(output.Data.Items) == 0 || added == 0 || (page == 1 && (!output.Data.HasMore || output.Data.NextMarker == "")) {
				t.Fatalf("MCP search empty/repeated or cursor missing: kind=%s page=%d", spec.kind, page)
			}
			t.Logf("LIVE_SEARCH_MCP_OK kind=%s page=%d count=%d new=%d", spec.kind, page, len(output.Data.Items), added)
			cursor = output.Data.NextMarker
		}
	}
}

type liteappTestBearer struct{ token string }

func (b liteappTestBearer) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(clone)
}
