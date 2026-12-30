# 安装到 NAS

先确认 NAS 管理界面是否占用了 80 或 443。如果占用，请先准备备用管理入口，再调整端口。

在容器管理器中新建 Compose 项目，使用[安装示例](install.md)。将 `/data` 映射到持久化共享目录，确认容器能写入。重新创建容器后，检查原来的主机和证书是否仍在。

---

[查看英文详细文档](https://corvusgateway.org/docs/getting-started/nas/)
