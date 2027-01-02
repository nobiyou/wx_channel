# 微信视频号下载助手

<p align="center">
  <a href="https://github.com/nobiyou/wx_channel/releases"><img src="https://img.shields.io/github/v/release/nobiyou/wx_channel?style=flat-square&label=Version" alt="Release"></a>
  <a href="https://github.com/nobiyou/wx_channel/releases"><img src="https://img.shields.io/github/release-date/nobiyou/wx_channel?style=flat-square&label=Released" alt="Release Date"></a>
  <img src="https://img.shields.io/badge/Go-1.24.3+-00ADD8.svg?style=flat-square&logo=go">
  <img src="https://img.shields.io/badge/Platform-Windows%20%7C%20macOS-lightgrey.svg?style=flat-square">
  <img src="https://img.shields.io/github/license/nobiyou/wx_channel?style=flat-square" alt="License">
  <a href="https://github.com/nobiyou/wx_channel/stargazers"><img src="https://img.shields.io/github/stars/nobiyou/wx_channel?style=flat-square" alt="Stars"></a>
</p>

<p align="center">
  <b>一键下载微信视频号所有页面视频，支持批量下载、加密视频解密、自动去重</b>
</p>

<p align="center">
  <a href="#-快速开始">快速开始</a> •
  <a href="#-核心功能">核心功能</a> •
  <a href="#-使用场景">使用场景</a> •
  <a href="#-文档">文档</a> •
  <a href="#-支持项目">支持项目</a>
</p>

---


## ✨ 为什么选择这个工具？

### 😫 你是否遇到过这些问题？

- ❌ 视频号视频无法直接下载保存
- ❌ 想批量下载某个作者的所有视频，但只能一个个点
- ❌ 加密视频下载后无法播放
- ❌ 需要保存视频做备份或二次创作
- ❌ 想离线观看喜欢的视频内容

### ✅ 这个工具帮你解决

- ✅ **一键下载**：点击即可下载，无需复杂操作
- ✅ **批量处理**：支持批量下载，一次搞定几十上百个视频
- ✅ **自动解密**：加密视频自动解密，下载即可播放
- ✅ **智能去重**：自动识别已下载视频，避免重复
- ✅ **无感雷达**：默认关闭，通过 `config.yaml` 中的 `radar_enabled` 显式启用
- ✅ **完整记录**：自动记录所有下载信息，便于管理
- ✅ **命名模板**：支持通过 `download_filename_template` 自定义批量下载文件名

---

## 🎬 效果演示

![主界面](assets/jietu.png)
修复wx视频号新版本界面，加了我的搜藏点赞的下载。

### Web 控制台界面

访问 `http://localhost:2025/console` 使用 Web 控制台：

- **浏览记录**：查看和管理所有浏览过的视频
- **下载记录**：查看历史下载记录和统计
- **下载队列**：实时管理下载任务
- **批量下载**：批量提交下载任务
- **数据导出**：导出 JSON/CSV 格式数据

| web控制台亮色 | web控制台暗色 |
| --- | --- | 
|  ![亮色](assets/liang.png)  | ![暗色](assets/an.png)  |

> 💡 **提示**：更多功能说明请查看 [文档目录](docs/README.md) 和 [Web 控制台指南](docs/WEB_CONSOLE.md)

### Insight 联动

`wx_channel` 通过 Insight 内置的边缘网关进行远程设备管理、数据采集和任务协同：

- Cloud 版通过 `cloud_hub_url` 连接 Insight 的 `/ws/client`
- 本地默认地址为 `ws://127.0.0.1:18081/ws/client`，`config.yaml` 中的显式配置优先
- Insight API 与运营台分别使用 `18081` 和 `5176` 端口
- 独立 `wx_channel_hub` 已停止使用，不再作为运行依赖


---

## 🚀 快速开始

### 1. 下载适合电脑的版本

