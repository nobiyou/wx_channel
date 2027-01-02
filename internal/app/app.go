package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/fatih/color"
	"github.com/qtgolang/SunnyNet/SunnyNet"
	"github.com/qtgolang/SunnyNet/public"

	"wx_channel/internal/api"
	"wx_channel/internal/assets"
	"wx_channel/internal/cloud"
	"wx_channel/internal/config"
	"wx_channel/internal/database"
	"wx_channel/internal/finderconfig"
	"wx_channel/internal/handlers"
	"wx_channel/internal/lifecycle"
	mcpserver "wx_channel/internal/mcp"
	"wx_channel/internal/officialaccount"
	"wx_channel/internal/router"
	"wx_channel/internal/services"
	"wx_channel/internal/storage"
	"wx_channel/internal/utils"
	"wx_channel/internal/websocket"
	"wx_channel/pkg/certificate"
)

// App 结构体，用于保存依赖项和状态
type App struct {
	Sunny          *SunnyNet.Sunny
	Cfg            *config.Config
	Version        string
	Port           int
	CurrentPageURL  string
	LogInitMsg      string
	FinderWebReport *finderconfig.WebReport

	// 管理器
	FileManager *storage.FileManager

	// 处理器
	APIHandler        *handlers.APIHandler
	UploadHandler     *handlers.UploadHandler
	RecordHandler     *handlers.RecordHandler
	ScriptHandler     *handlers.ScriptHandler
	BatchHandler      *handlers.BatchHandler
	ConsoleAPIHandler *handlers.ConsoleAPIHandler
	WebSocketHandler  *handlers.WebSocketHandler
	StaticFileHandler *handlers.StaticFileHandler

	// 服务
	WSHub                  *websocket.Hub
	SearchService          *api.SearchService
	RadarService           *services.RadarService  // 自动轮询雷达
	GopeedService          *services.GopeedService // Add GopeedService
	ArticleArchiveHandler  *handlers.ArticleArchiveHandler
	CloudConnector         *cloud.Connector
	OfficialAccountService *officialaccount.Service
	RuntimeDiagnostics     *api.RuntimeDiagnostics
	Lifecycle              *lifecycle.Manager
	MCPGateway             *mcpserver.Server

	// 路由器
	APIRouter *router.APIRouter

	// 拦截器
	requestInterceptors  []router.Interceptor
	responseInterceptors []router.Interceptor
}

// 全局变量，用于将 SunnyNet C 风格回调桥接到 App 方法
var globalApp *App

// NewApp 创建并初始化一个新的 App 实例
func NewApp(cfgParam *config.Config) *App {
	app := &App{
		Sunny:   SunnyNet.NewSunny(),
		Cfg:     cfgParam,
		Version: "?t=" + cfgParam.Version,
		Port:    cfgParam.Port,
	}

	// 设置全局实例用于回调桥接
	globalApp = app

	// 初始化日志
	app.printTitle()
	if app.Cfg.LogFile != "" {
		if err := utils.InitLoggerWithRotation(utils.INFO, app.Cfg.LogFile, app.Cfg.MaxLogSizeMB); err != nil {
			utils.Warn("日志文件初始化失败: %v；继续使用已有日志输出", err)
		} else {
			app.LogInitMsg = fmt.Sprintf("日志已初始化: %s (最大 %dMB)", app.Cfg.LogFile, app.Cfg.MaxLogSizeMB)
		}
	}
	utils.LogConfigLoad("config.yaml", true)

	// 尽早初始化 WebSocket Hub，以确保它对 APIRouter 可用
	app.WSHub = websocket.NewHub()

	// 根据配置设置负载均衡选择器
	app.configureLoadBalancer()

	return app
}

// initDownloadRecords 初始化下载记录系统
func (app *App) initDownloadRecords() error {
	downloadsDir, err := utils.ResolveDownloadDir(app.Cfg.DownloadsDir)
	if err != nil {
		return fmt.Errorf("解析下载目录失败: %v", err)
	}

	app.FileManager, err = storage.NewFileManager(downloadsDir)
	if err != nil {
		return fmt.Errorf("创建文件管理器失败: %v", err)
	}

	// Initialize Database
	dbPath := filepath.Join(downloadsDir, "records.db")
	if err := database.Initialize(&database.Config{DBPath: dbPath}); err != nil {
		return fmt.Errorf("初始化数据库失败: %v", err)
	}

	// Initialize Gopeed Service
	app.GopeedService = services.NewGopeedService(downloadsDir)
	// app.GopeedService.Start() // Removed

	return nil
}

