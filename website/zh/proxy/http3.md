# HTTP/3 与 QUIC

先配置有效的 TLS 证书并确认 HTTPS 正常。将 UDP 443 映射到容器，在防火墙和路由器上允许该端口，然后在主机的 TLS 设置中启用 HTTP/3。

保留 TCP 443，供不支持 QUIC 的客户端使用。用浏览器开发者工具查看网络请求的协议列，重新加载后查找 `h3`。如果前面还有 CDN，应区分浏览器到 CDN 和 CDN 到源站的连接。

---

[查看英文详细文档](https://corvusgateway.org/docs/proxy/http3/)
