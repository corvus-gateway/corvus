---
description: "Corvus 뒤에 Uptime Kuma를 두는 방법입니다. 3001 포트 프록시 호스트, WebSocket 지원, Trust Proxy와 Primary Base URL, 대시보드 앞의 로그인 페이지, 그리고 다른 호스트로 가는 점검을 통과시키는 방법을 설명합니다."
keywords: [Uptime Kuma, 리버스 프록시, Trust Proxy, WebSocket, Socket.IO, 상태 페이지, 푸시 URL, 모니터링, 예외 네트워크, 보안 규칙]
---

# Corvus 뒤의 Uptime Kuma

Uptime Kuma는 Corvus와 두 지점에서 만납니다. 대시보드 자체는 프록시 호스트가 필요한 웹
앱이고, 여기서 운영하는 사이트를 향한 점검은 평범한 요청으로 들어오므로 그 호스트의 보호
설정이 남의 요청에 적용되듯 내 모니터에도 그대로 적용됩니다. 이 페이지는 두 방향을 모두
다루어, 대시보드는 계속 열려 있고 내 모니터는 챌린지나 차단에 걸리지 않게 합니다.

!!! note "실제로 돌려 보고 확인한 내용"
    아래의 대시보드, 방문자 주소, 두 경로는 **Uptime Kuma 2.5.13**
    (`louislam/uptime-kuma:2`,
    `sha256:d4cc60d8f4f2b103425ae4206ddbb2f2cc8f01b3280c7b9f9b4f1a5dc9eb279e`)을
    Corvus 1.10.15 뒤에 두고 2026-12-16에, 그리고 4절의 공개 호스트 경로를 2026-12-18에
    시험한 결과입니다. 게이트웨이는 컨테이너 이름으로 닿는 Docker 네트워크에 두었습니다.
    소스를 읽어 짐작한 것이 아니라 그 실행이 돌려준 값입니다.

## 1. 프록시 호스트 추가하기 { #add-the-proxy-host }