func (app *App) logFinderWebStartup() {
	report := app.FinderWebReport
	if report == nil || !report.Enabled {
		return
	}
	utils.LogFileInfo("设备标识已确认: %s", app.Cfg.MachineID)

	if report.DiscoverErr != nil {
		if runtime.GOOS == "darwin" {
			utils.Warn("[微信视频号配置] 无法确认网页模式，%v。助手将在后台重试。", report.DiscoverErr)
			return
		}
		utils.LogFileInfo("[微信视频号配置] 发现配置异常: %v", report.DiscoverErr)
		utils.Info("✓ 网页兼容模式(web)已就绪 (未检测到新版 LiteApp 配置，旧版微信可直接代理使用)")
		return
	}

	allResults := report.StatusResults
	if len(allResults) == 0 {
		allResults = report.Results
	} else {
		// 合并已应用的结果状态，确保日志记录完整
		merged := make([]finderconfig.Result, 0, len(allResults))
		appliedByPath := make(map[string]finderconfig.Result, len(report.Results))
		for _, r := range report.Results {
			appliedByPath[r.PathKey()] = r
		}
		for _, r := range allResults {
			if applied, ok := appliedByPath[r.PathKey()]; ok {
				merged = append(merged, applied)
			} else {
				merged = append(merged, r)
			}
		}
		allResults = merged
	}

	for _, r := range allResults {
		utils.LogFileInfo("[微信视频号配置] %s | handleFinder=%t -> %t | 已修改=%t | 备份=%t (%s)",
			r.Path, r.Before, r.After, r.Changed, r.HasBackup, r.Backup)
	}

	if runtime.GOOS == "darwin" {
		logDarwinFinderWebStatus(report)
		return
	}
	if report.UnclosedCount > 0 {
		utils.Warn("[微信视频号配置] 当前为 web 模式，检测到 %d 份微信配置尚未关闭 LiteApp（handleFinder=true）；请完全退出微信，后台每5秒检测并在退出后自动关闭", report.UnclosedCount)
		return
	}
	if report.ApplyErr != nil {
		utils.LogFileInfo("[微信视频号配置] 应用配置检查返回: %v", report.ApplyErr)
		utils.Warn("[微信视频号配置] 检查微信配置时出现提示: %v；助手已继续启动", report.ApplyErr)
		return
	}
	if report.ChangedCount > 0 {
		utils.Info("✓ 网页兼容模式(web)已就绪 | 已自动关闭 %d 份配置的 LiteApp 接管 (共 %d 份，详情见日志)", report.ChangedCount, len(allResults))
	} else {
		utils.Info("✓ 网页兼容模式(web)已就绪 | 已核对 %d 份微信配置 (均已关闭 LiteApp)", len(allResults))
	}
}

func logDarwinFinderWebStatus(report *finderconfig.WebReport) {
	if report.ApplyErr != nil {
		if report.ChangedCount > 0 {
			utils.Warn("[微信视频号配置] 已修改 %d 份配置，其余配置未完成，%v。助手将在后台重试。", report.ChangedCount, report.ApplyErr)
		} else {
			utils.Warn("[微信视频号配置] 无法确认网页模式，%v。助手将在后台重试。", report.ApplyErr)
		}
		return
	}
	if len(report.Results) == 0 {
		utils.Warn("[微信视频号配置] 未核对到网页模式配置，助手将在后台重试。")
		return
	}
	utils.Info("[微信视频号配置] 已核对 %d 份配置，已修改 %d 份，均为 handleFinder=false。请打开视频号验证连接。", len(report.Results), report.ChangedCount)
}

