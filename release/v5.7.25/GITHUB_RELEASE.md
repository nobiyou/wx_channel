# wx_channel v5.7.25

## 更新要点

### 1. 修复自定义文件名模板失效问题 ([#166](https://github.com/nobiyou/wx_channel/issues/166))
- **补全下载元数据**：单视频下载、图文打包下载及直播录制下载现已正确传入视频发布时间（`createTime`，缺失时自动回退至浏览记录或当前时间）、时长与文件大小，确保 `download_filename_template` 中的 `{date}`、`{datetime}`、`{duration}`、`{size}` 等占位符正常生效。
- **安装目录配置加载**：配置文件搜索路径新增可执行文件所在目录（`filepath.Dir(exe)`），解决通过快捷方式、管理员权限或其它工作目录启动时安装目录下 `config.yaml` 未生效的问题。
- **图文打包接入命名模板**：图文打包下载现已支持使用 `download_filename_template` 自定义输出文件名。

---

## 本次发布产物

- `wx_channel_v5.7.25.exe` / `wx_channel_v5.7.25.zip`：标准版
- `wx_channel_cloud_v5.7.25.exe` / `wx_channel_cloud_v5.7.25.zip`：Cloud 版
- `wx_channel_radar_v5.7.25.exe` / `wx_channel_radar_v5.7.25.zip`：Radar 版
- `SHA256SUMS.txt`：各可执行文件与 ZIP 压缩包的 SHA-256 校验值