Uptime Kuma에는 `status.example.com` 같은 전용 서브도메인을 주세요. Uptime Kuma는 하위
경로를 지원하지 않습니다. [리버스 프록시 위키](https://github.com/louislam/uptime-kuma/wiki/Reverse-Proxy)에서도
하위 경로 대신 도메인이나 서브도메인을 쓰라고 안내합니다.

`uptime-kuma` 서비스를 Corvus와 공유하는 Docker 네트워크에 두고(방법은
[Corvus를 다른 컨테이너와 연결하기](../getting-started/first-host.md#before-you-start) 참고),
프록시 호스트를 만듭니다.

| 항목 | 값 |
|---|---|
| 도메인 | `status.example.com` |
| 프로토콜 | `http` |
| 호스트 / IP | Uptime Kuma 컨테이너 이름, `uptime-kuma` |
| 포트 | `3001` |

**TLS** 섹션에서 Let's Encrypt 인증서를 요청(또는 기존 인증서 선택)하고 **HTTPS로 강제 이동**을
켭니다. 아직 인증서가 없다면 [인증서](../proxy/certificates.md)를 참고하세요.

Corvus가 대시보드를 서비스하기 시작하면 Uptime Kuma 서비스에서 게시하던 `3001:3001` 포트를
지우세요. 그대로 두면 Corvus가 HTTPS로 서비스하는 주소와 별개로, 네트워크 안에 평문 HTTP
대시보드가 열려 있게 됩니다.

```yaml
services:
  uptime-kuma:
    networks:
      - proxy
#    ports:
#      - "3001:3001"   # Corvus가 서비스하면 지웁니다

networks:
  proxy:
    external: true
```

## 2. WebSocket 지원 { #websocket }

대시보드는 Socket.IO로 동작하는 단일 페이지 앱입니다. 모니터의 실시간 상태, 이벤트 로그,
응답 시간 그래프가 모두 같은 연결로 들어옵니다.

- 새 프록시 호스트에는 **WebSocket 지원**이 기본으로 켜져 있습니다.
- Nginx Proxy Manager에서 가져온 호스트는 NPM에서 WebSocket이 꺼져 있었다면 가져온 뒤에도
  꺼져 있고, 대시보드는 계속 다시 연결을 시도합니다. 호스트를 편집해 **WebSocket 지원**을
  켜세요.
- **WebSocket 지원**이 켜져 있고 **업스트림 타임아웃**을 비워 두면 Corvus는 기본 업스트림
  읽기·쓰기 타임아웃을 60초에서 **1시간**으로 늘립니다. 조용한 대시보드 연결이 1분마다
  끊기지 않습니다([전달 대상](../proxy/proxy-hosts.md#forward-target) 참고).

Socket.IO 클라이언트는 HTTP 롱 폴링으로 시작해 나중에 WebSocket으로 올라갑니다.
**WebSocket 지원**을 꺼 두면 끊기는 것은 대시보드가 아니라 이 업그레이드입니다. 시험에서
`/socket.io/?EIO=4&transport=websocket` 핸드셰이크는 설정이 켜져 있을 때 `101 Switching
Protocols`로 답했고, 꺼져 있을 때는 Corvus가 업그레이드 헤더를 빼고 넘겨 Uptime Kuma가
`{"code":3,"message":"Bad request"}`와 함께 `400`으로 답했습니다. 브라우저의 WebSocket은
오류로 닫히고 Socket.IO는 폴링으로 내려앉습니다. 대시보드는 새로고침 없이 계속 갱신되지만,
갱신 하나하나가 별도 HTTP 요청이 되고(페이지를 연 뒤 6초 동안 열한 건), 그 요청 전부가
호스트에 설정한 **Rate Limit 정책**에 잡힙니다.

요청이 도착한 호스트와 브라우저가 보낸 `Origin` 헤더가 다르면 Uptime Kuma 서버는
*"Origin (...) does not match host (...)"* 를 남기고 연결을 거부합니다. Corvus 뒤에서는 이
검사를 통과합니다. Corvus는 전달받은 주소가 아니라 브라우저가 보낸 `Host` 헤더를 포트까지
붙여 그대로 넘기기 때문입니다
([서비스가 받는 헤더](../proxy/proxy-hosts.md#what-your-service-receives) 참고).

## 3. Uptime Kuma 설정 { #uptime-kuma-settings }

프록시 뒤에서 Uptime Kuma가 제대로 동작하게 하는 설정은 두 가지입니다. 둘 다 Corvus가 아니라
Uptime Kuma에 있습니다.

- **설정 → Reverse Proxy → HTTP Headers → Trust Proxy**를 **예**로 둡니다. 켜 두면 Uptime
  Kuma는 `X-Forwarded-For`의 첫 번째 값을 방문자 주소로 읽고, 로그에 Corvus 컨테이너가 아닌
  실제 방문자가 남습니다. Corvus는 `X-Forwarded-For`를 검증된 단일 방문자 IP로 덮어쓰므로 첫
  번째 값이 곧 맞는 값입니다
  ([서비스가 받는 헤더](../proxy/proxy-hosts.md#what-your-service-receives) 참고).
  설정이 실제로 먹었는지는 주소 모양이 아니라 두 로그를 맞대어 보는 일입니다.
  [트래픽 관제](../operations/traffic.md)에서 그 요청에 대해 Corvus가 기록한 주소와,
  Uptime Kuma가 같은 요청에 남긴 주소를 비교하세요. 그렇게 재어 보면, 같은 클라이언트가
  보낸 요청 하나씩에 대해 **Trust Proxy**가 켜져 있을 때 Uptime Kuma는 `IP = 172.21.0.1`을
  남겼고 Corvus도 그 요청에 `172.21.0.1`을 기록했습니다. 꺼져 있을 때 Uptime Kuma는
  `IP = 172.21.0.3`, 즉 Corvus 컨테이너로 남겼지만 Corvus는 여전히 `172.21.0.1`을
  기록했습니다. 두 주소 모두 `172.`로 시작하므로 접두사만으로는 어느 쪽도 가릴 수 없고,
  두 값을 함께 봐야 합니다. `172.21.0.1`이 Docker 호스트 게이트웨이인 것은 그 클라이언트가
  Docker 호스트에서 돌았기 때문이며, 다른 곳에서 온 방문자는 자기 주소로 나타납니다.
- **설정 → General → Primary Base URL**을 `https://status.example.com`으로 둡니다. 그러면
  알림에 들어가는 링크와 Uptime Kuma가 페이지에 넣는 주소가 `http://localhost:3001` 대신 공개
  주소를 가리킵니다.

상태 페이지에 **Domain Names**로 별도 도메인을 붙였다면 그 도메인도 같은 프록시 호스트에
추가하세요. 같은 대시보드 컨테이너이므로 전달 대상이 다른 호스트를 하나 더 만들 필요는
없습니다.

## 4. 로그인과 대시보드 { #sign-in }

Uptime Kuma는 HTTP 요청이 아니라 WebSocket으로 로그인합니다. 그래서 로그인 실패가 HTTP
응답으로 남지 않고, Corvus가 셀 것이 없습니다. 이 대시보드에서는 로그인 실패에 대한
[자동 차단](../security/bans.md)이 동작하지 않습니다. 서브도메인을 찾아낸 사람 앞에
남는 것이 비밀번호 하나뿐이라는 뜻이므로, **설정 → Security → Two Factor Authentication**을
켜고 긴 비밀번호를 쓰세요.

호스트 앞에 Corvus **로그인 페이지**를 두면 인증이 한 겹 더 늘어납니다
([로그인 페이지](../security/login-page.md) 참고). 다만 Uptime Kuma의 두 부분은 세션 없이도
동작해야 합니다. 그쪽으로 요청을 보내는 클라이언트는 로그인할 수 없기 때문입니다.

1. 프록시 호스트를 편집해 **보호** 섹션으로 갑니다.
2. **로그인 요구**를 **로그인 페이지**로, **로그인 방식**을 **PIN·비밀번호 하나** 또는
   **로그인 사용자**로 정합니다.
3. **로그인 없이 열 경로**에 다음을 추가합니다.
   - 푸시 모니터용 `/api/push/`. 모니터에 표시되는 푸시 URL이 이 아래에 있고, 그 주소로
     보고하는 스크립트는 브라우저가 아닌 클라이언트입니다.
   - README나 대시보드에 상태 배지를 넣는다면 `/api/badge/`.
4. **저장 및 배포**를 누릅니다.

**로그인 없이 열 경로**는 최대 20개까지 넣을 수 있으니 더 추가하기 전에 확인하세요. 각 항목은
경로 앞부분을 글자 그대로 비교하므로 접두사는 `/`로 끝내세요. 적어 둔 경로에도 자동 차단,
보안 규칙, 공격 패턴 차단은 그대로 적용됩니다
([로그인 없이 열 경로](../security/login-page.md#paths-without-sign-in) 참고).

시험에서 푸시 경로는 정확히 그대로 동작했습니다. 목록에 `/api/push/`가 있으면
`/api/push/<토큰>?status=up`을 호출한 `curl`이 `200 {"ok":true}`로 답하고 모니터가 업으로
바뀌었습니다. 그 항목을 빼면 같은 호출이 `401 {"error":"login_required"}`로 답했습니다.

같은 **로그인 페이지** 뒤에서 공개 상태 페이지도 동작하지만, 그 페이지가 불러오는 경로를
전부 열어야만 합니다. `/api/push/`만 예외로 둔 상태에서는 세션이 없는 방문자에게 페이지가
죽어 있고, 모든 부분이 `401`로 답합니다.

| 요청 | 세션 없이 |
|---|---|
| `/status/<slug>` | `401` |
| `/api/status-page/<slug>` | `401` |
| `/api/status-page/heartbeat/<slug>` | `401` |
| `/api/status-page/<slug>/manifest.json` | `401` |
| `/assets/…` (대시보드가 쓰는 JS와 CSS) | `401` |
| `/icon.svg`, `/apple-touch-icon.png`, `/favicon.ico` | `401` |
| `/dashboard` | `401` |

`/api/push/` 옆에 다음 일곱 항목을 추가하고 **저장 및 배포**를 누르면, 세션 없는 브라우저에도
상태 페이지가 뜨고 `/dashboard`와 `/api/badge/`는 로그인 페이지 뒤에 남습니다.

```text
/api/push/
/status/
/api/status-page/
/assets/
/upload/
/icon.svg
/apple-touch-icon.png
/favicon.ico
```

20개 중 8개를 쓰는 셈이고, 이렇게 하면 공개하는 모든 상태 페이지에 대해 `/assets/`,
`/upload/`, `/api/status-page/`가 열립니다. 대시보드가 스스로 불러오는 정적 파일까지
포함됩니다. 페이지가 공개된 뒤에는 그중 비밀인 것이 없지만, 일부러 세워 둔 문에 넓은 구멍을
내는 일입니다.

더 단순한 방법은 공개 페이지용 프록시 호스트를 하나 더 두고 **로그인 페이지**를 켜지 않는
것입니다. 대시보드는 `status.example.com`에서 로그인 페이지 뒤에 두고,
`public-status.example.com`은 `uptime-kuma:3001`을 그대로 가리킵니다. 상태 페이지용 예외 경로가 아예 필요 없습니다. 다만 이
호스트가 대시보드를 보호하지는 않습니다. 같은 `uptime-kuma:3001`으로 넘기므로 대시보드가 쓰는
모든 경로가 공개 호스트 이름으로도 닿습니다. 로그인 페이지가 없는 그 호스트로 같은 인스턴스에
요청해 본 결과입니다.

| 공개 호스트로 보낸 요청 | 응답 |
|---|---|
| `/dashboard` | `200`, Uptime Kuma 자신의 HTML |
| `/socket.io/?EIO=4&transport=polling` | `200`, Socket.IO 세션 발급 |
| `/socket.io/?EIO=4&transport=websocket` | `101 Switching Protocols` |

같은 세 요청을 **로그인 페이지**가 붙은 호스트로 보내면 Corvus가 `401
{"error":"login_required"}`로 답합니다. 공개 호스트에서 문은 Uptime Kuma 자신의 로그인입니다.
그 Socket.IO 세션으로 틀린 비밀번호를 보내면 `{"ok":false,"msg":"authIncorrectCreds"}`,
맞는 비밀번호는 로그인에 성공했습니다. 그러니 공개 호스트는 공개된 대시보드로 취급하세요.
**Two Factor Authentication**을 켜고 긴 비밀번호를 쓰고, 호스트를 나눈 것 자체를 보호로
여기지 마세요. 호스트를 둘로 나누는 이유는 경로 여덟 개를 열지 않고 상태 페이지를 공개하려는
것이지, 대시보드를 숨기려는 것이 아닙니다.

## 5. Uptime Kuma의 점검을 다른 호스트까지 통과시키기 { #monitoring-other-hosts }

이 절은 반대 방향, 즉 Uptime Kuma가 Corvus 뒤에 있는 사이트를 호출하는 경우를 다룹니다.
Corvus 쪽에서 보면 평범한 방문자이고, 일부 보호 기능은 그런 방문자를 적대적으로 취급합니다.

- **공격 대응 모드**가 켜진 호스트나 **챌린지** 규칙에 걸리는 경로를 HTTP(s)·키워드로 점검하면
  앱 대신 챌린지 페이지가 돌아옵니다. 챌린지 페이지는 `403`으로 응답하므로 Uptime Kuma는
  HTTP(s) 점검이든 키워드 점검이든 모니터를 다운으로 표시합니다. 브라우저가 아닌 클라이언트는 챌린지를
  풀 수 없습니다([챌린지와 공격 대응 모드](../security/challenge.md) 참고).
- 없는 경로를 점검하면 `404`가, 옮겨 간 페이지를 키워드로 점검하면 `4xx`가 돌아옵니다.
  **스캐너 의심 IP도 차단**이 켜져 있으면 이런 응답이 [차단](../security/bans.md) 횟수로
  세어져, 모니터의 주소가 게이트웨이 뒤 모든 호스트에서 막힙니다.

해결은 설정 두 개를 한 번만 해 두면 됩니다.

1. [트래픽 관제](../operations/traffic.md)에서 점검이 Corvus에 어느 주소로 보이는지 확인합니다.
   Uptime Kuma가 방문자 주소라고 믿는 값을 보여 주는 Uptime Kuma 쪽 로그가 아니라, 점검 대상
   호스트로 들어온 요청에서 확인하세요.
2. [차단과 Rate Limit](../security/bans.md) 페이지의 **예외 네트워크**에 그 주소나 대역을
   추가해 자동으로 차단되지 않게 합니다.
3. [보안 규칙](../security/rules.md) 맨 위에 [모니터링 통과시키기](../security/rules.md#common-recipes)
   규칙, 즉 IP 주소 **다음 중 하나**에 그 주소를 넣고 동작을 **허용**으로 둔 규칙을 추가합니다.
   그러면 점검이 챌린지나 Rate Limit에 걸리지 않습니다. **허용** 규칙은 일치한 요청에 대해
   이후 규칙, 공격 차단, Rate Limit을 건너뜁니다.

푸시 모니터는 경우가 다릅니다. 푸시 클라이언트가 더 이상 없는 토큰을 계속 보내면 `/api/push/`가
매번 `404`를 돌려주는데, 그런 클라이언트는 여러 주소에서 오므로 주소별 예외로는 해결되지
않습니다. 대신 **스캐너 판정에서 뺄 호스트·경로**에 `status.example.com/api/push/`를 적으세요.
그러면 이 `404` 응답이 스캐너 차단 횟수에서 빠집니다. 이 목록은 스캐너 판정에서만 빼 주고
공격 차단·규칙·Rate Limit은 그대로 적용되며, 여기서는 그 편이 맞습니다
([자세한 내용](../security/bans.md#leave-hosts-or-paths-out-of-scanner-detection)).

!!! warning "Uptime Kuma가 같은 서버에 있을 때"
    Uptime Kuma가 Corvus와 같은 Docker 호스트에 있고 사이트를 공개 도메인으로 점검하면,
    Corvus는 컨테이너가 아니라 Docker 브리지 게이트웨이(`172.18.0.1` 같은 주소)를 볼 수
    있습니다. 이 주소를 허용하면 게시된 포트로 들어오는 나머지 모두를 함께 들이는 셈입니다.
    Docker의 userland 프록시 때문에 바깥에서 온 연결이 게이트웨이에서 온 것처럼 보이기
    때문입니다
    ([Docker 게이트웨이 주의](../proxy/proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol) 참고).

    더 안전한 방법은 자기 서비스를 점검할 때 공개 주소를 거치지 않는 것입니다. **TCP 포트**
    모니터로 컨테이너 이름과 내부 포트를 가리키거나, HTTP(s) 모니터로
    `http://<컨테이너>:<포트>/`를 가리키세요. 공개 쪽 보호는 그대로 두면 됩니다.

## 6. 제대로 됐는지 확인하기 { #check-that-it-worked }

로컬 네트워크 밖(예: 모바일 데이터)에서 확인합니다.

- `https://status.example.com/`에서 대시보드가 열리고, 지켜보는 동안 모니터의 응답 시간
  그래프가 새로고침 없이 갱신됩니다. **WebSocket 지원**이 켜져 있든 꺼져 있든 마찬가지이며,
  꺼져 있을 때는 브라우저 네트워크 탭에 연결 하나 대신 `socket.io` 폴링 요청이 길게 이어집니다.
- Uptime Kuma 이벤트 로그에 남은 주소가, 같은 요청에 대해
  [트래픽 관제](../operations/traffic.md)가 기록한 주소와 같습니다. 대신 Corvus 컨테이너의
  주소가 보이면(시험에서는 Corvus가 `172.21.0.1`을 기록한 요청에 `172.21.0.3`) **Trust
  Proxy**가 아직 꺼져 있습니다. `172.` 접두사로 판단하지 마세요. `172.`로 시작하는 주소는
  둘 중 어느 쪽일 수도 있습니다.
- `curl`로 푸시 URL을 호출하면 해당 모니터가 초록색으로 바뀝니다.

  ```bash
  curl "https://status.example.com/api/push/<푸시-토큰>?status=up&msg=OK"
  ```

  호스트 앞에 Corvus **로그인 페이지**가 있어도 동작합니다. `/api/push/`가 **로그인 없이 열
  경로**에 들어 있기 때문입니다.
- **공격 대응 모드**가 켜진 호스트를 점검하는 모니터가 챌린지가 아니라 실제 페이지를
  보고합니다(**허용** 규칙을 넣은 뒤).
- **트래픽 관제**에서 점검은 예외로 둔 주소로, 대시보드 요청은 실제 방문자 IP로 표시됩니다.