func (app *App) initOfficialAccountService() error {
	downloadsDir, err := utils.ResolveDownloadDir(app.Cfg.DownloadsDir)
	if err != nil {
		return fmt.Errorf("解析公众号凭证目录失败: %v", err)
	}
	service, err := officialaccount.NewService(filepath.Join(downloadsDir, "mp.json"))
	if err != nil {
		return err
	}
	if err := service.SetCatalogRepository(database.NewOfficialAccountRepository()); err != nil {
		return fmt.Errorf("初始化公众号文章索引失败: %w", err)
	}
	service.SetAPIOrigin(fmt.Sprintf("http://127.0.0.1:%d", app.Port+1))
	app.OfficialAccountService = service
	return nil
}

// Run 启动应用
func (app *App) Run() {
	os_env := runtime.GOOS

	// 确保端口设置正确
	app.Sunny.SetPort(app.Port)

	done := make(chan struct{})
	lifecycleCtx, lifecycleCancel := context.WithCancel(context.Background())
	defer lifecycleCancel()
	defer database.Close()
	signalChan := make(chan os.Signal, 1)
	signal.Notify(signalChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-signalChan
		color.Red("\n正在关闭服务...%v\n\n", sig)
		utils.LogSystemShutdown(fmt.Sprintf("收到信号: %v", sig))
		lifecycleCancel()
		close(done)
	}()

	// 启动时检查更新 (移到这里以确保尽早执行)
	go func() {
		time.Sleep(2 * time.Second) // 缩短等待时间
		utils.LogFileInfo("正在检查更新...")
		vService := services.NewVersionService()
		result, err := vService.CheckUpdate()
		if err != nil {
			utils.Warn("检查更新失败: %v", err)
			return
		}

		if result.HasUpdate {
			utils.PrintSeparator()
			color.Green("🚀 发现新版本 available: v%s", result.LatestVersion)
			color.Green("⬇️ 下载地址: %s", result.DownloadURL)
			utils.PrintSeparator()
		} else {
			utils.LogFileInfo("当前已是最新版本: v%s", result.CurrentVersion)
		}
	}()

	if err := app.initDownloadRecords(); err != nil {
		utils.HandleError(err, "初始化下载记录系统")
	} else {
		if app.LogInitMsg != "" {
			utils.Info("%s", app.LogInitMsg)
			app.LogInitMsg = ""
		}
	}
	app.logFinderWebStartup()
	if err := app.initOfficialAccountService(); err != nil {
		utils.HandleError(err, "初始化公众号采集服务")
	} else {
		utils.LogFileInfo("✓ 公众号文章采集服务已就绪")
	}

	app.printEnvConfig()

	app.WebSocketHandler = handlers.NewWebSocketHandler()

	// 初始化雷达服务实例（始终创建，按配置决定是否启动）
	queueService := services.NewQueueService()
	radarRepo := database.NewRadarRepository()
	app.RadarService = services.NewRadarService(radarRepo, queueService, app.WSHub)
	app.ConsoleAPIHandler = handlers.NewConsoleAPIHandler(app.Cfg, app.WSHub, app.RadarService)

	// 初始化新的 API 路由器
	app.RuntimeDiagnostics = api.NewRuntimeDiagnostics(app.Cfg)
	app.APIRouter = router.NewAPIRouterWithRuntimeDiagnostics(app.Cfg, app.WSHub, app.Sunny, app.RuntimeDiagnostics)
	app.Lifecycle = lifecycle.NewDefaultManagerWithAutoOpen(app.WSHub, app.Cfg.AutoOpenChannels)
	app.RuntimeDiagnostics.SetLifecycleProvider(app.Lifecycle.Snapshot)
	if app.Cfg.MCPEnabled {
		downloadsDir, err := app.Cfg.GetResolvedDownloadsDir()
		if err != nil {
			utils.Warn("MCP 服务未启动：解析下载目录失败: %v", err)
		} else {
			videoDownloader := mcpserver.NewLocalVideoDownloader(mcpserver.VideoDownloaderDependencies{
				Config:       app.Cfg,
				DownloadsDir: downloadsDir,
				Engine:       app.GopeedService,
			})
			gateway, err := mcpserver.NewServer(mcpserver.Dependencies{
				Config:             app.Cfg,
				DownloadsDir:       downloadsDir,
				VideoDownload:      videoDownloader.Download,
				Hub:                app.WSHub,
				RuntimeDiagnostics: app.RuntimeDiagnostics,
				Version:            app.Cfg.Version,
			})
			if err != nil {
				utils.Warn("MCP 服务未启动: %v", err)
			} else {
				app.MCPGateway = gateway
				go func() {
					if err := gateway.Start(lifecycleCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
						utils.Warn("MCP 服务停止或启动失败: %v", err)
					}
				}()
				utils.Info("✓ 本地 MCP 服务已启用: %s", gateway.Endpoint())
			}
		}
	} else {
		utils.LogFileInfo("本地 MCP 服务未启用 (mcp_enabled: false)")
	}
	if app.OfficialAccountService != nil {
		app.APIRouter.SetOfficialAccountService(app.OfficialAccountService)
	}
	if app.OfficialAccountService != nil && app.GopeedService != nil && app.Cfg != nil {
		app.ArticleArchiveHandler = handlers.NewArticleArchiveHandler(
			app.OfficialAccountService,
			app.GopeedService,
			func() (string, error) {
				return app.Cfg.GetResolvedDownloadsDir()
			},
		)
		app.ArticleArchiveHandler.SetConnections(app.Cfg.DownloadConnections)
		app.APIRouter.SetArticleArchiveHandler(app.ArticleArchiveHandler)
	}

	// 初始化静态文件处理器
	app.StaticFileHandler = handlers.NewStaticFileHandler()

	// 初始化业务处理器
	app.APIHandler = handlers.NewAPIHandler(app.Cfg)
	app.UploadHandler = handlers.NewUploadHandler(app.Cfg, app.WSHub, app.GopeedService)
	app.RecordHandler = handlers.NewRecordHandler(app.Cfg)

	// BatchHandler (Injecting GopeedService)
	app.BatchHandler = handlers.NewBatchHandler(app.Cfg, app.GopeedService)

	// ScriptHandler
	app.ScriptHandler = handlers.NewScriptHandler(
		app.Cfg,
		assets.CoreJS,
		assets.DecryptJS,
		assets.DownloadJS,
		assets.HomeJS,
		assets.FeedJS,
		assets.ProfileJS,
		assets.BatchDownloadJS,
		assets.ZipJS,
		assets.FileSaverJS,
		assets.MittJS,
		assets.EventbusJS,
		assets.UtilsJS,
		assets.APIClientJS,
		assets.KeepAliveJS,
		app.Version,
	)
	app.ScriptHandler.SetOfficialAccountScript(
		assets.OfficialAccountJS,
		fmt.Sprintf("http://127.0.0.1:%d", app.Port+1),
		app.Cfg.SecretToken,
	)
	app.ScriptHandler.SetLiveScript(assets.LiveJS)

	// 初始化拦截器
	app.requestInterceptors = []router.Interceptor{
		app.StaticFileHandler,
		app.APIRouter,
		app.APIHandler,
		app.UploadHandler,
		app.RecordHandler,
		app.BatchHandler,
	}
	app.responseInterceptors = []router.Interceptor{
		app.ScriptHandler,
	}

	existing, err1 := certificate.CheckCertificate("SunnyNet")
	if err1 != nil {
		utils.HandleError(err1, "检查证书")
		utils.Warn("程序将继续运行，但HTTPS功能可能受限...")
		existing = false
	} else if !existing {
		if certificate.CheckMisplacedCACertificate("SunnyNet") {
			utils.Warn("检测到 SunnyNet 证书被安装到了「中间证书颁发机构 (CA)」而非「受信任的根证书颁发机构 (Root)」，HTTPS 拦截将无法生效！")
		}
		utils.Info("正在安装证书...")
		err := certificate.InstallCertificate(assets.CertData)
		time.Sleep(app.Cfg.CertInstallDelay)
		if err != nil {
			utils.HandleError(err, "证书安装")
			utils.Warn("如需完整功能，请以管理员身份运行程序，或手动将证书导入「受信任的根证书颁发机构」。")

			if app.FileManager != nil {
				downloadsDir, err := utils.ResolveDownloadDir(app.Cfg.DownloadsDir)
				if err == nil {
					certPath := filepath.Join(downloadsDir, app.Cfg.CertFile)
					if err := utils.EnsureDir(downloadsDir); err == nil {
						if writeErr := os.WriteFile(certPath, assets.CertData, 0644); writeErr != nil {
							utils.Warn("保存证书文件失败 (%s): %v", certPath, writeErr)
						} else {
							utils.Info("证书文件已保存到: %s", certPath)
						}
					}
				}
			}
		} else {
			utils.Info("✓ 证书安装成功！")
		}
	} else {
		utils.LogFileInfo("✓ 证书已存在，无需重新安装。")
	}

	// 1. 立即启动核心驱动
	sunnyErr := app.Sunny.Start().Error
	if sunnyErr != nil {
		utils.LogError("启动代理核心失败: %v", sunnyErr)
		utils.Warn("请检查程序是否已被防火墙拦截，按 Ctrl+C 退出...")
		select {}
	}
	app.Sunny.SetGoCallback(GlobalHttpCallback, nil, nil, nil)

	// 2. 立即渲染界面面板 (不再受网络连接阻塞)
	proxyMode := "进程代理"
	if os_env == "darwin" {
		proxyMode = "本地代理（需在微信内设置）"
	} else if os_env != "windows" {
		proxyMode = "系统代理"
	}
	utils.LogSystemStart(app.Port, proxyMode)

	// 3. 立即启动各类后台服务
	go app.WSHub.Run()
	utils.LogFileInfo("✓ WebSocket Hub 已启动")

	wsPort := app.Port + 1
	go app.startWebSocketServer(wsPort)
	if os_env != "darwin" && app.Lifecycle != nil && app.Cfg.AutoOpenChannels {
		go app.Lifecycle.Run(lifecycleCtx)
		utils.LogFileInfo("✓ 视频号页面生命周期管理已启动")
	} else if os_env == "darwin" {
		utils.LogFileInfo("macOS 请在微信中手动打开视频号页面")
	} else {
		utils.LogFileInfo("视频号页面生命周期管理未启用 (auto_open_channels: false)")
	}

	// 启动云端连接器（如果启用）
	if app.Cfg.CloudEnabled && strings.TrimSpace(app.Cfg.CloudHubURL) != "" {
		app.CloudConnector = cloud.NewConnector(app.Cfg, app.WSHub)
		app.CloudConnector.Start()
		utils.Info("✓ Insight Edge 连接已启用，地址: %s", app.Cfg.CloudHubURL)
	} else {
		utils.LogFileInfo("Insight Edge 连接已禁用 (cloud_enabled: false 或未配置 Edge 地址)")
	}

	utils.Info("🔍 请打开需要下载的视频号页面进行下载")

	// 启动对标雷达服务（默认关闭，按配置启用）
	if app.Cfg.RadarEnabled {
		app.RadarService.Start()
		utils.Info("✓ 雷达服务已启用")
	} else {
		utils.LogFileInfo("雷达服务未启用 (radar_enabled: false)")
	}

	// 4. 【异步】处理 Windows 进程注入和连通性检查 (不阻塞主线程)
	go func() {
		// 如果是 Windows，尝试启动注入引擎
		if os_env == "windows" {
			app.Sunny.ProcessAddName("WeChatAppEx.exe")
			if ok := app.Sunny.StartProcess(); ok {
				if app.RuntimeDiagnostics != nil {
					app.RuntimeDiagnostics.RecordInjectionResult(true, "")
				}
				utils.Info("✓ 视频号注入引擎已就绪 (WeChatAppEx.exe)")
			} else {
				if app.RuntimeDiagnostics != nil {
					app.RuntimeDiagnostics.RecordInjectionResult(false, "StartProcess returned false; administrator permission may be required")
				}
				utils.Warn("⚠️ 注入引擎启动失败：可能需要 [管理员权限] 才能在视频号内显示按钮")
			}
		}

		// 执行连通性自检
		time.Sleep(1 * time.Second)
		proxy_server := fmt.Sprintf("127.0.0.1:%v", app.Port)
		client := &http.Client{
			Transport: &http.Transport{
				Proxy: http.ProxyURL(&url.URL{
					Scheme: "http",
					Host:   proxy_server,
				}),
			},
			Timeout: 5 * time.Second,
		}

		if _, err := client.Get("https://sunny.io/"); err != nil {
			utils.Warn("💡 注意：代理自检未通过")
		} else {
			utils.Info("✓ 证书与网络链路正常")
		}
	}()

	utils.Info("💡 服务正在运行，按 Ctrl+C 退出...")

	// 启动时检查更新 - 已移动到 Run 函数开头

	<-done

	// 清理服务
	if app.RadarService != nil {
		app.RadarService.Stop()
	}
}

