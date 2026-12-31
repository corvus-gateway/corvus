# Corvus 简体中文文档

Corvus 将反向代理、Web 应用防火墙和管理控制台放在一个容器里。你可以用域名访问内网应用，在网关统一管理证书、请求日志和访问策略。

## 从这里开始

1. [安装 Corvus](getting-started/install.md)，或查看 [NAS 部署](getting-started/nas.md)。
2. [添加第一个代理主机](getting-started/first-host.md)，也可以[从 Nginx Proxy Manager 迁移](getting-started/migrate-npm.md)。
3. [申请 HTTPS 证书](proxy/certificates.md)，支持阿里云和腾讯云 DNSPod。
4. 在[流量监控](operations/traffic.md)中检查来源，再配置[访问规则](security/rules.md)。

![Corvus 控制台演示](img/demo.gif){ .shot }

## 常用方案

- 家庭服务器：[Home Assistant](guides/home-assistant.md)、[Jellyfin](guides/jellyfin.md)、[Immich](guides/immich.md)、[Vaultwarden](guides/vaultwarden.md)
- 业务服务：[n8n](guides/n8n.md)、[Grafana](guides/grafana.md)、[Uptime Kuma](guides/uptime-kuma.md)、[AdGuard Home](guides/adguard-home.md)
- 维护：[备份](operations/backup.md)、[升级](getting-started/upgrade.md)、[排查故障](reference/troubleshooting.md)

中文版提供各主题的操作要点。页面底部可打开英文版，查阅完整参数、示例和限制。

---

[查看英文详细文档](https://corvusgateway.org/docs/)
