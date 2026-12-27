# 证书与 DNS 验证

可以在代理主机的 TLS 设置中直接申请证书，也可以在证书页统一签发、上传和续期。先确认域名由哪家 DNS 服务商托管，域名注册商和 DNS 服务商可能不同。

## 选择验证方式

- **HTTP-01** 适合单个公开站点。域名需指向网关，外网能访问 TCP 80。
- **DNS-01** 通过 DNS API 创建临时 TXT 记录。适用于通配符和内网服务，无需开放 80 端口。域名必须能在公共 DNS 中完成验证。

## 使用阿里云或 DNSPod 申请通配符证书

1. 在证书页选择 ACME 签发。要同时覆盖根域名和一级子域名，请填写 `example.com` 和 `*.example.com`。
2. 选择 DNS-01，然后按下表选择凭据类型。为专用子账号授予目标域名所需的查询、新增和删除解析记录权限。
3. 将下方对应的字段填入凭据框，每行一个键值对。替换示例值，或引用挂载到容器内的密钥文件。
4. 建议先使用测试环境确认解析生效，再切换到正式环境申请。证书有效后在代理主机的 TLS 设置中选择该证书。

| 控制台选项 | 凭据来源 |
| --- | --- |
| Aliyun (Alibaba Cloud DNS) | 阿里云 RAM 用户的 AccessKey ID 和 AccessKey Secret |
| Tencent Cloud DNSPod | 腾讯云 API 密钥 SecretId 和 SecretKey |
| DNSPod (API token) | DNSPod 专用令牌，格式为数字 ID、英文逗号和 Token |

### 阿里云云解析 DNS

```ini
dns_aliyun_access_key = file:/run/secrets/aliyun_id
dns_aliyun_access_key_secret = file:/run/secrets/aliyun_secret
```

### 腾讯云 DNSPod

```ini
dns_tencentcloud_secret_id = file:/run/secrets/tencent_id
dns_tencentcloud_secret_key = file:/run/secrets/tencent_key
```

### DNSPod 专用令牌

```ini
dns_dnspod_api_token = 12345,REPLACE_WITH_TOKEN
```

请勿把腾讯云的 SecretId 和 SecretKey 拼接成 DNSPod 令牌。两种凭据对应不同的 API。

## 续期与排查

凭据加密保存，可供多个证书复用。若使用文件，请确保重建容器后仍能读取。更换密钥后请及时检查续期。

签发期间可运行 `dig TXT _acme-challenge.example.com` 检查解析。若没有记录，请核对权威 DNS、账号权限和域名。若记录已出现，请等待传播并查看证书详情中的错误信息。

查看[全部服务商与凭据格式（英文）](https://corvusgateway.org/docs/proxy/certificates/#dns-01)。

---

[查看英文详细文档](https://corvusgateway.org/docs/proxy/certificates/)
