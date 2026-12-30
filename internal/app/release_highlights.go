package app

const releaseHighlightsVersion = "5.7.28"

var releaseHighlights = [...]string{
	"证书检测 - 修复 PowerShell profile 报错造成证书检测假阳性",
	"安装修复 - Windows 改用 certutil，安装操作设置超时",
	"位置提醒 - 识别误装到中间证书颁发机构的情况",
	"错误提示 - 改进权限、手动安装和证书文件保存失败提示",
}
