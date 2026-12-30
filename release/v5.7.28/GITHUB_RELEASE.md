# wx_channel v5.7.28

## 更新要点

### Windows 证书检测与自动安装修复（[#168](https://github.com/nobiyou/wx_channel/issues/168)）
感谢 [@leanmore](https://github.com/leanmore) 提供详细复现、诊断及修复建议。

- **消除检测假阳性**：PowerShell 查询禁用 profile、采用非交互模式并设置超时；只解析标准输出中的实际证书指纹与主题，不再把 profile 报错或警告当作已安装证书；显式加载 Windows PowerShell 证书提供程序，区分查询失败和未安装。
- **改进自动安装**：Windows 改用 certutil，优先尝试本地计算机受信任的根证书存储，失败后尝试当前用户存储；安装命令设置超时，失败时返回具体错误与权限提示，避免旧 Import-Certificate 流程长时间阻塞。
- **误装位置提醒**：当根证书未找到且检测到证书在中间证书颁发机构（CA）时，明确提示正确的安装位置；证书文件保存失败时输出错误。
- **升级提示**：若仍提示证书或代理自检失败，请先检查是否已将程序内置证书正确安装至「受信任的根证书颁发机构（Root）」，必要时以管理员身份运行。不是所有代理自检失败都由证书问题导致。

本次继承 v5.7.27 的浏览记录画质与大小校验修复。

## 本次发布产物

- `wx_channel_v5.7.28.exe` / `wx_channel_v5.7.28.zip`：标准版
- `wx_channel_cloud_v5.7.28.exe` / `wx_channel_cloud_v5.7.28.zip`：Cloud 版
- `wx_channel_radar_v5.7.28.exe` / `wx_channel_radar_v5.7.28.zip`：Radar 版
- `SHA256SUMS.txt`：SHA-256 校验值
