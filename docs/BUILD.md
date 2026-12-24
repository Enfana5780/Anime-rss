# 构建与部署

## 依赖

- Go 1.24+（开发机在 Go 1.27 上验证）
- Node.js 20+、npm
- 官方 fnpack 1.2.3（macOS arm64 可用 `fnpack-1.2.3-darwin-arm64`）
- macOS/Linux 构建机（交叉编译后端到 linux/amd64）

本地可将 fnpack 放在项目的 `.tools/fnpack`，也可设置 `FNPACK` 指定路径。签名沿用本机 fnpack 配置。仅在本机测试时可用 `FNPACK_NOSIGN=1 ./scripts/build.sh` 生成未签名包。代理内核按解压后的二进制校验，GeoIP 数据库按原文件校验。已有文件通过校验后可直接复用。

## 一键构建

```bash
./scripts/fetch-mihomo.sh
./scripts/build.sh
```

`build.sh` 会：

1. `go test ./...`
2. `CGO_ENABLED=0 GOOS=linux GOARCH=amd64` 编译到 `package/app/bin/animerss-server`
3. `npm ci` + `npm run build`，产物到 `package/app/www`
4. 校验 mihomo / geoip 资源
5. 复制 MIT 与第三方许可证
6. 调用 `fnpack build`，输出 `package/animerss.fpk`

如不想打入 mihomo：`SKIP_MIHOMO=1 ./scripts/build.sh`。此时代理页会提示未检测到内核。

## mihomo 固定版本

- 版本：v1.19.34
- 资源：`mihomo-linux-amd64-compatible-v1.19.34.gz`
- 二进制 SHA-256：`5b6644c487e5dffae86b0e0e9bb5cec445579a3a9d03977c09576fee2aeefc01`
- GeoIP SHA-256：`f38b37e6616b11eb32142cc73303f277b6504491e15c7edf9afba0c7a72cd775`

可通过 `MIHOMO_URL`、`MIHOMO_SHA256`、`GEOIP_URL`、`GEOIP_SHA256` 覆盖。

## 安装测试

```bash
appcenter-cli install-fpk package/animerss.fpk
appcenter-cli start animerss
appcenter-cli stop animerss
```

安装后：

- 统一网关入口：`/app/animerss/`
- socket：`$TRIM_APPDEST/app.sock`
- 数据：`$TRIM_PKGVAR/data`
- 日志：`$TRIM_PKGVAR/logs`

## 发布 GitHub Release

1. 更新 `package/manifest` 的 `version`、`changelog`，并在 `CHANGELOG.md` 记录变更。
2. 执行 `./scripts/build.sh`，确认 `go test` 与前端构建通过。
3. 记录安装包校验值：

   ```bash
   shasum -a 256 package/animerss.fpk
   ```

4. 创建与版本一致的 tag，例如 `v0.4.18`，在 GitHub Release 中上传 `package/animerss.fpk`，并附上 SHA-256。
5. 仓库本身不提交 `package/animerss.fpk`、`package/app/bin/`、`package/app/www/` 与 `web/node_modules/`，这些路径已在 `.gitignore` 中排除。

## 手工检查清单

- `manifest`、`config/privilege`、`config/resource` 为合法格式；图标 64/256 存在。
- `cmd/main` start/stop/status 返回 0/0/0 或 3。
- 应用启动后网关占位页可打开，管理员可访问，非管理员 403。
- 授权目录变更后 `config_callback` 重启服务。
- 卸载选择“保留数据”时 `$TRIM_PKGVAR` 保留；选择删除时只删除应用数据，绝不删除用户下载目录。
