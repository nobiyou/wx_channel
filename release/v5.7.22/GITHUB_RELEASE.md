# wx_channel v5.7.22

新增微信视频号网页兼容模式，支持从配置文件或启动参数启用，并提供原文件备份、只读检查与原开关恢复。

## 开启兼容模式

先完全退出微信，在 `config.yaml` 中设置：

```yaml
finder_mode: web
finder_config: ""
```

以管理员权限启动 `wx_channel.exe`，再重新打开微信视频号。`finder_config` 留空时自动查找当前 Windows 用户的账号和资源版本目录，也可指定单份 `engineConfig.json` 的完整路径。

命令行参数优先于环境变量和 YAML：

```powershell
.\wx_channel.exe --finder-mode web
.\wx_channel.exe --finder-mode status
.\wx_channel.exe --finder-mode restore
```

`status` 检查后退出；`restore` 需要先退出微信，恢复原开关后退出。空值或 `off` 保持现状，不自动恢复。备份保存在原文件同目录的 `.wx-channel.bak` 文件中；重复执行保留原备份，恢复时不覆盖其他设置。

## 验证范围

微信 `4.2.0.53` 已验证切回旧网页路径、显示下载按钮并成功下载有效 MP4。其他小版本需分别验证，微信资源更新也可能覆盖开关。

## 本次下载包

- `wx_channel_v5.7.22.zip`：Windows x64 普通版，含主程序、配置、说明、MCP 模板及工作流 Skill。
- `wx_channel_v5.7.22.exe`：普通版主程序。
- `SHA256SUMS.txt`：主程序与 ZIP 的 SHA-256 校验值。

普通版默认关闭 Cloud、Radar 和自动打开视频号，内嵌原生 DLL，无需 Python 或 Frida。本次不提供 Radar、Cloud 或附带 FFmpeg 的扩展包。
