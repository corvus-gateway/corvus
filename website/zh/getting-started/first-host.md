# 第一个代理主机

以 `photos.example.com` 为例，先将域名的 A 记录指向网关。如果配置了 AAAA，也要验证 IPv6 可达。

1. 在代理主机列表中新建主机，填写域名。
2. 选择后端实际使用的协议，输入地址和端口，例如 `http`、`immich`、`2283`。容器名需要共享 Docker 网络。
3. 测试连接，保存并部署。使用浏览器访问域名。
4. 在 TLS 设置中选择或申请[证书](../proxy/certificates.md)，验证 HTTPS 后再强制跳转。

若返回 502，请先检查容器网络。容器中的 `localhost` 指向容器本身。

---

[查看英文详细文档](https://corvusgateway.org/docs/getting-started/first-host/)
