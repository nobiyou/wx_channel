# wx_channel v5.7.21

增强视频号直播历史获取、回放下载与实时互动监控，支持评论区树形结构与舆情受众分析，扩充 MCP 19 项工具集。

## 主要更新

- **直播历史与回放下载**：支持爬取视频号历史直播场次列表（场次、主题、开播/结束时间、时长、在线人数、点赞量等），并支持 ISAAC-64 解密流与高清无损 MP4 回放下载。
- **直播实时互动数据**：实时捕获并结构化解析直播间互动消息，包含弹幕留言、观众进房、点赞增长、礼物打赏、带货橱窗商品卡片及关注事件，提供滑动窗口去重快照接口。
- **评论树形舆情与受众**：完整还原一级主评论及多级嵌套回复（`rootCommentId`、`replyCommentId`），识别作者赞过（`authorLiked`）、作者置顶（`isAuthorPinned`）与评论者绑定的视频号主页档案。
- **作者主页全量采集**：支持作者档案与全量视频列表的自动化采集导出。
- **MCP 多 Agent 协议扩展**：新增 `list_channel_live_replays` 和 `get_channel_live_interaction` 工具，MCP 工具集扩充至 19 项，无缝支持 Codex、Claude Code 与 DeepSeek Harness 接入。
- **CLI 采集脚本套件**：提供零第三方依赖的作者主页、评论树与直播互动 Python (`crawl_author.py`, `crawl_comments.py`, `crawl_live.py`) 与原生 PowerShell 脚本。

## 下载包

- `wx_channel_v5.7.21.zip`：标准版。
- `wx_channel_cloud_v5.7.21.zip`：Cloud 版。
- `wx_channel_radar_v5.7.21.zip`：Radar 版。
- `wx_channel_video_analysis_v5.7.21.zip`：标准版及 FFmpeg 视频分析工具。
- `wx-channel-environment.zip`：独立 Windows 环境检查与修复工具，适用于 Windows 10/11。
- `SHA256SUMS.txt`：上述五个 ZIP 文件的 SHA-256 校验值。

## 升级与验证

- 退出旧程序，解压并启动新版本，再重新打开视频号页面，使页面加载最新脚本。
- 全量 Go 测试与 JavaScript/Python 测试通过。
- 三个 Windows 主程序的内嵌版本与文件版本均为 `5.7.21`。
- 发布包包含三类 Agent 的 MCP 配置模板与工作流 Skill，不包含运行时日志、下载记录、私有配置、MCP Token 或硬件身份文件。
