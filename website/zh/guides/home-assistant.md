# Home Assistant

将主机转发到 Home Assistant 的 8123 端口，启用 WebSocket。配置 Home Assistant 的 `use_x_forwarded_for` 和 `trusted_proxies`，只信任直接相连的代理。

重启后测试登录、实时状态更新和移动应用。出现 400 时，检查后端日志中的代理来源地址。

---

[查看英文详细文档](https://corvusgateway.org/docs/guides/home-assistant/)
