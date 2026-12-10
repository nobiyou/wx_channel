package app

const releaseHighlightsVersion = "5.7.23"

var releaseHighlights = [...]string{
	"图文打包 - 新增视频号图文识别与下载，支持高清图片与背景音频打包为 ZIP",
	"批量分类 - 个人主页与赞/收藏批量下载新增三分类（视频 / 直播回放 / 图文）",
	"默认配置 - 默认开启 web 兼容配置（不加载 DLL），关闭 web 后启用 LiteApp DLL 通道",
	"启动体验 - 优化启动顺序与日志排版，不强制退出微信并每 5 秒自动检测切换",
	"图标更新 - 更新应用程序图标资源，提升桌面与任务栏辨识度",
}