打开 [GitHub Releases（最新版本）](https://github.com/nobiyou/wx_channel/releases/latest)，根据系统和 CPU 架构选择下载文件。

| 系统 | 适用设备 | 下载文件（以 v5.7.29 为例） |
|---|---|---|
| Windows x64 | 64 位 Windows 电脑 | [标准版 ZIP](https://github.com/nobiyou/wx_channel/releases/download/v5.7.29/wx_channel_v5.7.29.zip) |
| macOS arm64 | Apple Silicon（M 系列芯片） | [darwin_arm64.tar.gz](https://github.com/nobiyou/wx_channel/releases/download/v5.7.29/wx_channel_v5.7.29_darwin_arm64.tar.gz) |
| macOS amd64 | Intel 芯片 Mac | [darwin_amd64.tar.gz](https://github.com/nobiyou/wx_channel/releases/download/v5.7.29/wx_channel_v5.7.29_darwin_amd64.tar.gz) |

> Mac 用户可以在苹果菜单 →「关于本机」查看芯片型号，或在终端执行 `uname -m`。出现 `arm64` 请选择 ARM64；Intel Mac 请选择 AMD64。macOS 两种架构均已发布构建包，Apple Silicon + 微信 4.2.1 已完成实机验证；Intel Mac 及其他微信小版本尚需进一步实机验证。

### 2. 启动与配置

#### Windows

1. 将 ZIP 解压到独立目录，首次运行建议以管理员身份启动解压目录中的主程序（`.exe` 文件）。
2. 首次运行按程序提示配置本地代理证书。若自动安装失败，参考[安装指南](docs/INSTALLATION.md)。
3. 打开微信视频号。如果没有下载按钮，请参考下方「微信 4.2.x 没有下载按钮」。

#### macOS

当前发布形式为包含命令行程序、配置示例和 README 的 `.tar.gz` 压缩包，不是 `.dmg` 或 `.app` 安装器。预编译版无需安装 Go 或自行编译。

在终端进入压缩包所在目录，解压至独立的新目录（以下为 Apple Silicon 示例，Intel Mac 将文件名中的 `arm64` 换为 `amd64`）：

```bash
mkdir -p wx_channel-mac
tar -xzf wx_channel_v5.7.29_darwin_arm64.tar.gz -C wx_channel-mac
cd wx_channel-mac
chmod +x wx_channel
./wx_channel --finder-mode status
```

随后按照下方 [macOS 微信 4.2.x](#macos-微信-42x) 小节完成本地代理、证书与兼容模式配置。建议仅使用官方发布页取得的程序，不要关闭系统安全保护。

### 3. 开始使用

打开微信视频号；连接成功且页面显示下载入口后，即可使用。也可在浏览器访问本地 Web 控制台：`http://localhost:2025/console`（默认端口）。

📖 **详细教程**：[使用文档](docs/README.md) | [开发文档](dev-docs/README.md) | [更新日志](CHANGELOG.md)

---

## 🎯 核心功能

### 🎥 视频下载

| 功能 | 说明 |
|------|------|
| **单个下载** | 点击按钮即可下载当前视频 |
| **批量下载** | 一次下载多个视频，支持选择下载 |
| **加密视频** | 自动解密加密视频，下载即可播放 |
| **断点续传** | 大文件支持断点续传，不怕中断 |
| **智能去重** | 自动识别已下载视频，避免重复 |

### 📊 数据管理

| 功能 | 说明 |
|------|------|
| **自动分类** | 按作者自动创建文件夹，整理有序 |
| **下载记录** | CSV 格式记录所有下载信息 |
| **数据导出** | 支持JSON格式数据导出 |
| **评论列表** | 可通过本地 API 获取视频评论列表与回复分页 |

### 🎨 用户体验

| 功能 | 说明 |
|------|------|
| **Web 控制台** | 现代化界面，支持深色模式，响应式设计 |
| **浏览记录** | 查看所有浏览历史，支持搜索和筛选 |
| **下载队列** | 实时管理下载任务，支持批量操作 |
| **数据导出** | 支持 JSON/CSV 格式导出数据 |
| **实时日志** | 详细的操作日志，问题一目了然 |
| **进度显示** | 实时显示下载进度和状态 |

---

## 💡 使用场景

### 📚 内容创作者

- 备份自己的视频号内容
- 下载素材用于二次创作
- 整理视频资料库

### 🎓 学习研究

- 下载教程视频离线学习
- 收集行业案例分析
- 保存学习资料

### 💼 企业团队

- 备份企业视频号内容
- 下载竞品分析素材
- 整理营销案例库

### 👤 个人用户

- 保存喜欢的视频内容
- 离线观看视频
- 整理收藏的视频

---

## 🆚 对比其他方案

| 特性 | 本工具 | 在线下载网站 | 其他软件 | 录屏软件 |
|------|--------|------------|----------|---------|
| **批量下载** | ✅ | ❌ | ⚠️ 有限 | ❌ |
| **加密视频** | ✅ 自动解密 | ❌ | ❌ | ⚠️ 画质损失 |
| **下载速度** | ✅ 快速 | ⚠️ 较慢 | ✅ 快速 | ❌ 很慢 |
| **隐私安全** | ✅ 本地运行 | ❌ 上传到服务器 | ⚠️ 依赖插件 | ✅ 本地 |
| **自动去重** | ✅ | ❌ | ❌ | ❌ |
| **下载记录** | ✅ CSV 记录 | ❌ | ❌ | ❌ |
| **使用成本** | ✅ 免费开源 | ⚠️ 可能收费 | ⚠️ 可能收费 | ⚠️ 软件费用 |

---

## 📦 安装方式

### 方式一：下载预编译版本（推荐）

参照上方 [快速开始](#-快速开始)，从 [GitHub Releases](https://github.com/nobiyou/wx_channel/releases/latest) 下载对应系统的文件。

- **Windows x64**：提供标准版、Cloud 版和 Radar 版。
- **macOS**：提供 Apple Silicon（arm64）和 Intel（amd64）两个架构的命令行程序压缩包。
- **校验文件**：Windows 使用 `SHA256SUMS.txt`，macOS 使用 `SHA256SUMS_darwin.txt`。下载后可核对 SHA-256 校验值。

macOS 用户如下载了两个架构压缩包及校验文件，可在同一目录运行：

```bash
shasum -a 256 -c SHA256SUMS_darwin.txt
```

若只下载其中一个压缩包，可运行 `shasum -a 256 wx_channel_v5.7.29_darwin_arm64.tar.gz`（Intel Mac 替换为实际的 amd64 文件名），与校验文件中对应文件的值进行比对。

### 方式二：从源码编译

Go 版本要求以 [go.mod](go.mod) 为准（目前为 Go 1.24.3）。

```bash
git clone https://github.com/nobiyou/wx_channel.git
cd wx_channel

# Windows
go build -tags=zombiezen_sqlite -ldflags="-s -w" -o wx_channel.exe
```

macOS 需要适用的 C 编译工具链（例如 Xcode Command Line Tools），使用当前登录用户构建：

```bash
CGO_ENABLED=1 go build -tags=zombiezen_sqlite -ldflags="-s -w" -o wx_channel .
```

`zombiezen_sqlite` 使用下载引擎支持的纯 Go SQLite 实现，避免与应用数据库重复链接 C SQLite。使用 GCC 15 或更新版本时，将 `CGO_CFLAGS` 设为 `-O2 -g -std=gnu11`，与 CI 的 C 标准一致。

---

## ⚙️ 配置选项

### 基础配置

以下以 Windows 为例。macOS 用户将命令中的 `wx_channel.exe` 替换为 `./wx_channel`（卸载证书请以当前平台提示为准）。

```bash
# 修改代理端口
wx_channel.exe -p 8080

# 查看版本
wx_channel.exe -v

# 卸载证书
wx_channel.exe --uninstall
```

### 微信 4.2.x 没有下载按钮

可在 `config.yaml` 中启用网页兼容模式：

```yaml
finder_mode: web
finder_config: ""  # 留空自动查找，也可指定 engineConfig.json 的完整路径
```

首次切换前完全退出微信。Windows 用户以管理员权限启动助手，macOS 用户按下方步骤操作。程序会先备份原配置，再将 `featureSwitch.handleFinder` 设为布尔值 `false`。已应用的配置只读核对，后续启动无需重复关闭微信。

也可使用启动参数，参数优先于配置文件：

```powershell
.\wx_channel.exe --finder-mode web
.\wx_channel.exe --finder-mode status   # 只读检查后退出
.\wx_channel.exe --finder-mode restore  # 先退出微信，恢复原开关后退出
```

空值或 `off` 保持现状，不会自动恢复；恢复请使用 `restore`。备份保存在原文件同目录的 `.wx-channel.bak` 文件中，恢复时保留其他配置字段。微信资源更新可能覆盖此开关。已在 Windows 微信 `4.2.1.11` 验证按钮恢复和视频下载，其他小版本需分别验证。

#### macOS 微信 4.2.x

在 macOS 上，如果视频号可以播放但助手一直显示未连接，可先检查微信是否启用了 LiteApp。以下流程在 Apple Silicon 和微信 4.2.1 上验证过连接。

使用已解压的预编译程序（源码用户也可按上方编译命令生成 `wx_channel`）。请按程序提示确认本地代理证书已经正确配置；在微信的内置网络代理设置中，将 HTTP 代理指向助手（默认 `127.0.0.1:2025`），不要为此修改全局系统代理。

在程序所在目录运行：

```bash
./wx_channel --finder-mode status
```

- `status` 只读取当前用户微信容器内各账号和资源版本的配置，不启动服务。需要限定单个文件时，使用 `--finder-config "/完整路径/engineConfig.json"`。
- 若 macOS 提示 `operation not permitted`，在「系统设置 → 隐私与安全 → 文件与文件夹」中查看启动助手的应用（如 iTerm）右侧的 ⓘ。若有单独的「微信」开关，它允许该应用访问微信数据容器。确认接受该范围后再开启，然后重新运行检查。
- 如果 `handleFinder=true`，按 ⌘Q 完全退出微信。运行 `./wx_channel --finder-mode web --loopback-only`，看到 `handleFinder=false` 后手动登录微信并打开视频号。若开关已经是 `false`，可直接运行同一启动命令，无需退出微信。
- 在另一终端运行 `curl --noproxy '*' http://127.0.0.1:2026/api/v1/status`。默认端口下，`data.connected` 为 `true` 表示视频号已接入。`--loopback-only` 仅限制 API 和 WebSocket 的监听地址。

未设置 `finder_mode` 时默认使用 `web`，助手会定期检查新的资源版本。要撤销切换，先停止助手并完全退出微信，再运行 `./wx_channel --finder-mode restore`。之后用 `--finder-mode off` 启动可跳过配置检查和改写。

### 环境变量

```bash
# 下载目录
WX_CHANNEL_DOWNLOADS_DIR=downloads

# 日志配置
WX_CHANNEL_LOG_FILE=logs/wx_channel.log
WX_CHANNEL_LOG_MAX_MB=5

# 并发配置
WX_CHANNEL_DOWNLOAD_CONCURRENCY=5
WX_CHANNEL_DOWNLOAD_TIMEOUT=30
```

📖 **完整配置**：[配置文档](docs/CONFIGURATION.md)

---

## 📚 文档

### 📖 用户文档
所有使用相关的文档都在 `docs/` 目录：

- **快速开始**: [安装指南](docs/INSTALLATION.md) | [配置说明](docs/CONFIGURATION.md)
- **功能使用**: [批量下载](docs/BATCH_DOWNLOAD_GUIDE.md) | [监控功能](docs/MONITORING_QUICKSTART.md)
- **测试指南**: [前端测试](docs/FRONTEND_TEST_GUIDE.md)
- **故障排除**: [常见问题](docs/TROUBLESHOOTING.md)

📖 **查看所有用户文档**: [docs/INDEX.md](docs/INDEX.md)

### 🔧 开发文档
所有开发相关的文档都在 `dev-docs/` 目录：

- **修复历史**: [FIX_HISTORY.md](dev-docs/FIX_HISTORY.md) - 所有修复记录 ⭐
- **完整文档**: [DOCUMENTATION.md](dev-docs/DOCUMENTATION.md) - 项目完整文档
- **API 文档**: [api_documentation.md](dev-docs/api_documentation.md) - API 接口文档
- **优化记录**: WebSocket、超时、性能等优化文档

📖 **查看所有开发文档**: [dev-docs/INDEX.md](dev-docs/INDEX.md)

### 快速入门
- [安装指南](docs/INSTALLATION.md) - 详细的安装步骤
- [项目介绍](docs/INTRODUCTION.md) - 功能特性和工作原理
- [故障排除](docs/TROUBLESHOOTING.md) - 快速解决问题

### 进阶功能
- [批量下载](docs/BATCH_DOWNLOAD_GUIDE.md) - 批量下载完整指南
- [Web 控制台](docs/WEB_CONSOLE.md) - Web 界面使用指南（推荐）
- [API 文档](docs/API_README.md) - HTTP API 接口
- [API 快速开始](docs/API_QUICK_START.md) - API 快速上手

### 开发文档
- [构建指南](docs/BUILD.md) - 从源码构建
- [配置说明](docs/CONFIGURATION.md) - 所有配置选项
- [更新日志](CHANGELOG.md) - 版本更新记录
- [技术文档](dev-docs/README.md) - 更多开发文档

---

## 🎉 版本更新

### v5.7.29（2027-01-02）

- **Windows 启动修复**：改用原生进程枚举，移除阻塞式 Wmic 调用，减少部分 Windows 11 环境因系统命令卡死导致无法正常启动的问题。
- **macOS 4.2.x 兼容模式**：新增微信容器内配置文件查找、安全写入和恢复检查，支持通过本地网页兼容模式连接视频号。
- **macOS 双架构发布**：同时提供 arm64（Apple Silicon）和 amd64（Intel）预编译压缩包，以及独立 SHA-256 校验文件。
- **兼容性说明**：Apple Silicon + 微信 4.2.1 已有实机测试；Intel Mac 构建已发布，实机验证仍待补充。

查看 [最新版本](https://github.com/nobiyou/wx_channel/releases/latest) | [完整更新日志](CHANGELOG.md) | [v5.7.29 发布说明](https://github.com/nobiyou/wx_channel/releases/tag/v5.7.29)。

### ✨ 主要特性

- **稳定下载**: 集成 Gopeed 引擎，支持高并发、断点续传与元数据自动修正。
- **智能管理**: 完备的后台管理系统，支持设备远程控制、任务实时监控与用户权限管理。
- **多端适配**: 响应式设计，完美支持 PC、平板与手机端访问。


## 💖 支持项目

如果这个项目对你有帮助，欢迎：

- ⭐ 给项目点个 Star
- 🐛 提交 Bug 报告和功能建议
- 📖 完善文档和教程
- 💰 赞赏支持开发

### 赞赏支持

<img src="assets/zanshang.png" width="300" alt="赞赏码">

### 赞赏名单

感谢以下用户的支持：

| 日期       | 昵称      | 金额 | 留言                     |
| ---------- | --------- | ---- | ------------------------ |
| 2025-09-30 | 潘*君 | ￥5.00   | 未留言 |
| 2025-10-12 | 三*家 | ￥5.00   | 请大佬喝杯饮料 |
| 2025-10-31 | wang***yu | ￥1.00   | 真棒 |
| 2025-11-01 | 倪*孔 | ￥20.00   | 自动下载增加暂停？已下载跳过？ |
| 2025-11-03 | 清***工作室 | ￥1.00   | 你可是太牛逼了 |
| 2025-11-05 | 李*辰 | ￥5.00   | 有群吗 v:**** |
| 2025-11-10 | 我**我在 | ￥1.00   | 希望可以一键批量下载某视频号特定时间范围内的所有视频 |
| 2025-11-17 | 方* | ￥100.00   | 加油，真心感谢您的付出，谢谢！ |
| 2025-11-19 | 匿名 | ￥10.00   | 非常给力。就是当版本不能用了可以发个提示啥的 |
| 2025-11-23 | 逆* | ￥5.00   | 好用 希望能坚持住 |
| 2025-11-29 | 保* | ￥18.80   | 未留言 |
| 2025-12-08 | 加*** | ￥18.80   | 感谢，很有用 |
| 2025-12-11 | v* | ￥1.00   | 膜拜到老 |
| 2025-12-23 | 麦* | ￥10.00   | 希望能出一个小程序视频下载的版本 |
| 2025-12-24 | 夜* | ￥1.00   | 谢谢大佬 |
| 2025-12-31 | 陈* | ￥10.00   | 点赞，加油哦，已经加星 |
| 2026-01-03 | 颀* | ￥1.00   | 今天第一次用，能不能做成docker? |
| 2026-01-05 | 土* | ￥5.00   | 感谢大佬 |
| 2026-01-07 | 空* | ￥20.00   | 厉害了大佬 |
| 2026-01-13 | 凌* | ￥1.00   | 牛逼 |
| 2026-01-18 | 漪* | ￥20.00   | 给大佬加杯咖啡 |
| 2026-01-20 | 匿名 | ￥10.00   | 问题反馈，找不到操作栏 |
| 2026-01-28 | 阿* | ￥18.88   | 加个微信 |
| 2026-01-30 | 杰* | ￥5.00   | 大佬请喝茶 |
| 2026-02-02 | ￥* | ￥20.00   | 超过200个视频会消耗完内存 |
| 2026-02-03 | 朱* | ￥10.00   | 很方便 |
| 2026-02-04 | 磐* | ￥1.00   | 未留言 |
| 2026-02-26 | 辰* | ￥20.00   | 非常厉害的工具！大佬继续努力！ |
| 2026-02-26 | 相* | ￥10.00   | 加油啊，！！！ |
| 2026-03-05 | G* | ￥10.00   | 请收下我的膝盖 |
| 2026-03-05 | 苏* | ￥5.00   | 未留言 |
| 2026-03-16 | 匿名 | ￥50.00   | 很好的工具，加我** |
| 2026-03-21 | 匿名 | ￥1.00   | 赞 |
| 2026-03-26 | 匿名 | ￥10.00   | 感谢大佬 |
| 2026-04-01 | 未* | ￥6.60   | 感谢 |
| 2026-04-05 | 陈* | ￥5.00   | 加个群 |
| 2026-04-13 | X* | ￥5.00   | 未留言 |
| 2026-04-13 | 匿名 | ￥10.00   | 大佬牛啊 |
| 2026-04-17 | Hou* | ￥1.00   | 好棒 |
| 2026-04-24 | ** | ￥18.88   | 未留言 |
| 2026-05-06 | 匿名 | ￥5.00   | 小白的我给你点赞 |
| 2026-05-08 | 温* | ￥5.00   | 好用 |
| 2026-05-13 | 剩* | ￥1.00   | 未留言 |
| 2026-05-14 | S* | ￥50.00   | 非常感谢，很有用！ |
| 2026-05-27 | Solo* | ￥6.66   | 666，好用，强！！！ |
| 2026-05-28 | 匿名 | ￥1.00   | 工具好用 |
| 2026-06-12 | 匿名 | ￥5.00   | 太强了，请大佬喝杯茶 |
| 2026-06-13 | Har* | ￥5.00   | 感谢 |
| 2026-06-29 | 表情* | ￥5.00   | 未留言 |
| 2026-07-04 | 馒* | ￥1.00   | 未留言 |
| 2026-07-13 | 匿名 | ￥1.00   | 太好用了 |
| 2026-07-20 | 信用* | ￥10.00   | 先请喝茶再用 |
| 2026-07-29 | 嬴* | ￥20.00   | 有Mac版本吗？--回：没有mac电脑 |
| 2026-08-14 | sk* | ￥10.00   | 感谢！加油！ |
| 2026-08-21 | s* | ￥20.00   | 感谢大佬 |
| 2026-08-24 | 张* | ￥5.00   | 努力哦，换电脑，微信号，IP都不行 |
| 2026-08-24 | a* | ￥1.00   | 原始视频下载不了 |
| 2026-08-25 | L* | ￥5.00   | 请大佬喝小甜水 |
| 2026-08-25 | 风* | ￥1.00   | 未留言 |
| 2026-08-28 | 微* | ￥5.00   | 未留言 |
| 2026-09-02 | 匿名 | ￥10.00   | 文件名自动加发布日期 |
| 2026-10-12 | p* | ￥5.00   | 增加点赞，收藏排序 |
| 2026-10-16 | 青* | ￥1.00   | 谢谢 |
| 2026-11-01 | 悦* | ￥20.00   | 大佬辛苦了 |
| 2026-11-03 | S* | ￥10.00   | Github项目很棒，喝个饮料。 |
| 2026-11-08 | 李* | ￥20.00   | 支持大佬 |
| 2026-11-08 | 匿名 | ￥5.00   | 辛苦了，后续版本迭代 |
| 2026-11-09 | W* | ￥5.00   | 工具用起来真的很方便，谢谢！ |

> 💝 感谢每一位支持者！你们的支持是项目持续更新的动力。

---

## ⚠️ 免责声明

本工具仅供学习和研究使用。请遵守相关法律法规，尊重内容创作者的版权。使用本工具下载的内容请勿用于商业用途或非法传播。

---

## 📄 许可证

本项目采用 [MIT License](LICENSE) 许可证。

---

## 🙏 致谢

- 开发者说明：仓库已内置 `SunnyNet v1.0.3` 源码，位于 [pkg/sunnynet](/pkg/sunnynet:1)。根模块通过 `go.mod` 的 `replace` 指向本地版本，便于其他开发者直接构建与调试。
- [SunnyNet](https://github.com/qtgolang/SunnyNet) - HTTP/HTTPS 代理库
- [Go](https://golang.org/) - 编程语言
- 所有贡献者和支持者

---

## 📞 联系方式

- **GitHub Issues**：[提交问题](https://github.com/nobiyou/wx_channel/issues)
- **个人微信**：tutuixiu（备注：视频号下载）
- **项目地址**：https://github.com/nobiyou/wx_channel

### 交流群

<img src="assets/wxq.png" width="300" alt="微信交流群">

---

## Star History

[![Star History Chart](https://api.star-history.com/svg?repos=nobiyou/wx_channel&type=date&legend=top-left)](https://www.star-history.com/#nobiyou/wx_channel&type=date&legend=top-left)

<p align="center">
  <b>如果这个项目对你有帮助，请给个 ⭐ Star 支持一下！</b>
</p>

<p align="center">
  Made with ❤️ by <a href="https://github.com/nobiyou">nobiyou</a>
</p>
