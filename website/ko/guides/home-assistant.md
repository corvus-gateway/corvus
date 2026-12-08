---
description: "Home Assistant를 Corvus 뒤에 두는 방법입니다. 컨테이너, 호스트 네트워크, 다른 기기의 Home Assistant OS에 맞는 전달 대상과, 400: Bad Request 오류를 없애는 http: 블록의 trusted_proxies 설정을 설명합니다."
keywords: [Home Assistant, trusted_proxies, 리버스 프록시, 400 Bad Request, use_x_forwarded_for, WebSocket, 컴패니언 앱]
---

# Corvus 뒤에 Home Assistant 두기

Home Assistant는 셀프 호스팅 사용자가 리버스 프록시 뒤에 가장 자주 두는 앱 중
하나입니다. 이 페이지에서는 프록시 호스트 하나를 처음부터 끝까지 설정하는 과정을
설명합니다. 대부분은 Home Assistant의 `configuration.yaml`에 있는 `http:` 블록에서
막힙니다. 이 블록이 없으면 Home Assistant는 프록시를 거친 모든 요청에 `400: Bad Request`로
답하고, "A request from a reverse proxy was received from \<address\>, but your HTTP
integration is not set-up for reverse proxies"라는 로그를 남깁니다.

## 1. 프록시 호스트 추가하기

Home Assistant용 도메인의 프록시 호스트를 만듭니다. **전달 대상**에 넣을 값은
Home Assistant가 어떻게 돌아가는지에 따라 다릅니다.

| 구성 | 프로토콜 | 호스트 / IP | 포트 |
|---|---|---|---|
| Corvus와 Docker 네트워크를 공유하는 컨테이너 안의 Home Assistant | `http` | 컨테이너 이름(예: `homeassistant`) | `8123` |
| `network_mode: host`로 실행하는 Home Assistant | `http` | `127.0.0.1` | `8123` |
| 다른 기기의 Home Assistant OS | `http` | 그 기기의 LAN IP | `8123` |