// GlobalHttpCallback 桥接到单例 app 实例
func GlobalHttpCallback(Conn *SunnyNet.HttpConn) {
	if globalApp != nil {
		globalApp.HandleRequest(Conn)
	}
}

// HandleRequest 处理 HTTP 回调
func (app *App) HandleRequest(Conn *SunnyNet.HttpConn) {
	// 恐慌恢复
	defer func() {
		if r := recover(); r != nil {
			utils.Error("HandleRequest panic: %v", r)
		}
	}()

	if Conn.Type == public.HttpSendRequest {
		Conn.Request.Header.Del("Accept-Encoding")

		if app.OfficialAccountService != nil && app.OfficialAccountService.CaptureRequest(Conn.Request) {
			utils.LogFileInfo("[公众号] 已从微信请求捕获页面凭证 | Host=%s | Path=%s", Conn.Request.URL.Hostname(), Conn.Request.URL.Path)
		}

		for _, interceptor := range app.requestInterceptors {
			if interceptor != nil && interceptor.Handle(Conn) {
				return
			}
		}
	} else if Conn.Type == public.HttpResponseOK {
		for _, interceptor := range app.responseInterceptors {
			if interceptor != nil && interceptor.Handle(Conn) {
				return
			}
		}
	}
}

func (app *App) printEnvConfig() {
	hasAnyConfig := os.Getenv("WX_CHANNEL_TOKEN") != "" ||
		os.Getenv("WX_CHANNEL_ALLOWED_ORIGINS") != "" ||
		os.Getenv("WX_CHANNEL_LOG_FILE") != "" ||
		os.Getenv("WX_CHANNEL_LOG_MAX_MB") != "" ||
		os.Getenv("WX_CHANNEL_SAVE_PAGE_SNAPSHOT") != "" ||
		os.Getenv("WX_CHANNEL_SAVE_SEARCH_DATA") != "" ||
		os.Getenv("WX_CHANNEL_SAVE_PAGE_JS") != "" ||
		os.Getenv("WX_CHANNEL_UPLOAD_CHUNK_CONCURRENCY") != "" ||
		os.Getenv("WX_CHANNEL_UPLOAD_MERGE_CONCURRENCY") != "" ||
		os.Getenv("WX_CHANNEL_DOWNLOAD_CONCURRENCY") != ""

	if hasAnyConfig {
		utils.PrintSeparator()
		color.Blue("⚙️  环境变量配置信息")
		utils.PrintSeparator()

		if app.Cfg.SecretToken != "" {
			utils.PrintLabelValue("🔐", "安全令牌", "已设置")
		}
		if len(app.Cfg.AllowedOrigins) > 0 {
			utils.PrintLabelValue("🌐", "允许的Origin", strings.Join(app.Cfg.AllowedOrigins, ", "))
		}
		if app.Cfg.LogFile != "" {
			utils.PrintLabelValue("📝", "日志文件", app.Cfg.LogFile)
		}
		if app.Cfg.MaxLogSizeMB > 0 {
			utils.PrintLabelValue("📊", "日志最大大小", fmt.Sprintf("%d MB", app.Cfg.MaxLogSizeMB))
		}
		utils.PrintLabelValue("💾", "保存页面快照", fmt.Sprintf("%v", app.Cfg.SavePageSnapshot))
		utils.PrintLabelValue("📄", "保存JS文件", fmt.Sprintf("%v", app.Cfg.SavePageJS))
		utils.PrintLabelValue("📤", "分片上传并发", app.Cfg.UploadChunkConcurrency)
		utils.PrintLabelValue("🔀", "分片合并并发", app.Cfg.UploadMergeConcurrency)
		utils.PrintLabelValue("📥", "批量下载并发", app.Cfg.DownloadConcurrency)
		utils.PrintSeparator()
	}
}

