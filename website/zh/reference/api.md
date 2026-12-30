# HTTP API

控制台使用管理端口下的 JSON API。在 API 令牌页创建只读令牌，用 `Authorization: Bearer` 发送。以下命令列出 DNS 服务商，证书文件应来自可信渠道。

```bash
curl --cacert ./admin-ca.pem -H "Authorization: Bearer $CORVUS_TOKEN" https://admin.example.com:9443/api/acme/dns-providers
```

完整字段与权限见 [API 参考](https://github.com/corvus-gateway/corvus/blob/main/docs/API.md)。

---

[查看英文详细文档](https://corvusgateway.org/docs/reference/api/)
