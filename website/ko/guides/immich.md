---
description: "Corvus 뒤에 Immich 두기: 2283 포트 전달 대상, IMMICH_TRUSTED_PROXIES, 기본 100MB 업로드 제한 올리기, 휴대폰 업로드를 유지하는 요청 본문과 시간 초과 설정."
keywords: [Immich, 리버스 프록시, 업로드, 413, 100MB, 시간 초과, WebSocket, IMMICH_TRUSTED_PROXIES]
---

# Corvus 뒤의 Immich

Immich는 셀프 호스팅 사진·동영상 라이브러리이며, FAQ에서 Corvus 뒤에 두는 앱으로
언급됩니다. 이 페이지에서는 프록시 호스트 하나를 설정합니다. 보통 문제가 생기는 두
곳은 휴대폰 업로드가 `413`으로 실패하는 것과 Immich 로그에 방문자가 아닌 Corvus
컨테이너 주소가 기록되는 것인데, 아래에서 모두 다룹니다. 나머지는 다른 호스트와 같습니다.

## 1. 프록시 호스트 추가

자신의 도메인(예: `photos.example.com`)용 프록시 호스트를 만듭니다.

| 항목 | 값 |
|---|---|
| 스킴 | `http` |
| 호스트 / IP | Immich 서버 컨테이너(Immich compose 파일의 `immich_server`), 다른 머신이면 LAN IP |
| 포트 | `2283` |

