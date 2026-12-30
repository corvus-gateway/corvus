# Jellyfin

为 Jellyfin 使用独立域名，例如 `jellyfin.example.com`。在 Corvus 中创建代理主机，将请求通过 HTTP 转发到共享 Docker 网络中的 `jellyfin:8096`。为域名申请证书，启用强制 HTTPS，并保留 WebSocket 支持。

以下可信代理设置已在 Jellyfin 10.11.11 上验证。

在 Jellyfin 的 **Dashboard → Networking → Known proxies** 中添加 Corvus 连接 Jellyfin 时使用的源 IP。共用 Docker 网络时，填写 Corvus 容器在该网络中的 IP。Jellyfin 在另一台设备上时，填写 Jellyfin 实际看到的 Corvus 来源地址。保存后重启 Jellyfin。

电视和手机应用直接使用 Jellyfin 登录。此主机应关闭 Corvus 的攻击应对模式、登录页面、HTTP Basic 认证和访问队列。如果正常的海报请求触发封禁，分别检查扫描检测与不良行为的排除列表。应用限速前，先使用观察模式。

从外部网络登录并播放媒体，然后对照 Jellyfin 仪表盘和 Corvus 流量监控中显示的客户端 IP。

---

[查看英文详细文档](https://corvusgateway.org/docs/guides/jellyfin/)
