
# AdGuard Home

将 AdGuard Home 与 Corvus 放在同一个 Docker 网络中，将代理主机转发到 AdGuard Home 的 Web 端口，并启用 HTTPS。无需在 Docker 主机上公开 Web 端口。

如果 Corvus 负责 TLS 终止，需要在 AdGuard Home 中允许通过内部 HTTP 连接接收 DNS-over-HTTPS（DoH）请求。根据版本设置 `http.doh.insecure_enabled` 或 `tls.allow_unencrypted_doh`。

在 `dns.trusted_proxies` 中添加 Corvus 的地址，使 AdGuard Home 能够识别客户端 IP 并应用针对客户端的过滤规则。

使用登录页面保护管理界面时，将 `/dns-query` 添加到无需登录的路径中。避免对 DoH 请求使用浏览器挑战、访问队列或过于严格的速率限制。

测试 GET 和 POST 方式的 DoH 请求，确认 DNS 查询正常、查询日志中的客户端 IP 正确，并且管理界面仍受登录保护。

普通 DNS 和 DNS-over-TLS 需要使用 TCP/UDP 流转发，而不是 HTTP 代理主机。

---

[查看英文详细文档](https://corvusgateway.org/docs/guides/adguard-home/)
