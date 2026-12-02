# 安全策略

## 支持版本

当前维护 `0.4.x` 系列。安全修复会优先进入最新版本，并在下一个补丁版本发布。

## 报告安全问题

请不要在公开 Issue 中披露以下内容：

- 下载器密码、Emby API Key、通知 Bot Token、Webhook 密钥
- 代理订阅链接、节点地址、mihomo `secret`
- 包含账号、Cookie、访问令牌的完整日志
- 可被利用的未修复漏洞细节

推荐通过 GitHub 仓库的 **Security → Report a vulnerability**（Security Advisories）私下报告，并附上：

- 受影响版本
- 复现步骤
- 影响范围
- 必要的脱敏日志

## 数据与密钥

- 应用数据保存在 `$TRIM_PKGVAR/data`，数据库为 SQLite。
- 下载器密码、代理订阅链接、mihomo `secret`、通知渠道配置、Emby API Key 使用 AES-GCM 加密。
- 加密密钥为 `$TRIM_PKGVAR/data/secret.key`，权限 `0600`。
- 备份导出默认排除密码、代理订阅链接、保存路径与本机加密字段。
- 应用不包含遥测，不会主动上传用户数据。
