# 升级与回退

先阅读[版本说明](https://github.com/corvus-gateway/corvus/releases)并[备份数据](../operations/backup.md)。在 Compose 目录执行以下命令。使用固定版本时，先更新镜像标签。

```bash
docker compose pull
docker compose up -d
docker compose logs --tail=100 corvus
```

验证管理登录、站点和证书。若新版本进行了数据库迁移，回退时使用旧镜像和升级前的配套备份。

---

[查看英文详细文档](https://corvusgateway.org/docs/getting-started/upgrade/)