func (app *App) printTitle() {
	color.Set(color.FgCyan)
	fmt.Println("")
	fmt.Println(" ██╗    ██╗██╗  ██╗     ██████╗██╗  ██╗ █████╗ ███╗   ██╗███╗   ██╗███████╗██╗     ")
	fmt.Println(" ██║    ██║╚██╗██╔╝    ██╔════╝██║  ██║██╔══██╗████╗  ██║████╗  ██║██╔════╝██║     ")
	fmt.Println(" ██║ █╗ ██║ ╚███╔╝     ██║     ███████║███████║██╔██╗ ██║██╔██╗ ██║█████╗  ██║     ")
	fmt.Println(" ██║███╗██║ ██╔██╗     ██║     ██╔══██║██╔══██║██║╚██╗██║██║╚██╗██║██╔══╝  ██║     ")
	fmt.Println(" ╚███╔███╔╝██╔╝ ██╗    ╚██████╗██║  ██║██║  ██║██║ ╚████║██║ ╚████║███████╗███████╗")
	fmt.Println("  ╚══╝╚══╝ ╚═╝  ╚═╝     ╚═════╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚═══╝╚═╝  ╚═══╝╚══════╝╚══════╝")
	color.Unset()

	color.Yellow("    微信视频号下载助手 v%s", app.Cfg.Version)
	color.Yellow("    项目地址：https://github.com/nobiyou/wx_channel")
	color.Green("    v%s 更新要点：", app.Cfg.Version)
	for _, highlight := range releaseHighlights {
		color.Green("    • %s", highlight)
	}
	fmt.Println()

	// 启动摘要同时写入文件，便于排查用户使用的具体版本。
	utils.LogFileInfo("项目地址：https://github.com/nobiyou/wx_channel")
	for _, highlight := range releaseHighlights {
		utils.LogFileInfo("v%s 更新要点：%s", app.Cfg.Version, highlight)
	}
}

