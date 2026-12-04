package app

const releaseHighlightsVersion = "5.7.22"

var releaseHighlights = [...]string{
	"视频号兼容 - 提供微信 4.2.x 视频号网页回退入口，恢复旧版页面注入路径",
	"配置接入 - finder_mode 和 finder_config 支持 YAML 配置，启动参数优先",
	"备份恢复 - 修改前保存原文件，恢复时只还原 handleFinder 开关",
	"启动检查 - 首次切换需退出微信，已应用的配置可直接重复启动",
	"普通版发布 - 内嵌原生 DLL，无需 Python 或 Frida，网页代理需管理员权限",
}
