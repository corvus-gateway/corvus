---
description: "Corvus 뒤에 Vaultwarden 두기: 프록시 호스트, DOMAIN과 IP_HEADER, 관리자 페이지 보안 규칙, 속도 제한. 브라우저 확장 프로그램과 모바일/데스크톱 앱이 막히지 않게 하는 방법."
keywords: [Vaultwarden, Bitwarden, 리버스 프록시, 관리자 페이지, 보안 규칙, 속도 제한, WebSocket, X-Real-IP]
---

# Corvus 뒤의 Vaultwarden

Vaultwarden은 가벼운 Bitwarden 호환 서버로, 셀프 호스팅 비밀번호 관리자로 많이 쓰입니다.
이 페이지에서는 Vaultwarden용 프록시 호스트 하나를 처음부터 끝까지 설정하고, Corvus의
보안 규칙과 속도 제한으로 `/admin`을 비공개로 유지하고 비밀번호 추측을 늦추는 방법을
설명합니다. 브라우저 확장 프로그램과 모바일/데스크톱 앱은 브라우저 챌린지를 통과할 수
없으므로, 마지막 절에서 호스트 전체에 켜지 말아야 할 기능을 다룹니다.

## 1. 프록시 호스트 추가

Vaultwarden 도메인용 프록시 호스트를 만듭니다.

| 항목 | 값 |
|---|---|
| 스킴 | `http` |
| 호스트 / IP | Vaultwarden 컨테이너 이름(예: `vaultwarden`), 다른 머신에서 실행 중이면 LAN IP |
| 포트 | 공식 컨테이너는 `80`(공개 포트가 아닌 컨테이너 내부 포트), Docker 없이 설치했다면 `8000` |