Corvus와 Immich가 같은 Docker 네트워크를 공유해야 합니다.
[Corvus를 다른 컨테이너와 연결하기](../getting-started/first-host.md#before-you-start)처럼
`corvus` 서비스에 그 네트워크를 추가하세요. 컨테이너 이름과 컨테이너 내부 포트를 쓰고,
공개 포트는 쓰지 마세요. Immich는 다른 호스트 아래 경로가 아니라 자체 (서브)도메인을
쓰세요. 도메인 루트에서 제공해야 합니다.

Let's Encrypt 인증서를 받고 **HTTPS로 강제 이동**을 켜세요. 사진 라이브러리는 개인 정보가 담깁니다.
호스트에 인증서가 없다면 [인증서](../proxy/certificates.md)를 참고하세요.

## 2. Immich가 Corvus를 신뢰하게 하기

Immich는 `IMMICH_TRUSTED_PROXIES`에 나열된 프록시에서만 `X-Forwarded-For`와 다른
전달 헤더를 신뢰합니다. Corvus는 `X-Forwarded-For`를 확인된 방문자 IP 하나로
바꾸고 `X-Real-IP`도 같은 주소로 설정하므로, Immich는 Corvus 컨테이너가 아닌 실제
방문자를 봅니다. [서비스가 받는 헤더](../proxy/proxy-hosts.md#what-your-service-receives)을
참고하세요.

Corvus가 연결하는 주소를 Immich 환경 변수에 추가하세요. 주소는 설정에 따라 다릅니다.

| 설정 | `IMMICH_TRUSTED_PROXIES`에 넣을 주소 |
|---|---|
| 공유 Docker 네트워크 | 그 네트워크의 Corvus 컨테이너 주소 또는 서브넷 |
| 다른 머신의 Immich | Corvus 서버의 LAN 주소 |

`IMMICH_TRUSTED_PROXIES`는 쉼표로 구분한 IP(또는 CIDR) 목록입니다. 공유 Docker 네트워크에서 Corvus는 자체 컨테이너 주소로 연결합니다.
`docker network inspect <네트워크>`로 확인하세요. Immich에서 **관리 → 설정 → 서버 설정 → External Domain**에 같은 공개 URL
(`https://photos.example.com`)을 설정하세요. 이 값은 생성되는 공유 링크와 알림
이메일에만 적용되며 모바일 앱이 연결할 주소를 정하는 것은 아닙니다.
환경 변수를 바꾼 뒤 Immich를 재시작하세요.
Immich의 [리버스 프록시 문서](https://docs.immich.app/administration/reverse-proxy)와
[환경 변수](https://docs.immich.app/install/environment-variables)를 참고하세요.

## 3. 업로드 제한 올리기

Corvus의 기본 **최대 업로드 크기**는 100MB입니다. 휴대폰 동영상은 더 큰 경우가 많고,
그러면 업로드가 `413`으로 실패합니다. 프록시 호스트에서 **최대 업로드 크기**를 `0`
(제한 없음) 또는 몇 GB로 설정하세요. Immich의 Nginx 예제는 `50000M`을 씁니다.
업로드는 `/tmp`에 대기하지 않고 Immich로 바로 스트리밍됩니다.

**요청 본문 검사**를 끌 필요는 없습니다. 크기 제한을 넘는 본문은 그대로 통과하고
검사하지 않은 것으로 기록됩니다. 켜두세요.

Cloudflare가 Corvus 앞에 있다면 Cloudflare 자체 업로드 제한이 먼저 적용되어
큰 업로드가 Corvus에 닿기 전에 실패할 수 있습니다. Free와 Pro 요금제에서는 요청 하나에
최대 100MB까지만 받고, Cloudflare Tunnel을 거쳐도 마찬가지라서 그보다 큰 동영상은
Cloudflare에서 413으로 실패합니다. 큰 동영상은 LAN이나 VPN으로 올리거나, 이 호스트는
Cloudflare를 거치지 않게 하세요.
[Cloudflare 요금제별 한도](https://developers.cloudflare.com/fundamentals/manageable-resources/plan-limits/)와
[Cloudflare Tunnel 뒤의 Corvus](cloudflare-tunnel.md)를 참고하세요.

## 4. 시간 초과와 WebSocket

Immich의 Nginx 예제는 긴 업로드를 위해 read/send 시간 초과를 600초로 설정합니다.
**WebSocket 지원**이 켜져 있고(새 호스트 기본값) **업스트림 타임아웃**이 비어 있으면
Corvus는 이미 1시간을 기다리므로 바꿀 것이 없습니다. Nginx Proxy Manager에서 가져온
호스트는 NPM의 WebSocket 설정을 유지하므로, 꺼져 있으면 60초로 돌아갈 수 있습니다.
WebSocket을 켜세요(Immich가 실시간 업데이트에 사용합니다). 또는 **업스트림 타임아웃**을
600초 이상으로 설정하세요. 작은 값으로는 긴 업로드가 여전히 끊깁니다. [전달 대상](../proxy/proxy-hosts.md#forward-target)을 참고하세요.

## 5. 호스트 전체에 켜지 말 것

Immich 모바일 앱은 브라우저 챌린지를 통과할 수 없습니다. 이 호스트에
**공격 대응 모드**나 **접속 대기열**을 켜지 마세요. 호스트 전체에 **로그인 페이지**나
**비밀번호 보호**를 두면 앱도 막힙니다. 자신들만 접근하게 하려면
[집 네트워크나 VPN에서만 허용](../security/rules.md) 또는
[내 국가의 방문자만 허용](../security/rules.md) 같은 보안 규칙을 쓰세요.
[챌린지와 공격 대응 모드](../security/challenge.md) 및
[로그인 페이지](../security/login-page.md)를 참고하세요.

## 6. 동작 확인

- 큰 휴대폰 동영상을 업로드하세요. `413` 없이 끝나야 합니다.
- 외부 네트워크에서 라이브러리를 여세요. 수동 새로고침 없이 실시간 업데이트가
  동작해야 합니다(WebSocket).
- 모바일 앱으로 로그인하세요. 챌린지나 Corvus 로그인 페이지가 뜨지 않아야 합니다.
- Immich 로그와 Corvus **트래픽 관제**에서 방문자가 Corvus 컨테이너 주소가 아닌
  실제 공개 IP로 표시되는지 확인하세요.
