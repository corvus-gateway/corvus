# Nextcloud

将主机转发到 Nextcloud 容器的 80 端口（共享 Docker 网络），申请 Let's Encrypt 证书并开启强制 HTTPS。在 Nextcloud 中配置 `trusted_proxies`、`overwriteprotocol`（`https`）、`overwrite.cli.url` 和 `trusted_domains`（或对应 Docker 环境变量 `TRUSTED_PROXIES`、`OVERWRITEPROTOCOL`、`OVERWRITECLIURL`、`NEXTCLOUD_TRUSTED_DOMAINS`）。

大文件上传需调高最大上传大小（默认 100 MB，设为 `0` 表示不限制）；启用 WebSocket 时默认上游超时为 1 小时。若开启扫描器或异常行为封禁，请将 Nextcloud 主机或 `/remote.php/` 加入排除列表，并且不要对整个主机开启浏览器质询或登录页。

---

[查看英文详细文档](https://corvusgateway.org/docs/guides/nextcloud/)
