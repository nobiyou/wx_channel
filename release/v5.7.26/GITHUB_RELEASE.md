# wx_channel v5.7.26

## 更新要点

### 1. 测试对齐与版本打包同步
- **测试校验对齐**：合并 `467a0fb`（`test: align v5.7.25 release highlights expectations`），使启动页版本亮点测试与当前版本保持一致。
- **继承 v5.7.25 全部修复**：包含 [#166](https://github.com/nobiyou/wx_channel/issues/166) 自定义文件名模板（`{date}` / `{datetime}` / `{duration}` / `{size}`）与安装目录 `config.yaml` 读取修复、图文实况打包 ZIP、批量下载三分类及纯净 Web 通道。

---

## 本次发布产物

- `wx_channel_v5.7.26.exe` / `wx_channel_v5.7.26.zip`：标准版
- `wx_channel_cloud_v5.7.26.exe` / `wx_channel_cloud_v5.7.26.zip`：Cloud 版
- `wx_channel_radar_v5.7.26.exe` / `wx_channel_radar_v5.7.26.zip`：Radar 版
- `SHA256SUMS.txt`：各可执行文件与 ZIP 压缩包的 SHA-256 校验值
