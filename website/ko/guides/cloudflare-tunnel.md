---
description: "서버에 공인 IP가 없을 때 Cloudflare Tunnel 뒤에서 Corvus를 운영하는 방법입니다. 터널을 https://corvus:443으로 향하게 하고, Cloudflare API 토큰으로 DNS-01 인증서를 받고, 신뢰 프록시로 설정해 실제 방문자 IP를 살리는 방법을 설명합니다."
keywords: [Cloudflare Tunnel, cloudflared, CGNAT, 공인 IP 없음, DNS-01, 신뢰 프록시, CF-Connecting-IP]
---

# Cloudflare Tunnel 뒤의 Corvus

서버에 공인 IP가 없으면 — CGNAT, 모바일 회선, 포트 포워딩이 안 되는 네트워크 —
Cloudflare Tunnel을 쓰면 라우터에서 아무것도 열지 않고 공개 주소를 얻을 수
있습니다. `cloudflared`가 Corvus 옆에서 돌아가며 Cloudflare로 나가는 연결을
맺고, Cloudflare는 방문자를 그 터널로 보내 Corvus까지 전달합니다. 그러면
라우터에서 80·443 포트를 포워딩할 필요가 없습니다. 9443 포트는 콘솔 전용으로
로컬에만 둡니다.

틀리기 쉬운 설정이 세 가지 있습니다. 터널은 HTTPS로 Corvus를 향해야 하고,
인증서는 HTTP-01이 아니라 DNS-01로 받아야 하며, 실제 방문자 IP는 **신뢰 프록시**
클라이언트 IP 모드가 필요합니다. 아래에서 하나씩 설명합니다.

## 1. Corvus 옆에서 cloudflared 실행하기

Cloudflare Zero Trust 대시보드에서 터널을 만들고 토큰을 복사합니다. 그다음
Corvus와 같은 `docker-compose.yml`에 `cloudflared` 서비스를 추가합니다. Corvus와
공유하는 네트워크에 두세요.

```yaml
services:
  corvus:
    image: 'ghcr.io/corvus-gateway/gateway:latest'
    restart: unless-stopped
    ports:
      - '9443:9443'
    volumes:
      - ./data:/data
    networks:
      - proxy

  cloudflared:
    image: 'cloudflare/cloudflared:latest'
    command: tunnel --no-autoupdate run --token <your-tunnel-token>
    restart: unless-stopped
    networks:
      - proxy

networks:
  proxy:
    external: true
```

공유 네트워크가 아직 없다면 `docker network create proxy`로 한 번 만듭니다.
방법은
[Corvus를 다른 컨테이너와 연결하기](../getting-started/first-host.md#before-you-start)를
참고하세요. `docker compose up -d`로 실행합니다. 여기서 Corvus는 9443만
공개합니다. 터널이 앞에 있으면 호스트에서 80·443을 열 필요가 없습니다.

`cloudflared`에는 공유 네트워크에서 고정 주소를 주거나, 전용 Docker 네트워크를
따로 두는 것이 좋습니다. 4단계에서 그 주소가 필요하고, 재시작할 때마다 바뀌는
주소는 틀리기 쉽습니다. 고정 주소를 쓰려면 네트워크를 서브넷과 함께
만들고(`docker network create --subnet 172.30.0.0/24 proxy`), cloudflared 서비스의
`networks` 항목에 `ipv4_address`를 지정하세요.

## 2. 터널은 HTTP가 아니라 HTTPS로 향하게 하기

터널의 공개 호스트 이름 설정에서 서비스를 `http://corvus:80`이 아니라
`https://corvus:443`으로 지정합니다. TLS 설정에서는 원본 서버 이름을 공개
도메인으로 지정해야 Corvus가 맞는 인증서를 고릅니다.

이것이 중요한 이유는 프록시 호스트의 **HTTPS로 강제 이동**이 평문 HTTP로 Corvus에
닿는 모든 요청을 리디렉션하기 때문입니다. 터널이 `http://corvus:80`을 향하면
요청이 `https://`로 리디렉션되고, 터널을 통해 다시 HTTP로 돌아와 무한히
반복됩니다. 터널을 `https://corvus:443`으로 향하게 하면 처음부터 HTTPS로 Corvus에
닿으므로 반복이 생기지 않습니다.

## 3. DNS-01로 인증서 받기

Let's Encrypt HTTP-01은 포트 80이 인터넷에서 닿아야 합니다. 터널로만 닿는
서버에는 그 조건이 없습니다. 대신 DNS-01을 쓰세요. Corvus가 DNS 업체에 TXT
레코드를 만들어 도메인 소유권을 증명합니다. 자세한 내용은
[DNS-01](../proxy/certificates.md#dns-01)을 참고하세요.

Cloudflare에서는 인증서의 DNS 인증 정보에 API 토큰을 넣습니다.
`dns_cloudflare_api_token`입니다. 토큰에는 해당 영역의 **Zone → DNS → Edit**과
**Zone → Read** 권한이 필요합니다. DNS-01은 와일드카드 인증서
(`*.example.com`)에도 쓸 수 있습니다.

## 4. 실제 방문자 IP

연결은 Cloudflare의 공개 대역이 아니라 `cloudflared` 컨테이너에서 Corvus에
닿으므로, 호스트의 **클라이언트 IP** 옵션 **Cloudflare**는 맞지 않습니다. 그
모드는 `CF-Connecting-IP`를 Cloudflare 공식 IP 대역에서 온 요청에 대해서만
신뢰합니다. 대신 호스트를 **신뢰 프록시**로 설정하고, 헤더가 어디서 오는지
Corvus에 알려 주세요.

1. **네트워크** 페이지에서 **신뢰 프록시 CIDR** 아래에 `cloudflared` 컨테이너의
   주소(또는 전용 네트워크의 서브넷)를 추가합니다.
2. **실제 IP 헤더**로 `CF-Connecting-IP`를 선택합니다.

!!! warning
    신뢰 프록시를 잘못 지정하면 클라이언트가 IP를 위조해 Rate Limit과 차단을
    우회할 수 있습니다. **신뢰 프록시 CIDR**에는 내 프록시의 주소만 넣어야 하며,
    `0.0.0.0/0`은 절대 넣지 마세요.

세 모드의 차이는 [클라이언트 IP](../proxy/proxy-hosts.md#client-ip)를
참고하세요.

## 5. 제대로 됐는지 확인하기

집 밖 네트워크에서 사이트 하나를 연 뒤, Corvus의 **트래픽 관제** →
**요청 로그**를 봅니다. 항목마다 `cloudflared` 컨테이너 주소가 아니라 실제
공인 IP가 보여야 합니다. 모든 방문자가 같은 IP로 보인다면 호스트가 여전히
접속한 상대의 주소를 읽고 있다는 뜻입니다. 4단계로 돌아가 **신뢰 프록시 CIDR**과
**실제 IP 헤더**를 확인하세요.

## 함께 보기

- 터널이 뜬 뒤 나머지 점검 목록은
  [인터넷에 공개한 셀프 호스팅 서비스 보안](secure-self-hosted.md)을 참고하세요.
- [Corvus는 Cloudflare나 터널 뒤에서도 동작하나요?](../faq.md)
