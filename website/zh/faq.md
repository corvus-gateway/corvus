# 常见问题

## 没有公网 80 端口可以申请证书吗？

可以使用 [DNS-01](proxy/certificates.md)。签发证书不会自动让内网服务可以从公网访问。

## 通配符能覆盖根域名吗？

`*.example.com` 不包含 `example.com`，需要同时填写两个名称。

## 如何迁移现有配置？

使用 [NPM 导入预览](getting-started/migrate-npm.md)，切换前保留旧环境和数据备份。

---

[查看英文详细文档](https://corvusgateway.org/docs/faq/)
