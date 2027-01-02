# wx_channel v5.7.29

## 更新要点

### 1. 修复 Windows 下 `tasklist` / `Wmic` 卡死导致无法注入抓包的问题
- **原生 Win32 进程枚举**：将 `SunnyNet` 进程代理（`pkg/sunnynet/src/nfapi/CloseTCP.go`）与生命周期检测（`internal/lifecycle/process_windows.go`）中的 `tasklist` 调用替换为 `syscall.CreateToolhelp32Snapshot`，消除部分 Windows 11 环境下 `tasklist` 超时 5 分钟阻塞注入引擎启动与无数据捕获的问题。
- **移除阻塞式 `Wmic` 调用**：将 `NFapi.Install()`（`pkg/sunnynet/src/nfapi/Release.go`）中的 `Wmic OS Get Caption` 替换为 `syscall.GetVersion()`，并为 `ExecCommand` 补充 5 秒超时与启动错误检查。

### 2. 支持 macOS 微信 4.2.x 视频号网页兼容模式 ([#170](https://github.com/nobiyou/wx_channel/pull/170))
- **容器配置发现与安全写入**：自动在当前 macOS 用户的微信容器内按账号、资源包与版本查找 `engineConfig.json`，并在写入/恢复前检查微信及辅助进程状态。
- **代理与提示优化**：配置未核对成功时输出明确原因，macOS 退出时保留系统代理设置以兼容微信内置代理，并完善相关文档与测试。

---

## 本次发布产物

- `wx_channel_v5.7.29.exe` / `wx_channel_v5.7.29.zip`：标准版
- `wx_channel_cloud_v5.7.29.exe` / `wx_channel_cloud_v5.7.29.zip`：Cloud 版
- `wx_channel_radar_v5.7.29.exe` / `wx_channel_radar_v5.7.29.zip`：Radar 版
- `SHA256SUMS.txt`：各可执行文件与 ZIP 压缩包的 SHA-256 校验值
