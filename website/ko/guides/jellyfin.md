---
description: "Corvus 뒤에 Jellyfin을 두고 Known proxies와 WebSocket을 설정해 TV와 모바일 앱에서도 접속하는 방법입니다."
keywords: [Jellyfin, 리버스 프록시, Known proxies, WebSocket, 스트리밍]
---

# Corvus 뒤의 Jellyfin

`jellyfin.example.com`처럼 Jellyfin 전용 도메인을 쓰세요. `example.com/jellyfin`
같은 하위 경로를 쓸 때 필요한 기본 URL 설정과 클라이언트 호환성 문제를 피할 수 있습니다.

## 1. 프록시 호스트 추가 { #add-the-proxy-host }

`jellyfin.example.com`의 프록시 호스트를 만듭니다. **전달 대상**에서 `http`를
고르고 **호스트 / IP**에 Jellyfin 컨테이너 이름(예: `jellyfin`)을, 포트에
`8096`을 입력합니다. 두 컨테이너를
[같은 Docker 네트워크](../getting-started/first-host.md#before-you-start)에 연결하세요.
Jellyfin이 다른 장비에서 실행된다면 그 장비의 LAN IP를 입력하고 Corvus 서버만
8096 포트에 접속할 수 있게 제한합니다.

도메인의 [Let's Encrypt 인증서](../proxy/certificates.md)를 발급해 호스트에서
선택하고 **HTTPS로 강제 이동**을 켭니다.

아래 Known proxies 설정은 Jellyfin 10.11.11에서 확인했습니다.

## 2. Jellyfin의 Known proxies 설정 { #set-known-proxies }

Jellyfin에서 **Dashboard → Networking → Known proxies**를 엽니다. Jellyfin에
직접 연결하는 쪽의 주소를 입력하세요.

| 구성 | 입력할 주소 |
| --- | --- |
| 공유 Docker 네트워크 | 그 네트워크에서 Corvus 컨테이너가 쓰는 IP. 컨테이너를 다시 만들어도 설정이 깨지지 않도록 고정 주소를 사용합니다. |
| Jellyfin이 다른 장비에 있음 | Corvus 서버의 LAN IP. 경로에서 출발지 NAT를 사용한다면 Jellyfin이 실제로 보는 출발지 IP를 입력합니다. |

CIDR 대역도 입력할 수 있습니다. Corvus만 신뢰할 수 있는 전달 헤더를 보낼 수 있도록
가능하면 IP 하나를 지정하세요. 저장한 뒤 Jellyfin을 재시작해 설정을 적용합니다.
[Jellyfin 리버스 프록시 안내](https://jellyfin.org/docs/general/post-install/networking/reverse-proxy/)도 참고하세요.

Corvus는 요청을 보내기 전에 [전달 헤더를 설정합니다](../proxy/proxy-hosts.md#what-your-service-receives).
프록시 주소가 등록된 값과 일치하지 않으면 Jellyfin은 이 헤더를 무시하고 Corvus의
주소를 봅니다. 그 주소를 내부 네트워크로 판단하면 외부 클라이언트에 원격 접속
설정과 원격 비트레이트 제한이 적용되지 않을 수 있습니다.

## 3. WebSocket 지원 유지 { #websocket }

Jellyfin 웹 클라이언트는 실시간 업데이트, 원격 제어, SyncPlay에 WebSocket을
사용합니다. 새 호스트에는 **WebSocket 지원**이 켜져 있습니다. 업스트림 타임아웃을
따로 설정하지 않으면 유휴 연결은 1시간 동안 유지됩니다. Nginx Proxy Manager에서
가져온 호스트는 기존 WebSocket 설정을 유지하므로 해당 호스트에서 확인하세요.

## 4. TV와 휴대폰 앱에서 Jellyfin에 로그인하기 { #native-clients }

이 호스트에서는 **공격 대응 모드**, **로그인 페이지**, **비밀번호 보호**,
**접속 대기열**을 끈 상태로 둡니다. TV, 모바일, 데스크톱 앱은 Jellyfin의 API와
로그인 화면을 사용합니다. Corvus의 브라우저 챌린지나 로그인 절차를 완료할 수
없으며, Corvus의 HTTP Basic 인증도 Jellyfin 접속을 막을 수 있습니다.

접속을 제한하려면 [보안 규칙](../security/rules.md#common-recipes)의
**집 네트워크나 VPN에서만 허용** 같은 예를 참고하세요. 접속 지역을 제한하려면 국가 조건을
사용할 수도 있습니다. 계정 로그인은 Jellyfin에서 처리합니다.

## 5. 라이브러리의 차단과 속도 제한 확인 { #bans-and-rate-limits }

포스터가 많은 라이브러리 페이지를 열고 **트래픽 관제**에서 `4xx` 응답을 확인합니다.
이미지가 없으면 `404`가 반환될 수 있습니다. 다음 두 선택적 차단 설정은 응답을
따로 셉니다.

- **스캐너 의심 IP도 차단**의 기본 기준은 `4xx` 응답 200건입니다. 정상적인
  라이브러리 사용이 차단된다면
  [스캐너 판정에서 뺄 호스트·경로](../security/bans.md#leave-hosts-or-paths-out-of-scanner-detection)에
  `jellyfin.example.com`을 추가합니다.
- **나쁜 행동 즉시 차단**은 기본적으로 `404`를 세며 IP·사이트별로 60초 안에
  대상 응답이 10건이면 차단합니다. 스캐너 판정 제외는 이 집계에 적용되지 않습니다.
  별도의 [나쁜 행동 판정에서 뺄 호스트·경로](../security/bans.md#leave-hosts-or-paths-out-of-bad-behaviour)를
  사용하거나, 모든 호스트에 적용할 변경이라면 **대상 상태 코드**와 기준을 조정합니다.

**Rate Limit 정책**을 연결한다면 [관찰 모드](../security/bans.md#rate-limits)로
시작하세요. 정책 입력 화면의 기본값은 초당 요청 10건, 버스트 20건입니다. 포스터
목록을 불러올 때 이 값을 넘길 수 있습니다.

## 6. 컨테이너 로그는 민감 정보로 다루기 { #query-string-privacy }

일부 Jellyfin 클라이언트는 쿼리 문자열에 API 키를 넣습니다. Corvus 요청 로그가
쿼리 문자열에서 보관하는 값은 지원하는 UTM 항목 세 가지뿐입니다. nginx 컨테이너
로그에 대한 별도 주의 사항은 [트래픽 관제 안내](../operations/traffic.md#utm)를 참고하세요.

## 7. 동작 확인 { #check-that-it-worked }

1. 휴대폰을 모바일 데이터로 전환합니다. Jellyfin 앱에서
   `https://jellyfin.example.com`에 접속해 로그인한 뒤 라이브러리를 열고 재생합니다.
2. Jellyfin 대시보드의 활성 기기 또는 로그인 기록에서 클라이언트의 공인 IP를
   확인합니다. Corvus의 **트래픽 관제**에서 같은 요청을 찾으면 주소가 같아야 합니다.
3. Corvus에는 실제 주소가 나오는데 Jellyfin에는 프록시 주소가 나온다면
   **Known proxies**의 출발지 IP를 확인하고, 수정 사항을 저장한 뒤 Jellyfin을
   재시작하세요. 두 곳 모두 앞단 프록시 주소를 표시한다면
   [Corvus의 클라이언트 IP 설정](../proxy/proxy-hosts.md#client-ip)을 확인합니다.