컨테이너 구성에서는 Corvus가 Home Assistant와 Docker 네트워크를 공유해야 합니다.
`corvus` 서비스에 그 네트워크를 추가하세요. 방법은
[Corvus를 다른 컨테이너와 연결하기](../getting-started/first-host.md#before-you-start)를
참고하세요. **호스트 / IP**에는 컨테이너 이름을, 포트에는 Home Assistant가 컨테이너
**안에서** 수신하는 포트를 넣습니다(공개한 포트가 아닙니다).

호스트 네트워크 구성에서는 Corvus 컨테이너 안의 `127.0.0.1`이 Docker 호스트를
뜻합니다. 자세한 내용은
[전달 대상](../proxy/proxy-hosts.md#forward-targets)을 참고하세요. Home Assistant는
컨테이너에서 접속할 수 있는 주소(`0.0.0.0` 또는 Docker 브리지)에서 수신해야 합니다.

호스트에 인증서가 생기면 **HTTPS로 강제 이동**을 켜세요. Home Assistant 로그인
페이지가 평문 HTTP로 오가면 안 됩니다. 아직 인증서가 없다면
[인증서](../proxy/certificates.md)를 참고하세요.

## 2. Corvus를 신뢰하도록 Home Assistant에 알리기

Home Assistant의 `configuration.yaml`에 `http:` 블록을 추가합니다. 설정은 두 가지입니다.

- `use_x_forwarded_for: true`를 넣으면 Home Assistant는 접속한 주소 대신
  `X-Forwarded-For` 헤더에 담긴 방문자 주소를 읽습니다.
- `trusted_proxies:`에는 그 헤더를 보낼 수 있는 주소를 적습니다. 여기에 적은
  주소는 어떤 방문자 행세든 할 수 있으므로, Corvus만 들어가야 합니다.

`trusted_proxies`에 넣을 주소는 구성에 따라 다릅니다.

| 구성 | 신뢰할 주소 |
|---|---|
| 공유 Docker 네트워크 | Corvus 컨테이너의 주소, 또는 공유 네트워크의 서브넷 |
| 호스트 네트워크 | Docker 네트워크에서 Corvus 컨테이너의 주소, 또는 그 네트워크의 서브넷(예: `172.18.0.0/16`) |
| 다른 기기 | Corvus 서버의 LAN 주소 |

호스트 네트워크 구성에서 Corvus는 네트워크 게이트웨이(예: `172.18.0.1`)를 거쳐 Home Assistant에
접속하지만, Home Assistant에는 Corvus 컨테이너 자신의 주소(예: `172.18.0.2`)가 보입니다.
게이트웨이가 아니라 그 주소나 서브넷을 신뢰하세요. 두 값은 `docker network inspect <네트워크>`로
확인할 수 있습니다.

예를 들어 호스트 네트워크 구성에서 Corvus가 `172.18.0.0/16` 네트워크에 있다면 다음과 같이
적습니다.

```yaml
http:
  use_x_forwarded_for: true
  trusted_proxies:
    - 172.18.0.0/16
```

어떤 주소를 넣어야 할지 모르겠다면 Home Assistant의 오류 메시지에 나온 주소를
보세요. 요청이 그 주소에서 왔고, 그 주소를 추가하면 됩니다. 파일을 저장한 뒤
Home Assistant를 다시 시작해야 변경 사항이 적용됩니다.

Corvus는 `X-Forwarded-For`를 검증된 단일 방문자 IP로 바꾸고 `X-Real-IP`도 같은
주소로 설정하므로, Home Assistant는 Corvus 주소가 아니라 실제 방문자를 봅니다.
자세한 내용은
[서비스가 받는 헤더](../proxy/proxy-hosts.md#what-your-service-receives)를
참고하세요. 서비스 쪽에서는 요청이 게이트웨이 서버의 주소에서 들어오므로,
Home Assistant 포트에는 게이트웨이만 접속할 수 있어야 합니다.
[동작 방식](../getting-started/how-it-works.md#services-on-other-servers)을
참고하세요.

## 3. WebSocket은 이미 동작합니다

새 호스트에는 **WebSocket 지원**이 켜져 있으므로 프론트엔드를 위해 따로 설정할
것이 없습니다. `/api/websocket`이 동작하고, 업스트림 타임아웃을 비워 두면 유휴
연결이 1시간 동안 유지됩니다. 자세한 내용은
[전달 대상](../proxy/proxy-hosts.md#forward-targets)을 참고하세요.

## 4. 호스트 전체에 켜면 안 되는 것

Home Assistant 컴패니언 앱은 브라우저 챌린지를 통과할 수 없으므로, 이 호스트에
**공격 대응 모드**나 **접속 대기열**을 켜면 안 됩니다. 앱이 아예 들어오지 못합니다.
**로그인 페이지**도 마찬가지입니다. 단, 앱이 쓰는 경로를 **로그인 없이 열 경로**에
추가하면 사용할 수 있습니다. 자세한 내용은
[로그인 페이지](../security/login-page.md)를 참고하세요.

호스트를 집에서만 접속하게 하고 싶다면 챌린지 대신 보안 규칙을 쓰세요.
[집 네트워크나 VPN에서만 허용](../security/rules.md)은 집 네트워크
밖의 모든 접속을 차단하고,
[내 국가의 방문자만 허용](../security/rules.md)은 국가 기준으로
같은 일을 합니다. 브라우저가 아닌 클라이언트도 챌린지를 통과할 수 없습니다.
자세한 내용은
[챌린지와 공격 대응 모드](../security/challenge.md)를 참고하세요.

## 5. 제대로 됐는지 확인하기

집 밖 네트워크에서 Home Assistant에 접속해 로그인합니다. 그리고 두 곳을
확인합니다.

- Home Assistant에서 로그인 시도가 Corvus 주소가 아니라 실제 공인 IP로 보입니다.
- Corvus의 **트래픽 관제**에서 요청 로그에 같은 실제 IP가 보입니다.

여전히 `400: Bad Request`가 나온다면 오류 메시지에 있는 주소가 `trusted_proxies`에
빠진 것입니다. 그 주소를 추가하고 Home Assistant를 다시 시작하세요.
