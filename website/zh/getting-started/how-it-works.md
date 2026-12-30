# 工作原理

浏览器通过域名连接 Corvus。网关根据主机名选择站点，处理 TLS 和访问规则，再把请求转发到后端。比如，用户访问 `https://photos.example.com`，后端只需在内网监听 `2283` 端口。

同一台服务器的 80 和 443 端口只能由一个入口占用。迁移时先用其他端口验证新配置，再切换入口。控制台使用独立的 9443 端口。

---

[查看英文详细文档](https://corvusgateway.org/docs/getting-started/how-it-works/)
