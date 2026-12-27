# 环境变量

在 Compose 的 `environment` 中配置容器启动参数。例如，首次部署可以设置至少 12 个字符的 `CORVUS_SETUP_TOKEN`，也可使用自动生成的令牌。

修改后运行 `docker compose up -d` 重新创建容器。检查日志是否正常启动，不要将含凭据的配置提交到版本库。

---

[查看英文详细文档](https://corvusgateway.org/docs/reference/configuration/)