// 隐式需要的辅助函数

func (app *App) startWebSocketServer(wsPort int) {
	mux := http.NewServeMux()

	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		handlers.ServeWs(w, r)
	})

	// 挂载主 API Router，允许通过 WS 端口 (2026) 直接访问管理 API
	if app.APIRouter != nil {
		mux.Handle("/api/", app.APIRouter)
	}
	if app.OfficialAccountService != nil {
		app.OfficialAccountService.RegisterPublicRoutes(mux)
	}

	wsHandler := websocket.NewHandler(app.WSHub, app.Cfg.AllowedOrigins, app.Cfg.SecretToken)
	mux.HandleFunc("/ws/api", wsHandler.ServeHTTP)

	mux.HandleFunc("/ws/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		hub := handlers.GetWebSocketHub()
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "ok",
			"clients": hub.ClientCount(),
		})
	})

	addr := fmt.Sprintf(":%d", wsPort)
	if app.Cfg != nil && app.Cfg.LoopbackOnly {
		addr = fmt.Sprintf("127.0.0.1:%d", wsPort)
	}

	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	utils.Info("🔌 WebSocket/API 服务已启动，地址: %s", addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		utils.Warn("WebSocket服务启动失败: %v", err)
	}
}

// configureLoadBalancer 配置负载均衡选择器
func (app *App) configureLoadBalancer() {
	strategy := app.Cfg.LoadBalancerStrategy
	if strategy == "" {
		strategy = "leastconn" // 默认使用最少连接
	}

	var selector websocket.ClientSelector

	switch strategy {
	case "roundrobin":
		selector = websocket.NewRoundRobinSelector()
		utils.LogFileInfo("负载均衡策略: 轮询 (Round Robin)")
	case "leastconn":
		selector = websocket.NewLeastConnectionSelector()
		utils.LogFileInfo("负载均衡策略: 最少连接 (Least Connection)")
	case "weighted":
		// 加权选择器需要配置权重，这里使用默认权重
		selector = websocket.NewWeightedSelector(nil)
		utils.LogFileInfo("负载均衡策略: 加权 (Weighted)")
	case "random":
		selector = websocket.NewRandomSelector()
		utils.LogFileInfo("负载均衡策略: 随机 (Random)")
	default:
		selector = websocket.NewLeastConnectionSelector()
		utils.Warn("未知的负载均衡策略: %s, 使用默认策略: 最少连接", strategy)
	}

	app.WSHub.SetSelector(selector)
}
