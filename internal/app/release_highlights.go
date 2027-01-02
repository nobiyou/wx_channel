package app

const releaseHighlightsVersion = "5.7.29"

var releaseHighlights = [...]string{
	"进程注入 - 修复 Windows 下 tasklist/Wmic 卡死导致无法注入抓包的问题",
	"macOS 兼容 - 支持 macOS 微信 4.2.x 视频号网页兼容模式 (#170)",
	"证书修复 - 延续 v5.7.28 证书检测与 certutil 静默安装优化",
	"命令超时 - 为 Windows 外部命令补充超时与原生 Win32 进程枚举",
}
