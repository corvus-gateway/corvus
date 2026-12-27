# Forgejo 与 Gitea

将网页域名转发到应用的 HTTP 端口，设置 `ROOT_URL` 为公开 HTTPS 地址。分别测试克隆、推送和大文件上传。

Git over SSH 需要单独的 TCP 入口，普通 HTTP 代理主机不能转发 SSH。确保应用展示的 SSH 端口与公网映射一致。

---

[查看英文详细文档](https://corvusgateway.org/docs/guides/forgejo/)
