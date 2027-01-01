<div align="center">
  <img src="ICON.PNG" width="112" alt="Anime RSS 图标">
  <h1>Anime RSS · 番剧订阅</h1>
  <p>面向飞牛 fnOS 的新番订阅与自动下载工具</p>

  ![platform](https://img.shields.io/badge/platform-fnOS%20x86-0284c7?style=flat-square)
  ![go](https://img.shields.io/badge/Go-1.24+-00ADD8?style=flat-square&logo=go&logoColor=white)
  ![vue](https://img.shields.io/badge/Vue-3-42b883?style=flat-square&logo=vue.js&logoColor=white)
  ![license](https://img.shields.io/badge/license-MIT-22c55e?style=flat-square)
  ![version](https://img.shields.io/badge/version-0.5.1-0ea5e9?style=flat-square)
  [![GitHub](https://img.shields.io/badge/GitHub-Anime--rss-181717?style=flat-square&logo=github)](https://github.com/Enfana5780/Anime-rss)
</div>

Anime RSS（中文名：番剧订阅）是一个运行在飞牛 fnOS 上的新番订阅工具。它从 Mikan 获取当季周表和番组详情，按字幕组或关键词建立订阅，自动检查新集，并把种子直接推送到 qBittorrent、qBittorrent Enhanced Edition、Transmission 或 aria2。

> 本工具为中立的技术辅助工具，不存储或分发任何内容。订阅源、下载器与代理均由用户自行配置，用户对内容的合法使用负责。

## 蜜柑公共接口

默认优先通过 [Public API v1](https://mikanani.kas.pub/api/v1/docs) 获取季度周表、番组详情、资源列表及搜索结果。沿用当前蜜柑站点地址、代理和本地订阅，不需要账号或 Token。单组订阅按字幕组编号查询，多组订阅按番组分页获取后在本地筛选。接口异常时自动回退到网页或 RSS。可在「设置 → 数据源 → 信息源」关闭「蜜柑 API v1」。

启用「蜜柑复核」时，下载完成后可使用官方站点的实时详情核对总集数。返回 0 或缺少总集数时查询 Bangumi，不用资源数量推断完结。条目或集数存在冲突时保留订阅。关闭「蜜柑复核」后，蜜柑来源的订阅需经 Bangumi 确认才能自动归档。

## 界面预览

### 新番周表

![新番周表](docs/screenshots/season.png)

### Mikan 资源检索

![Mikan 资源检索](docs/screenshots/search.png)

### 我的订阅

![我的订阅](docs/screenshots/subscriptions.png)

## 功能

- **新番周表**：浏览 Mikan 当季周表，支持周一至周日、剧场版和 OVA，封面本地缓存。
- **资源检索**：直接搜索 Mikan，结果按字幕组分类，可推送单集。
- **番组详情**：首次打开时加载全部字幕组和文件，之后读取缓存。
- **自动订阅**：支持番组 + 字幕组、关键词、自定义 RSS 三种方式。
- **定时检查**：按播出时间检查新集，支持暂停本周、补齐、归档和自动禁用。
- **下载器**：支持 qBittorrent、qBittorrent Enhanced Edition、Transmission、aria2，可添加多个实例。
- **后处理**：下载完成后可重命名、刷新 Emby、迁移完结目录或清理下载器任务。
- **通知**：支持 Telegram、SMTP、Server酱、Bark、Webhook、AstrBot。
- **代理**：内置 mihomo，支持导入订阅、选择节点和延迟测试。
- **数据管理**：支持备份导入导出，密码和订阅等敏感信息加密保存。
- **存储与日志**：在设置中查看日志、封面缓存大小，并按需手动清理。

## 使用流程

1. 在「新番周表」选择季度，点开想看的番组。
2. 查看字幕组和文件，直接推送单集，或订阅整个番组。
3. 应用会按播出时间检查新集，并自动推送到下载器。
4. 下载完成后，可按设置重命名、刷新 Emby 或迁移到完结目录。

## 安装

### 从 Releases 安装

1. 打开 [GitHub Releases](https://github.com/Enfana5780/Anime-rss/releases/latest)，下载最新的 `animerss.fpk`。
2. 在飞牛 fnOS 应用中心选择「手动安装」，上传 FPK。
3. 安装完成后，在应用设置中授权一个用于保存番剧的文件夹。
4. 打开「番剧订阅」，进入「设置 → 常规」，选择保存根目录并保存。

> 默认保存根目录刻意留空。应用不会猜测路径；未设置前，界面和接口都会提醒。

### 系统要求

- 飞牛 fnOS x86（`linux/amd64`），`os_min_version = 1.1.8`
- 原生应用，非 Docker
- 至少一个受支持的下载器（qBittorrent、qBittorrent Enhanced Edition、Transmission 或 aria2）

## 首次配置

1. **保存目录**：设置 → 常规 → 保存根目录。剧场版默认保存到根目录下的 `剧场版/`。
2. **下载器**：设置 → 下载器 → 添加实例 → 测试连接 → 设为默认。
3. **数据源**：默认只启用 Mikan；dmhy、bangumi.moe、Nyaa 默认关闭，可按需开启。
4. **代理（可选）**：设置 → 代理 → 导入订阅 → 启动 mihomo → 选择节点；再在数据源中为需要代理的源选择「代理」。
5. **通知（可选）**：设置 → 通知 → 选择通知风格 → 保存风格 → 添加渠道 → 发送测试消息。番喵撒娇和温柔陪伴按事件随机选句，可在预览中点「换一句」。渠道独立模板优先，留空时跟随全局设置。
6. **订阅**：新番周表 → 点击卡片 → 选择字幕组 → 订阅此番；或到「检索」直接搜索并推送单集。

## 构建 FPK

```bash
./scripts/fetch-mihomo.sh     # 下载并校验 mihomo 与 geoip.metadb
./scripts/build.sh            # 测试、编译后端、构建前端并打包
```

需要 Go 1.24+、Node.js 20+ 和官方 `fnpack 1.2.3`，或用 `FNPACK=/path/to/fnpack` 指定。产物为 `package/animerss.fpk`。

如不想打入 mihomo：`SKIP_MIHOMO=1 ./scripts/build.sh`。mihomo 固定 `v1.19.34`，以 GPL-3.0 分发，许可证与源码地址见 [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md)。

## 文档

- [HTTP API](docs/API.md)
- [构建与部署](docs/BUILD.md)
- [第三方组件与许可证](THIRD_PARTY_NOTICES.md)
- [更新日志](CHANGELOG.md)
- [安全策略](SECURITY.md)

## 免责声明

本应用不存储、不内置、不分发任何影视资源，也不提供账号、订阅链接或节点。所有数据源、下载器与代理均由用户自行配置。请确保你的订阅、下载与分发行为符合所在地法律法规及站点条款。

## 许可证

自研代码以 MIT 许可证发布，见 [`LICENSE`](LICENSE)。mihomo 为 GPL-3.0，随包附许可证原文与源码地址；本项目自研代码与其保持独立进程边界。
