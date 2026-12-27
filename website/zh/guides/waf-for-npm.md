# 为 NPM 增加 WAF

先选择一个测试域名，把 Corvus 放在 NPM 前面，并让 NPM 使用内网地址或其他端口。确认 Host 头、HTTPS 跳转和真实客户端 IP 正确。

避免两个代理同时处理同一域名的证书验证。若希望简化部署，可[导入 NPM 配置](../getting-started/migrate-npm.md)。

---

[查看英文详细文档](https://corvusgateway.org/docs/guides/waf-for-npm/)
