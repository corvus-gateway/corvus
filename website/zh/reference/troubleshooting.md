# 故障排查

先检查容器和最近的日志。

```bash
docker compose ps
docker compose logs --tail=100 corvus
```

- 无法连接：核对 DNS、端口映射与防火墙。
- 502：从网关网络检查后端协议、地址和证书。
- 403：查找同一时间的安全事件和后端日志。
- 证书签发失败：核对验证方式及权威 DNS 的 TXT 记录。
- 跳转循环：检查上游代理和应用对 HTTPS 的判断是否一致。

---

[查看英文详细文档](https://corvusgateway.org/docs/reference/troubleshooting/)
