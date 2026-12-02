# 更新日志

本项目的版本变更记录。安装包与校验值请以 GitHub Releases 页面为准。

## 0.4.6 — 2026-12-02

### 修复

- 回退 0.4.4 引入的代理 `Transport.Clone()` 方案，改为在代理地址变化时创建全新的 `http.Transport`。
- 代理 `Transport` 在首次使用前设置 `Proxy`，并显式使用 HTTP/1.1（`ForceAttemptHTTP2=false`、ALPN 仅 `http/1.1`），修复 mihomo 代理下 Mikan 请求出现 `malformed HTTP response` 的问题。
- 替换代理 `Transport` 时关闭旧连接的空闲连接，避免残留连接继续使用旧状态。
- 遇到 `malformed HTTP response`、`HTTP/1.x transport connection broken`、`unexpected EOF`、`server closed idle connection` 时丢弃连接并重试一次。

### 测试

- 增加代理 `Transport` 配置、代理请求、无效代理地址与协议错误识别测试。

## 0.4.5 — 2026-11-30

### 加固

- 写接口要求 `X-Requested-With: XMLHttpRequest`，配合 Origin/Host 校验降低 CSRF 风险。
- 下载完成检测支持并发处理。
- 订阅目录扫描增加 15 秒缓存，减少重复 I/O。
- mihomo 日志启动时轮转，避免日志无限增长。
- 增加 `X-Content-Type-Options: nosniff`、`Referrer-Policy`、`Permissions-Policy` 等安全响应头。
- 补充安全、并发与生命周期回归测试。

## 0.4.4 — 2026-11-29

### 修复

- qBittorrent 403 重试时保留请求体。
- 订阅弹窗使用当前选中的字幕组。
- 推送失败不再错误标记为已推送。
- 备份排除本机加密字段并补齐 WAL 文件。
- aria2 查重与多文件路径处理。
- 限制 torrent 嵌套深度。
- 启动时正确读取限速与日志设置。
- 清理过期通知日志与缓存。

## 0.4.3 — 2026-11-28

### 修复

- 自动识别季度绝对集数与本地 `SxxExx` 文件名的集数偏移，跨季番组不再重复计入收录或缺失。

## 0.4.2 — 2026-11-27

### 修复

- 搜索、下载记录、我的订阅和通知渠道页面在无数据时只显示一个空状态，不再同时出现表格 `No Data` 与自定义空状态。

## 0.4.1 — 2026-11-26

### 修复

- 订阅缺集改为结合本地文件夹统计。
- 操作列按钮对齐，收起侧边栏图标对齐。
- 设置标签改为下划线样式，通知默认模板移入通知分页。
- 新增 qBittorrent Enhanced Edition 支持。
- Bangumi User-Agent 随版本更新。

## 0.4.0 — 2026-11-25

### 视觉更新

- 应用图标更换。
- 新增天空蓝浅色与深海蓝深色两套主题，可在「设置 → 常规 → 主题」切换。
- 统一卡片、标签、表格和背景纹理。
