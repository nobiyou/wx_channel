# 文档目录

微信视频号下载助手文档。

## 📑 文档索引

完整索引：[INDEX.md](INDEX.md)

## 文档导航

### 基础文档
- [介绍](INTRODUCTION.md) - 项目基本信息、功能特性、系统要求
- [安装指南](INSTALLATION.md) - 安装配置、证书安装、代理配置
- [版本说明](RELEASE_NOTES.md) - 版本更新记录

### 配置文档
- [配置说明](CONFIGURATION.md) - 环境变量、命令行参数、高级配置

### 功能使用
- [批量下载指南](BATCH_DOWNLOAD_GUIDE.md) - 批量下载完整功能说明
- [评论列表 API](COMMENT_CAPTURE.md) - 评论列表接口与使用方式
- [Web 控制台](WEB_CONSOLE.md) - 浏览器控制台使用

### 开发文档
- [API 文档](API.md) - HTTP API 接口说明
- [构建打包](BUILD.md) - 从源码构建和打包指南

### 帮助支持
- [故障排除](TROUBLESHOOTING.md) - 常见问题解决方案

## 快速开始

1. 下载程序或 `go build` 编译
2. 运行 `wx_channel.exe`
3. 设置浏览器代理为 `127.0.0.1:2025`
4. 安装证书 `downloads/SunnyRoot.cer`
5. 打开微信视频号页面开始使用

## 获取帮助

- GitHub Issues: [提交问题](https://github.com/nobiyou/wx_channel/issues)

---

当前版本：v5.7.21

最近更新：
- 增强直播历史场次获取、回放下载与实时互动弹幕/送礼/带货数据采集
- 支持评论区全量树形结构、作者互动标识（赞过/置顶）与评论者档案
- 支持作者主页档案与全量视频列表自动化采集导出
- MCP 工具扩充至 19 项，新增直播回放与实时互动查询工具
- 提供完整的作者、评论、直播数据 Python 与 PowerShell CLI 脚本
