# 第三方组件与许可证说明

Anime RSS 自研代码使用 MIT 许可证（见 `LICENSE`）。以下组件随应用或构建产物分发，遵循各自许可证。

## mihomo

- 项目：MetaCubeX/mihomo
- 版本：v1.19.34（linux amd64 compatible）
- 源码：https://github.com/MetaCubeX/mihomo
- 许可证：GPL-3.0
- 分发内容：`app/bin/mihomo`、`app/bin/geoip.metadb`
- 许可证原文：`licenses/GPL-3.0.txt`
- 说明：mihomo 作为独立子进程运行，通过 127.0.0.1 的控制器 API 与主程序通信；自研代码不链接其代码。GeoIP 数据来自 MetaCubeX/meta-rules-dat（下载时做 SHA-256 校验）。

## Go 依赖

- `modernc.org/sqlite` — BSD-3-Clause
- `golang.org/x/net/html` — BSD-3-Clause
- `gopkg.in/yaml.v3` — MIT / Apache-2.0
- `github.com/mozillazg/go-pinyin` — MIT

## 前端依赖

- Vue 3 — MIT
- Vue Router — MIT
- Element Plus — MIT
- Vite — MIT
- @element-plus/icons-vue — MIT

## 参考项目

- ani-rss（GPL-2.0）：仅参考产品思路与交互布局，未复制代码。
- AutoBangumi（MIT）：仅参考公开文档中的 RSS 参数与场景，未复制代码。

## 内容与合规

本应用不包含、不引用任何第三方客户端文件，不内置任何订阅链接，不登录第三方站点账号。应用只读取公开 RSS、搜索页与元数据接口。用户应确保订阅与下载行为符合所在地法律法规及站点条款。
