# wx_channel v5.7.24

## 更新要点

### 1. 图文与实况照片打包下载
- **实况照片识别与解密**：支持解析视频号图文中的实况照片（`media[].livephoto` / `livePhoto` / `live_photo`）动态视频与 `decodeKey` 密钥，自动完成流解密。
- **图片 + 实况 + 音频打包 ZIP**：支持识别 `mediaType === 2` 图文内容及 `followPostInfo.musicInfo` 背景音频，菜单显示 **`打包下载图文 (N张图片 · M张实况 + 音频)`**，统一打包为 `.zip`（含 `images/`、`live_photos/`、`audio/` 及 `info.json`）并写入下载记录。

### 2. 个人主页批量下载三分类
- **视频 / 直播回放 / 图文**：批量下载弹窗升级为三分类标签页，支持独立筛选、计数、全选、清空、导出与批量图文实况打包下载。

### 3. 纯净 Web 通道（彻底移除原生注入 DLL）
- **消除杀毒软件误报**：彻底移除 `wx_channel_liteapp.dll`、远线程注入与 MinHook 相关代码及内嵌资源，精简安装包体积，全部使用 SunnyNet 进程代理与页面注入。
- **默认开启 `web` 配置**：默认 `finder_mode: web`，自动将新版微信 `engineConfig.json` 的 `handleFinder` 切换为 `false` 以启用网页兼容模式。

### 4. 启动体验与日志排版优化
- **不强制重启微信**：`web` 模式下检测到微信运行且尚未关闭 LiteApp 时，不再强制报错退出，而是正常启动并提醒重启微信，后台每 5 秒自动复查并在退出微信后自动完成切换。
- **统一日志输出**：移除启动 Banner 上方的冗余输出，在主日志初始化后展示简洁结论，并将配置路径、开关状态与备份路径完整记录到 `logs/wx_channel.log`。

### 5. 图标更新
- 更新应用程序图标资源，提升桌面快捷方式与任务栏辨识度。

---

## 本次发布产物

- `wx_channel_v5.7.24.exe` / `wx_channel_v5.7.24.zip`：标准版
- `wx_channel_cloud_v5.7.24.exe` / `wx_channel_cloud_v5.7.24.zip`：Cloud 版
- `wx_channel_radar_v5.7.24.exe` / `wx_channel_radar_v5.7.24.zip`：Radar 版
- `SHA256SUMS.txt`：各可执行文件与 ZIP 压缩包的 SHA-256 校验值
