# wx_channel v5.7.23

## 更新要点

### 1. 图文打包下载
- **图文与音频识别**：支持识别微信视频号图文内容（`mediaType === 2`）及 `followPostInfo.musicInfo` 背景音频。
- **一键打包 ZIP**：菜单显示 **`打包下载图文 (N张图片 + 音频)`**，自动下载全部高清图片（`images/`）、背景音频（`audio/`）和元数据（`info.json`）并打包为 `.zip` 保存至对应作者目录，同步写入下载记录。

### 2. 批量下载增加三分类
- **视频 / 直播回放 / 图文**：个人主页及赞/收藏页面的批量下载弹窗升级为三分类标签页，支持独立筛选、计数、全选、清空、导出（`batch_pictures_*.json`）与批量图文 ZIP 打包下载。

### 3. 默认打开 Web 配置与按需加载
- **默认 `finder_mode: web`**：默认启用网页兼容配置，启动时不释放或加载 LiteApp 原生 DLL，终端不显示 LiteApp 连接提醒。
- **关闭 Web 走 DLL 通道**：在 `config.yaml` 中将 `finder_mode` 设为 `off` 或 `""`（或启动传 `--finder-mode off`）关闭 `web` 模式后，自动启用内置 LiteApp DLL 读取通道（支持特征码动态扫描适配多版本 `flue.dll`）。

### 4. 优化启动体验
- **不强制重启微信**：`web` 模式下自动检查微信 `engineConfig.json` 是否已关闭 LiteApp；若微信正在运行且检测到未关闭，不再强制报错退出，而是正常启动并提醒重启微信，同时后台每 5 秒自动复查并在微信退出后自动完成切换。
- **日志位置与排版优化**：移除 `WX CHANNEL` Banner 上方的冗余输出，统一在主日志初始化后展示简洁状态结论，并将每份配置的完整路径、开关状态及备份路径完整写入 `logs/wx_channel.log`。

### 5. 图标更新
- 更新应用程序图标资源（`winres/icon.png` 及 Windows 资源文件），提升桌面快捷方式与任务栏辨识度。

---

## 本次发布产物

- `wx_channel_v5.7.23.exe` / `wx_channel_v5.7.23.zip`：标准版
- `wx_channel_cloud_v5.7.23.exe` / `wx_channel_cloud_v5.7.23.zip`：Cloud 版
- `wx_channel_radar_v5.7.23.exe` / `wx_channel_radar_v5.7.23.zip`：Radar 版
- `SHA256SUMS.txt`：各可执行文件与 ZIP 压缩包的 SHA-256 校验值