컨테이너를 쓰는 경우 Corvus와 Vaultwarden이 같은 Docker 네트워크를 공유해야 합니다.
[Corvus를 다른 컨테이너와 연결하기](../getting-started/first-host.md#before-you-start)처럼
`corvus` 서비스에 그 네트워크를 추가하세요. 컨테이너 이름과 컨테이너 **내부** 포트를
쓰고, 공개(published) 포트는 쓰지 마세요.

Let's Encrypt 인증서를 받고 **HTTPS로 강제 이동**을 켜세요. 비밀번호 관리자는 평문 HTTP로
다니면 안 됩니다. 호스트에 인증서가 없다면 [인증서](../proxy/certificates.md)를 참고하세요.

## 2. DOMAIN 설정과 IP_HEADER 확인

Vaultwarden 환경 변수 `DOMAIN`에 전체 공개 URL을 설정하세요.

```env
DOMAIN=https://vault.example.com
```

Vaultwarden은 이를 초대와 링크에 사용합니다. Corvus는 `X-Real-IP`를 확인된 방문자
주소로 설정하는데, 이것은 Vaultwarden의 기본 `IP_HEADER`와 같으므로 Vaultwarden은
Corvus 컨테이너가 아닌 실제 방문자를 기록합니다.
[서비스가 받는 헤더](../proxy/proxy-hosts.md#what-your-service-receives)을 참고하세요.
Vaultwarden에서 `IP_HEADER`를 바꿨다면 `X-Real-IP`로 되돌리세요.

**WebSocket 지원**은 새 호스트에 켜져 있으므로 실시간 동기화(`/notifications/hub`)에
추가 사용자 지정 위치가 필요 없습니다. **업스트림 타임아웃**을 설정하지 않으면 유휴 연결은 1시간 동안
유지됩니다. Nginx Proxy Manager에서 가져온 호스트는 NPM 설정을 유지하므로 확인하세요.
[전달 대상](../proxy/proxy-hosts.md#forward-target)을 참고하세요.

## 3. 보안 규칙으로 /admin 비공개 유지

관리 페이지는 Vaultwarden에 `ADMIN_TOKEN`을 설정했을 때만 열립니다. 필요 없다면
`ADMIN_TOKEN`을 설정하지 마세요. 쓴다면 Vaultwarden의 프록시 예시처럼 `/admin`을
프록시에서 제한하는 편이 좋습니다. Corvus에서는 이 호스트에 (**보안 → 보안 규칙**에서)
보안 규칙을 추가하세요.

| 항목 | 값 |
|---|---|
| 조건 — 그룹 1, 조건 1 | **경로** **다음으로 시작** `/admin` |
| 조건 — 그룹 1, 조건 2 | **IP 주소** **다음 중 하나가 아님** 집 또는 VPN 대역(예: `192.168.0.0/16`, `10.0.0.0/8`, [IP 목록](../security/ip-lists.md)) |
| 동작 | **차단** |
| 적용 범위 | **선택한 호스트** → 이 Vaultwarden 호스트 |

한 그룹의 모든 조건은 **and**로 모두 일치해야 하므로, 이 규칙은 신뢰하는 대역
밖에서만 `/admin`을 차단합니다. **차단** 규칙은 **허용** 규칙 **위**에 두세요.
규칙은 위에서 아래로 검사하고 처음 일치하는 차단 또는 허용에서 평가가 멈추므로,
앞에 허용 규칙이 있으면 요청을 통과시키고 뒤 규칙을 건너뜁니다.
[보안 규칙](../security/rules.md#common-recipes)의 "집 네트워크나 VPN에서만 허용" 예를
참고하세요.

Docker 브리지 게이트웨이(예: `172.17.0.1`, `172.18.0.1`)를 조심하세요. 허용한 대역에
이 주소가 들어가면 Docker userland 프록시를 거쳐 들어오는 누구나 `/admin`에 접근할 수
있습니다. 대역을 허용하기 전에
[Docker 게이트웨이 경고](../proxy/proxy-hosts.md#behind-a-tcp-tunnel-or-load-balancer-proxy-protocol)를
확인하세요.

먼저 차단 대상을 확인하고 싶다면 **차단** 대신 **로그**로 시작하세요. 로그는
일치를 기록한 뒤 계속 진행합니다. [트래픽 관제](../operations/traffic.md)에서
Corvus가 실제로 보는 주소를 확인하세요. NAT 루프백, IPv6 또는 Docker의 userland
프록시 때문에 예상과 다른 주소가 보일 수 있습니다.

## 4. 비밀번호 추측 속도 늦추기

**트래픽 → Rate Limit 정책**에서 정책을 만든 뒤 프록시 호스트 양식의 **보호 → Rate Limit 정책**에서 이 호스트에 연결하세요. 새 정책은
**관찰 모드**로 시작하세요. 아무것도 차단하지 않고 차단 대상만 트래픽 관제에
기록됩니다. 며칠 지켜본 뒤 적용을 켜세요. [속도 제한과 차단](../security/bans.md)을
참고하세요.

호스트 전체에 **챌린지**, **공격 대응 모드**, **비밀번호 보호** 또는 Corvus **로그인
페이지**를 두지 마세요. 브라우저 확장 프로그램, 데스크톱 앱, 모바일 앱은 브라우저
챌린지를 풀거나 로그인 페이지에 로그인할 수 없어 접근이 막힙니다.
[챌린지와 공격 대응 모드](../security/challenge.md) 및
[로그인 페이지](../security/login-page.md)를 참고하세요.
자신만 접근하게 하려면 3절의 IP 기반 규칙을 쓰세요.

Vaultwarden 첨부 파일과 Send는 Corvus의 기본 100MB 업로드 제한을 넘을 수 있습니다.
사용한다면 호스트의 **최대 업로드 크기**를 약 525MB로 설정하세요.

## 5. 동작 확인

- 외부 네트워크에서 브라우저로 볼트를 열고 로그인하세요. 수동 새로고침 없이
  실시간 업데이트가 동작해야 합니다(WebSocket).
- 브라우저 확장 프로그램과 모바일 앱으로 로그인하세요. 챌린지나 Corvus 로그인
  페이지가 뜨지 않아야 합니다.
- 신뢰하는 대역 밖에서 `/admin`을 열면 차단되고, 안에서 열리면 정상 표시됩니다. 외부 사례를 확인하려면 모바일 데이터로 다시 시도하세요.
- Vaultwarden 로그에서 로그인 기록이 Corvus 컨테이너 주소가 아닌 실제 공개 IP로
  표시되는지 확인하세요.
