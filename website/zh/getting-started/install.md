# 安装

在 Linux 上安装 Docker 和 Compose 插件，确认 CPU 为 amd64 或 arm64。为网关预留 TCP 80、443 和可选的 UDP 443。

## 1. 创建配置

新建目录并将以下内容保存为 `docker-compose.yml`。管理端口只绑定本机，避免 Docker 发布端口后意外暴露控制台。数据保存在当前目录下的 `data/`。

```yaml
services:
  corvus:
    image: 'ghcr.io/corvus-gateway/gateway:latest'
    restart: unless-stopped
    logging:
      driver: json-file
      options:
        max-size: '10m'
        max-file: '3'
    ports:
      - '80:80'
      - '443:443'
      - '443:443/udp'
      - '127.0.0.1:9443:9443'
    volumes:
      - ./data:/data
```

## 2. 启动并读取初始令牌

```bash
docker compose up -d
docker compose logs corvus | grep setup_token
```

## 3. 创建管理员

如果服务器在远端，请在自己的电脑上运行以下命令，将用户名和主机名换成服务器的 SSH 登录信息。保持终端连接。

```bash
ssh -N -L 9443:127.0.0.1:9443 user@server.example.com
```

打开 `https://127.0.0.1:9443`。初始证书是自签名证书，确认连接的是自己的服务器。输入初始令牌、邮箱和至少 10 个字符的密码。请勿公开包含令牌的日志。

下一步：[创建代理主机](first-host.md)。

---

[查看英文详细文档](https://corvusgateway.org/docs/getting-started/install/)
