---
description: "스트림으로 HTTP가 아닌 서비스(데이터베이스, SSH, MQTT, VPN, 게임 서버)의 TCP·UDP 포트를 전달합니다."
---

# 스트림 (TCP/UDP)

스트림은 HTTP를 쓰지 않는 서비스(데이터베이스, SSH, MQTT, VPN, 게임 서버)를 위해 TCP 또는 UDP
포트를 다른 호스트로 전달합니다.

![스트림](../img/streams.png){ .shot }

**스트림 추가**를 누르고 다음을 설정합니다.

![스트림 입력 화면](../img/stream-form.png){ .shot .panel }

| 필드 | 의미 |
|---|---|
| **수신 포트** | Corvus가 수신할 포트 |
| **프로토콜** | TCP, UDP 또는 둘 다 |
| **전달 대상** | 서비스의 호스트 / IP와 포트(프록시 호스트와 같은 [전달 대상](proxy-hosts.md#forward-targets)) |
| **인증서** | 선택 사항, TCP 전용: Corvus가 TLS를 종료하고 평문 TCP로 전달합니다. 인증서가 발급되면 TCP 포트가 열립니다 |
| **메모** | 선택 사항, 사람이 보는 용도([프록시 호스트와 같음](proxy-hosts.md#notes)) |
| **PROXY protocol** | 선택 사항, TCP 전용: 터널에서 받거나 서비스로 보냅니다([아래](#proxy-protocol)) |
| **IP 차단 적용** | 켜짐: [차단된 주소](../security/bans.md)의 연결을 거부합니다([아래](#ip-bans)) |

## 포트 공개 { #publish-the-port }

기본 브리지 네트워크에서는 Docker가 `docker-compose.yml`에 적힌 포트만 전달합니다. 스트림 포트를
모두 여기에 추가하고 `docker compose up -d`로 적용하세요.

```yaml hl_lines="6 7"
    ports:
      - '80:80'
      - '443:443'
      - '9443:9443'
      - '5432:5432'       # stream: PostgreSQL (TCP)
      - '1194:1194/udp'   # stream: OpenVPN (UDP)
```

`network_mode: host`라면 따로 할 일이 없습니다.

## PROXY protocol { #proxy-protocol }

스트림은 연결 내용을 읽지 않고 그대로 넘기므로 서비스에는 Corvus의 주소가 보이고, TCP 터널 뒤에서는
Corvus에도 터널의 주소만 보입니다. [PROXY protocol](https://www.haproxy.org/download/2.9/doc/proxy-protocol.txt)은
연결 맨 앞의 헤더로 방문자 주소를 전달합니다. 스트림마다 이를 위한 스위치가 두 개 있습니다(TCP 전용:
UDP만 쓰는 스트림에서는 보이지 않고, **TCP + UDP**에서는 TCP 수신에만 적용되며 UDP는 그대로입니다).

| 스위치 | 하는 일 |
|---|---|
| **PROXY protocol 받기** | 이 포트의 모든 연결은 터널이나 로드 밸런서(FRP, HAProxy, 클라우드 로드 밸런서)가 보낸 PROXY protocol 헤더(v1 또는 v2)로 시작해야 합니다. **신뢰할 PROXY protocol 출처**에서 온 연결이면 헤더의 방문자 주소를 사용합니다 |
| **백엔드에 PROXY protocol 보내기** | Corvus가 방문자 주소를 PROXY protocol(v1) 헤더로 서비스에 보냅니다. 서비스가 이 헤더를 기대하도록 설정되어 있어야 하며, 아니면 연결이 실패합니다 |

**받기**를 켜려면 **네트워크** 페이지 **PROXY protocol** 카드의 **신뢰할 PROXY protocol 출처**에 주소가
하나 이상 있어야 합니다([HTTP/HTTPS PROXY protocol 포트](proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol)와
같은 목록이며, 어떤 주소를 넣을지는 그곳을 참고하세요). 목록이 비어 있으면 스트림 양식에 경고와 함께
그 카드로 가는 링크가 표시됩니다. 카드의 **PROXY protocol 받기** 스위치는 필요 없습니다. 그 스위치는
HTTP/HTTPS 포트만 추가합니다. PROXY protocol을 받는 스트림이
있는 동안에는 신뢰 목록을 비울 수 없습니다. 다른 주소에서 온 연결도 헤더를 보내야 하지만 자기 주소를
그대로 씁니다. PROXY protocol을 받는 포트는 헤더 없는 연결을 거부하므로, 직접 접속하는 클라이언트용으로는
스트림(포트)을 따로 두세요.

**받기**만 켜면 헤더를 떼고 연결을 넘기므로 서비스에는 여전히 Corvus의 주소가 보입니다. 방문자 주소를
서비스까지 전달하려면 PROXY protocol을 이해하는 서비스에 대해 **보내기**도 켜세요. Postfix
(`postscreen_upstream_proxy_protocol = haproxy` 또는 `smtpd_upstream_proxy_protocol = haproxy`),
Dovecot(리스너에 `haproxy = yes`와 `haproxy_trusted_networks`), HAProxy(`accept-proxy`),
nginx(`listen … proxy_protocol`) 등이 지원합니다. 그쪽에서는 Corvus의 주소만 신뢰하세요.

스트림에 TLS 인증서가 있으면 헤더는 TLS 핸드셰이크 앞에 오고(터널이 보내는 방식), 서비스에는 복호화된
데이터보다 먼저 보내집니다.

=== "FRP"

    Corvus 옆의 `frpc.toml`(frp 0.52 이상). 메일 서버로 전달하는 2525번 포트 스트림에 **받기**와
    **보내기**를 켠 경우입니다.

    ```toml
    [[proxies]]
    name = "corvus-smtp"
    type = "tcp"
    localIP = "127.0.0.1"      # Corvus 호스트(또는 Corvus 컨테이너 이름)
    localPort = 2525           # 스트림의 수신 포트
    remotePort = 25
    transport.proxyProtocolVersion = "v2"
    ```

=== "HAProxy"

    ```
    frontend smtp_in
        mode tcp
        bind :25
        default_backend corvus_smtp

    backend corvus_smtp
        mode tcp
        server corvus 192.168.1.10:2525 send-proxy-v2
    ```

HTTP/HTTPS 포트와 마찬가지로, 터널이 같은 호스트에 있으면 스트림 포트를 `127.0.0.1`에만 공개하고,
아니면 방화벽으로 터널 주소만 허용하세요.

## IP 차단 { #ip-bans }

스트림은 주소가 [차단된](../security/bans.md) 클라이언트를 거부합니다. 수동 차단, 자동 차단, 불량 행위
차단 모두 프록시 호스트와 같은 목록을 씁니다. IPv6 `/64` 차단은 네트워크 전체를, IPv6 주소 하나의
차단은 그 주소만 막고, IPv4-mapped IPv6 주소(`::ffff:192.0.2.7`)로 들어온 IPv4 클라이언트는 IPv4로
비교합니다. PROXY protocol을 보내는 터널 뒤에서는 헤더의 주소(신뢰할 출처에서 온 경우)를 검사합니다.

거부된 클라이언트는 데이터를 하나도 받지 못하고, 서비스는 그 연결을 보지 못합니다.

| 스트림 | 차단된 클라이언트가 보는 것 |
|---|---|
| **TCP**(평문, 서비스로 그대로 넘기는 TLS 포함) | 연결은 수락되지만 Corvus가 한 바이트도 읽거나 전달하기 전에 바로 닫힙니다. 서버가 먼저 말하는 프로토콜(SMTP, SSH)도 다른 사용자에게는 영향이 없습니다 |
| **인증서가 있는 TCP**(Corvus가 TLS 종료) | 인증서를 보내기 전에 TLS 핸드셰이크가 경고(alert)와 함께 실패합니다 |
| **UDP** | 데이터그램이 응답 없이 버려집니다(데이터그램마다 검사하고 거부로 집계) |

변경이 적용되기까지 걸리는 시간:

- 수동 차단과 해제: 보통 2초 안, 길어도 6초(변경은 최대 5초에 한 번 기록되고, 게이트웨이 워커가 매초 새
  목록을 확인합니다).
- 자동 차단: 프록시 호스트에서 차단하는 바로 그 검사와 함께, 최대 1초 더.
- **불량 행위 즉시 차단**: 프록시 호스트에서는 다음 요청부터, 스트림에서는 Corvus가 기록한 뒤 약 16초 안.
- 만료된 차단: 약 16초 안.

!!! warning "열려 있는 연결은 끊기지 않습니다"
    차단은 새 연결만 거부합니다. 차단 전에 열린 TCP 연결(예: SSH나 데이터베이스 세션)은 어느 한쪽이
    닫거나 1시간 동안 트래픽이 없을 때까지 계속 동작합니다. 이미 데이터를 보내고 있던 UDP 클라이언트는
    60초 안에 한 번이라도 보내는 한 세션이 유지됩니다. 그런 클라이언트를 바로 끊으려면 방화벽에서 주소를
    막거나 Corvus를 다시 시작하세요(`docker compose restart`, 다른 클라이언트의 연결도 모두 닫힘). 설정을
    바꿔도 열린 연결은 닫히지 않습니다.

한 스트림에서 차단된 클라이언트도 통과시키려면(모니터링 포트, 스스로 차단하는 서비스) 그 스트림
입력 화면에서 **IP 차단 적용**을 끄세요. 목록에는 그런 스트림에 **차단 꺼짐**이, 나머지 스트림에는
Corvus 시작 이후 거부한 연결 수(UDP는 데이터그램 수)가 표시됩니다. 스트림에는 요청 로그가 없습니다. 거부는 스트림별로
집계되고(Prometheus 지표 `corvus_stream_ban_rejects_total`), 게이트웨이 로그에는 워커마다 1분에 한 번만
남습니다. 게이트웨이가 차단 목록(`/data/run/bans` 아래 파일)을 쓸 수 없으면(없거나 손상됨) 스트림은
모든 클라이언트를 통과시키고, Corvus가 그 파일을 기록하지 못하면(디스크 부족, 권한 오류) 스트림은 이전
목록을 계속 쓰므로 새 차단이 적용되지 않습니다. 두 경우 모두 지표 `corvus_stream_bans_snapshot_ok`가 0이
되고 **스트림 IP 차단 미적용** 알림이 발생합니다. 거부 수는 corvus-control이 시작될 때부터 세며, 게이트웨이가
계속 실행되는 동안 corvus-control만 다시 시작되면 게이트웨이 시작 이후의 거부도 포함됩니다.

!!! warning "Docker userland proxy"
    Docker의 userland proxy가 공개 포트를 전달하는 환경(예: Docker Desktop, rootless Docker,
    ip6tables 없는 IPv6)에서는 스트림의 모든 클라이언트가 Docker 브리지 게이트웨이 주소(`172.17.0.1` 등)로
    보입니다. 그 주소가 차단되면(예: 프록시 호스트의 클라이언트 하나 때문에 자동 차단) 모든 스트림의 모든
    클라이언트가 거부됩니다. 브리지 게이트웨이를 **예외 네트워크**에 넣거나 `network_mode: host`로
    실행하세요. [TCP 터널 뒤](proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol)도 참고하세요.

보안 규칙, IP 목록, 국가, 요청 제한은 여전히 프록시 호스트에만 적용됩니다.

## 제한 사항

- Corvus가 직접 쓰는 포트(80, 443, 9443, 내부 포트, 그리고 켜져 있을 때의 [PROXY protocol
  포트](proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol))는 사용할 수 없고, 스트림을 Corvus 자신의 관리
  콘솔이나 내부 포트로 전달할 수도 없습니다.
- 사용 중인 두 스트림이 같은 포트와 프로토콜을 함께 쓸 수 없습니다.
- 트래픽이 없는 연결은 TCP는 1시간, UDP는 60초 뒤에 닫힙니다.
- 스트림에는 요청 로그가 없고, 보안 규칙, IP 목록, 국가, 요청 제한은 적용되지 않습니다.
  [IP 차단](#ip-bans)은 적용됩니다. 더 제한하려면 방화벽을 쓰세요.

스트림도 [NPM에서 가져옵니다](../getting-started/migrate-npm.md).
