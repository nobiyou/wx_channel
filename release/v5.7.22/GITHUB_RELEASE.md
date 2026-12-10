# wx_channel v5.7.22

## 核心更新

### 1. 图文识别与图片+音频打包下载
- **单条图文下载**：自动识别微信视频号图文作品（`mediaType === 2`）及 `followPostInfo.musicInfo` 背景音频，菜单显示 **`打包下载图文 (N张图片 + 音频)`**，自动下载全部高清图片（`images/`）、背景音频（`audio/`）与元数据（`info.json`）并打包为 `.zip` 保存至对应作者目录。
- **个人主页批量三分类**：批量下载弹窗新增 **`图文`** 标签页，与 `视频`、`直播回放` 独立分类、计数与导出，支持批量勾选图文一键打包下载。
- **菜单精简**：保留常用下载、封面保存、`复制解密播放链接 (浏览器播放)` 与 `导出原始JSON`。

### 2. 启动顺序与模式管理优化
- **默认 `web` 网页兼容模式**：默认配置 `finder_mode: web`，启动时不释放或加载 LiteApp 原生 DLL，终端不显示 LiteApp 连接提醒。
- **按需切换 LiteApp 通道**：当在 `config.yaml` 中将 `finder_mode` 设为 `off` 或 `""`（或使用 `--finder-mode off`）关闭 `web` 模式时，自动启用内置 LiteApp DLL 原生采集通道。
- **不强制重启微信**：启动时自动检查微信 `engineConfig.json` 的 `handleFinder` 开关；若微信正在运行且检测到尚未关闭 LiteApp（包括微信热更新重置配置的情况），不再强制报错退出，而是正常启动并在终端提醒，同时后台每 5 秒自动检测，一旦微信退出立即自动完成关闭并提示重开。
- **日志与排版优化**：`web` 模式状态与配置核对信息统一在主日志初始化后输出，终端只展示精简结论，每份配置的路径、变更前后状态及备份路径均完整记录到 `logs/wx_channel.log`。

### 3. LiteApp 跨版本适配与体验修复
- **动态特征码扫描**：LiteApp 原生 Hook 模块（`wx_channel_liteapp.dll`）升级为快速 Profile 映射 + `.rdata` / `.text` 交叉引用特征码动态解析，支持多版本 `flue.dll` 自适应挂钩。
- **精准浏览与直播修复**：精准过滤推荐流未实际观看的视频记录；修复直播间评论重复输出、点赞/推荐计数识别以及复制直播 CDN 链接功能。

---

## 配置与命令行用法

默认配置文件 `config.yaml`：

```yaml
finder_mode: web   # web=默认网页兼容模式(不加载LiteApp DLL)；off/空值=关闭web，启用LiteApp DLL读取通道；status/restore=检查/恢复后退出
finder_config: ""  # 留空自动查找；也可指定 engineConfig.json 的完整路径
```

命令行参数优先于环境变量和 YAML：

```powershell
.\wx_channel.exe --finder-mode web      # 网页兼容模式（默认）
.\wx_channel.exe --finder-mode off      # 关闭网页模式，启用 LiteApp 原生 DLL 采集
.\wx_channel.exe --finder-mode status   # 只读检查微信配置状态后退出
.\wx_channel.exe --finder-mode restore  # 恢复原 handleFinder 开关后退出
```

> 备份保存在原文件同目录的 `.wx-channel.bak` 文件中；重复执行保留原备份，恢复时不覆盖其他设置。

---

## 本次发布产物

- `wx_channel_v5.7.22.exe` / `wx_channel_v5.7.22.zip`：标准版（默认关闭 Cloud、Radar 与自动打开视频号）
- `wx_channel_cloud_v5.7.22.exe` / `wx_channel_cloud_v5.7.22.zip`：Cloud 版（默认启用 Cloud 连接与自动打开视频号）
- `wx_channel_radar_v5.7.22.exe` / `wx_channel_radar_v5.7.22.zip`：Radar 版（默认启用对标雷达）
- `SHA256SUMS.txt`：各可执行文件与 ZIP 压缩包的 SHA-256 校验值
