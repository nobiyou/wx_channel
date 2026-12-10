package app

const releaseHighlightsVersion = "5.7.22"

var releaseHighlights = [...]string{
	"图文打包 - 新增视频号图文识别与下载，支持高清图片与背景音频打包为 ZIP",
	"批量三分类 - 个人主页与赞/收藏批量下载新增「图文」标签，与视频、回放独立筛选",
	"启动优化 - 默认启用 web 兼容模式(不加载 LiteApp DLL)，关闭 web 后启用 DLL 通道",
	"无感兼容 - 不强制退出微信；检测到未关闭 LiteApp 时提醒并每 5 秒后台自动切换",
	"跨版本适配 - LiteApp 原生 Hook 支持特征码动态扫描，自适应多版本 flue.dll",
}
