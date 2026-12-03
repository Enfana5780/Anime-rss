# HTTP API

前缀：`/app/animerss/api`。除健康检查与静态资源外，生产环境要求 `X-Trim-Isadmin: true`；写接口还要求 `X-Requested-With: XMLHttpRequest`，并校验 Origin/Host。错误统一为：

```json
{ "code": "error_code", "message": "人类可读原因", "detail": null }
```

## 基础

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/health` | 健康检查 |
| GET | `/status` | 应用状态、保存目录是否设置 |
| GET | `/onboarding` | 首次使用流程状态 |
| GET | `/season?year=2026&season=秋` | 周表，返回 0–8 行 |
| GET | `/sp` | SP / 剧场版 / OVA 条目汇总 |

## 番组

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/anime` | `{bgm_subject_id}` 或 `{mikan_id}`，创建或获取番组 |
| GET | `/anime/:id` | 详情、字幕组、Bangumi 元数据 |
| POST | `/anime/:id/refresh` | 强制刷新元数据 |
| GET | `/anime/:id/items?source=mikan&subgroup=lolihouse` | 字幕组文件列表 |
| GET | `/covers/:id` | 本地缓存封面 |

## 检索

`POST /search`

默认使用 Mikan `Home/Search` 文件检索：

```json
{ "type": "mikan", "keyword": "死神" }
```

返回 `{groups, total, cached, limit}`。`groups` 按字幕组聚合，`items` 内是可直接推送的文件条目；`type` 省略时同样走 Mikan。

高级用法：

```json
{ "type": "anime", "keyword": "死神" }
```

返回 Bangumi 候选，用于创建番组。

```json
{ "type": "resource", "anime_id": 70, "keyword": "死神", "names": ["死神 千年血战篇"], "include_unmatched": true }
```

并行检索启用中的订阅源，返回 `{items, sources, errors}`。`matched` 为 false 的条目属于“待确认”。

## 订阅

| 方法 | 路径 | 说明 |
|---|---|---|
| GET/POST | `/subscriptions` | 列表、新建 |
| GET/PUT/DELETE | `/subscriptions/:id` | 详情、编辑、删除 |
| POST | `/subscriptions/:id/check` | 立即检查，返回推送统计 |
| POST | `/subscriptions/:id/fill` | `{mode, preview, item_ids}`：预览或执行补齐 |
| POST | `/subscriptions/:id/pause-week` | 暂停本周 |
| POST | `/subscriptions/:id/archive` / `restore` | 归档 / 恢复 |
| POST | `/subscriptions/:id/enable` | `{enabled}` |
| POST | `/push` | `{item_ids, subscription_id?, downloader_id?}` 手动推送 |
| GET | `/downloads?status=&downloader=` | 下载记录 |
| POST | `/downloads/:id/retry` | 重试失败项 |
| POST | `/torrents/inspect` | 上传 .torrent 预览文件（multipart `torrent`） |
| POST | `/torrents/push` | 合集导入推送（multipart：`torrent`、`files` JSON、`title`、`anime_id`、`downloader_id`） |

新建订阅请求示例：

```json
{
  "anime_id": 70,
  "title": "死神 千年血战篇-祸进谭",
  "mode": "bangumi_subgroup",
  "source_id": "mikan",
  "subgroup_keys": ["lolihouse"],
  "params": {"t_cst": "22:00"},
  "filters": {
    "resolutions": ["1080p"],
    "language": "any",
    "allow_batch": false,
    "skip_half_episode": true,
    "latest_only": false,
    "episode_offset_auto": "from_one",
    "episode_offset": 0
  },
  "save_template": "${title}/Season ${seasonFormat}",
  "backfill_policy": "latest",
  "backfill_confirmed": false
}
```

## 设置与数据源

| 方法 | 路径 | 说明 |
|---|---|---|
| GET/PUT | `/settings` | 设置；保存目录会做授权与写入校验 |
| GET | `/paths/authorized` | `TRIM_DATA_ACCESSIBLE_PATHS` 与可写状态 |
| GET | `/templates` | 预设模板 |
| POST | `/templates/preview` | `{template, anime_id?, title?, episode?, subgroup?}` |
| GET/PUT | `/sources` | 订阅源（`{sources: [...]}`） |
| POST | `/sources/:id/test` | 轻量健康检查 |
| GET/PUT | `/search-sources` | 搜索模板（必须含 `%s`） |
| GET/PUT | `/metadata-sources` | Bangumi API / User-Agent / TMDB 禁用说明 |
| GET/POST | `/notifications` | 通知渠道列表、新建 |
| PUT/DELETE | `/notifications/:id` | 修改、删除 |
| POST | `/notifications/:id/test` | 发送测试消息 |
| GET | `/notifications/logs` | 最近发送记录 |

## 下载器

| 方法 | 路径 | 说明 |
|---|---|---|
| GET/POST | `/downloaders` | 列表、新建（密码只写） |
| PUT/DELETE | `/downloaders/:id` | 修改、删除 |
| POST | `/downloaders/:id/test` | 返回版本 |
| POST | `/downloaders/:id/default` | 设为默认 |

支持 `qbittorrent`、`transmission`、`aria2`。地址不含路径时自动补 `/transmission/rpc` 或 `/jsonrpc`。

## 代理

| 方法 | 路径 | 说明 |
|---|---|---|
| GET/PUT | `/proxy/subscription` | 读取脱敏 / 保存并校验 YAML |
| GET | `/proxy/status` | 进程与控制器状态 |
| POST | `/proxy/start` `/stop` `/restart` | 进程控制 |
| GET | `/proxy/nodes` | 分组与当前节点 |
| PUT | `/proxy/select` | `{group, node}` |
| GET | `/proxy/nodes/:name/delay` | 延迟测试 |
| GET | `/proxy/logs?tail=200` | 内核日志尾部 |

## 备份

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/backup/export` | 导出 JSON（不含密码/订阅链接） |
| POST | `/backup/import` | 导入 JSON |



## M2 设置字段

`PUT /settings` 新增：

- `postprocess_enabled`：下载完成后执行后处理
- `rename_mode`：`pn` / `advance` / `custom` / `off`
- `rename_template`：自定义文件名模板
- `emby_url`、`emby_api_key`（只写/脱敏）、`emby_library_ids`、`emby_delay_sec`
- `completed_root`、`completed_template`、`auto_migrate_finished`
- `auto_replace`：同集更高版本自动替换（默认关闭）
- `notify_template`：全局通知模板

订阅 `filters.fish_days` 控制摸鱼检测天数（7–365）；订阅 `notify_enabled` 关闭时跳过通知与后处理。

## 检查日志与存储

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/check-logs?subscription_id=&limit=200` | 订阅检查记录，按时间倒序 |
| DELETE | `/check-logs` | 清空全部检查记录 |
| GET | `/storage` | 日志、封面缓存大小与检查/通知记录数量 |
| POST | `/storage/clear-logs` | 清空日志文件、检查日志和通知发送记录；代理运行时会重启 |
| POST | `/storage/clear-covers` | 删除全部封面缓存并清空 `cover_file` 引用，不影响订阅和视频 |
