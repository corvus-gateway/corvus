---
description: "Nextcloud를 Corvus 뒤에 두는 방법: 공유 Docker 네트워크, trusted_proxies, overwriteprotocol, 업로드 크기와 타임아웃 설정, HSTS, 동기화 클라이언트를 위한 보호 제외 설정."
keywords: [Nextcloud, 리버스 프록시, trusted_proxies, overwriteprotocol, overwrite.cli.url, 업로드, 413, HSTS, WebDAV, CalDAV, CardDAV]
---

# Corvus 뒤의 Nextcloud

Nextcloud는 [자주 묻는 질문](../faq.md)의 "누구에게 맞는 도구인가요?"에서 가장 먼저
언급되는 앱입니다. 이 페이지에서는 Corvus 뒤에 Nextcloud용 프록시 호스트 하나를
설정하는 과정을 안내합니다. 보통 막히는 부분은 `http://` 리디렉션, 신뢰하지 않는
프록시나 도메인 경고, 대용량 업로드 시 `413` 오류, Nextcloud 로그에 방문자 대신
Corvus 컨테이너 주소가 기록되는 문제입니다. 아래에서 하나씩 다룹니다.

## 1. 프록시 호스트 추가하기 { #add-the-proxy-host }

Nextcloud용 서브도메인(예: `cloud.example.com`)을 정하고 프록시 호스트를 만듭니다.

| 항목 | 값 |
|---|---|
| 프로토콜 | `http` |
| 호스트 / IP | Nextcloud 컨테이너 이름(예: `nextcloud`), 다른 머신이면 LAN IP |
| 포트 | `80` |

Corvus와 Nextcloud는 같은 Docker 네트워크를 공유해야 합니다.
[Corvus를 다른 컨테이너와 연결하기](../getting-started/first-host.md#before-you-start)처럼
`corvus` 서비스에 해당 네트워크를 추가하세요. 공개 포트가 아니라 Nextcloud 컨테이너가
내부에서 수신하는 컨테이너 이름과 `80` 포트를 사용하세요. 다른 구성은
[전달 대상 예시](../proxy/proxy-hosts.md#forward-targets)를 참고하세요.

Let's Encrypt 인증서를 발급하고 **HTTPS로 강제 이동**을 켜세요. Nextcloud에는 개인
파일, 연락처, 일정이 담깁니다. 아직 인증서가 없다면
[인증서](../proxy/certificates.md)를 참고하세요.

## 2. Corvus를 신뢰하도록 Nextcloud 설정하기 { #configure-nextcloud }

Corvus는 HTTPS를 종료하고 평문 HTTP로 Nextcloud에 연결하므로, Nextcloud에는 요청이
Corvus 컨테이너 주소(또는 게이트웨이 서버의 LAN 주소)에서 온 것처럼 보입니다.
Corvus는 전달 전에 `X-Forwarded-For`를 검증된 단일 방문자 IP로 바꾸고 `X-Real-IP`와
`X-Forwarded-Proto`를 설정합니다. 자세한 내용은
[서비스가 받는 헤더](../proxy/proxy-hosts.md#what-your-service-receives)를 참고하세요.

Nextcloud가 이 헤더를 신뢰하고 공개 도메인을 허용하며 `https://` URL을 만들도록 다음 네
가지를 설정하세요.

- `trusted_proxies`: 공유 Docker 네트워크의 서브넷(예: `172.18.0.0/16`) 또는 그
  네트워크의 Corvus 컨테이너 주소입니다. 두 값 모두 `docker network inspect <네트워크>`로
  확인할 수 있습니다. 컨테이너 주소나 서브넷 대신 Docker 게이트웨이 IP를 넣지 마세요.
- `overwriteprotocol`: `https`. Nextcloud가 `http://` 링크와 리디렉션을 만들지 않게
  합니다.
- `overwrite.cli.url`: `https://cloud.example.com`. 백그라운드 작업과 `occ` 명령이
  사용합니다.
- `trusted_domains`: 공개 호스트 이름인 `cloud.example.com`을 추가합니다.

### `config/config.php`에서 설정

```php
$CONFIG = array (
  // ... 기존 설정 ...
  'trusted_domains' => array (
    0 => 'localhost',
    1 => 'cloud.example.com',
  ),
  'trusted_proxies' => array (
    0 => '172.18.0.0/16',
  ),
  'overwriteprotocol' => 'https',
  'overwrite.cli.url' => 'https://cloud.example.com',
);
```

### 공식 `nextcloud` Docker 이미지 환경 변수

공식 이미지는 다음 환경 변수를 읽습니다(목록은 공백으로 구분).

```yaml
services:
  nextcloud:
    image: nextcloud:apache
    environment:
      - NEXTCLOUD_TRUSTED_DOMAINS=cloud.example.com
      - TRUSTED_PROXIES=172.18.0.0/16
      - OVERWRITEPROTOCOL=https
      - OVERWRITECLIURL=https://cloud.example.com
```

`TRUSTED_PROXIES`, `OVERWRITEPROTOCOL`, `OVERWRITECLIURL`을 바꾼 뒤에는 단순
재시작이 아니라 컨테이너를 다시 만드세요(예: `docker compose up -d`).
`NEXTCLOUD_TRUSTED_DOMAINS`는 Nextcloud를 처음 설치할 때(자동 초기 설치)에만
적용되므로, 이미 설치된 인스턴스에서는 환경 변수를 바꿔도 반영되지 않습니다.
대신 `config/config.php`를 수정하거나 컨테이너 안에서 `www-data` 사용자로 `occ`를
실행하세요. 기존 항목을 덮어쓰지 않도록 먼저 현재 목록을 확인한 뒤 다음 빈
인덱스에 도메인을 추가하세요.

```sh
docker compose exec --user www-data nextcloud php occ config:system:get trusted_domains
docker compose exec --user www-data nextcloud php occ config:system:set trusted_domains <다음-빈-인덱스> --value=cloud.example.com
```

모든 프록시 옵션은 Nextcloud의
[리버스 프록시 설정 문서](https://docs.nextcloud.com/server/latest/admin_manual/configuration_server/reverse_proxy_configuration.html)와
[공식 Nextcloud Docker 이미지 문서](https://github.com/nextcloud/docker#using-the-image-behind-a-reverse-proxy-and-specifying-the-server-host-and-protocol)를
참고하세요.

## 3. 업로드 크기, 본문 검사, 시간 초과 { #uploads-and-timeouts }

- **최대 업로드 크기:** Corvus의 전역 기본값은 `100 MB`(`client_max_body_size 100m`)이며,
  이를 넘는 업로드는 `413`으로 실패합니다. 프록시 호스트에서 **최대 업로드 크기**를
  올리거나 제한 없음을 원하면 `0`으로 설정하세요.
- **요청 본문 검사:** 새 호스트는 **기록만** 모드로 시작하므로 **검사 크기 한도(KiB)**
  (기본값 `1024`)보다 큰 본문은 검사 없이 통과합니다. **요청 본문 검사**를 **차단**으로
  바꾸면 새 호스트의 **검사 한도를 넘는 본문** 기본값이 **거부**(`413`)가 되므로, 바꾸기
  전에 **큰 본문을 통과시킬 경로**에 `/remote.php`를 추가하세요. 자세한 내용은
  [검사 한도를 넘는 본문](../proxy/proxy-hosts.md#bodies-above-the-inspection-limit)을
  참고하세요.
- **업스트림 타임아웃:** **WebSocket 지원**이 켜져 있고(새 호스트 기본값) **업스트림
  타임아웃**이 비어 있으면 Corvus는 이미 1시간(`3600`초)을 기다립니다. **WebSocket
  지원**이 꺼진 호스트는 nginx 기본값인 60초로 돌아갑니다. Nginx Proxy Manager에서
  가져온 호스트는 NPM의 WebSocket 설정을 그대로 유지하므로 꺼져 있을 수 있습니다. 큰
  업로드를 위해 **WebSocket 지원**을 켜거나 **업스트림 타임아웃**을 직접 설정하세요.
  [전달 대상](../proxy/proxy-hosts.md#forward-target)과
  [고급](../proxy/proxy-hosts.md#advanced)을 참고하세요.

## 4. HSTS와 보안 개요 경고 { #hsts-and-security-warnings }

인증서를 연결하고 **HTTPS로 강제 이동**을 켜면 Corvus는 다음 헤더를 보냅니다.

```text
Strict-Transport-Security: max-age=31536000
```

`31536000`초(1년)는 Nextcloud가 요구하는 `15552000`초(6개월)보다 길기 때문에, 별도의
헤더를 추가하지 않아도 HSTS 검사를 통과합니다.

Nextcloud 관리 개요에 `/.well-known/carddav`, `/.well-known/caldav` 등 다른 경고가
남아 있다면 Nextcloud의
[보안 및 설정 경고 문서](https://docs.nextcloud.com/server/latest/admin_manual/configuration_server/security_setup_warnings.html)를
따르세요.

## 5. 동기화 클라이언트를 위한 보호 설정 { #protection-notes }

데스크톱 동기화 클라이언트와 CalDAV/CardDAV 앱은 만료된 토큰을 재시도하거나 없는 파일을
확인하면서 짧은 시간에 `401`과 `404` 응답을 많이 받을 수 있습니다.

- **스캐너 판정:** **스캐너 의심 IP도 차단**을 켜 두었거나 스캐너 의심 알림을 받는다면
  **스캐너 판정에서 뺄 호스트·경로**에 `cloud.example.com` 또는
  `cloud.example.com/remote.php/` 같은 경로를 추가하세요.
  [스캐너 판정에서 호스트나 경로 빼기](../security/bans.md#leave-hosts-or-paths-out-of-scanner-detection)를
  참고하세요. **나쁜 행동 즉시 차단**도 켜져 있다면 **나쁜 행동 판정에서 뺄 호스트·경로**에도
  같은 항목을 추가하세요.
  [나쁜 행동 판정에서 호스트나 경로 빼기](../security/bans.md#leave-hosts-or-paths-out-of-bad-behaviour)를
  참고하세요.
- **챌린지와 로그인 화면:** 호스트 전체에 **공격 대응 모드**, **접속 대기열**,
  **비밀번호 보호**, Corvus **로그인 페이지**를 두지 마세요. 데스크톱·모바일 동기화
  클라이언트는 브라우저 챌린지나 Corvus 로그인 페이지를 통과할 수 없습니다.
  [챌린지와 공격 대응 모드](../security/challenge.md)와
  [로그인 없이 열 경로](../security/login-page.md#paths-without-sign-in)를 참고하세요.
  집 네트워크, VPN, 국가 단위로만 접근을 제한하려면 보안 규칙을 쓰세요.
  [자주 쓰는 예](../security/rules.md#common-recipes)를 참고하세요.

## 6. 제대로 됐는지 확인하기 { #check-that-it-worked }

- `https://cloud.example.com`을 열어 로그인하세요. 신뢰할 수 없는 도메인 경고 없이
  링크와 리디렉션이 `https://`로 유지되어야 합니다.
- Nextcloud 관리 개요에서 리버스 프록시와 HSTS 경고가 사라졌는지 확인하세요.
- **최대 업로드 크기**를 올렸다면 100 MB보다 큰 파일을 올려 `413` 없이 끝나는지
  확인하세요.
- 데스크톱이나 모바일 클라이언트를 연결해 챌린지나 차단 없이 동기화되는지 확인하세요.
- Nextcloud 로그와 Corvus **트래픽 관제**에서 Corvus 컨테이너 주소가 아닌 실제 공인
  IP가 보이는지 확인하세요. 다만 `nextcloud:apache` 이미지는 이미 모든 사설 주소에서
  온 `X-Real-IP`를 받아들이므로, 이 확인만으로는 잘못된 `TRUSTED_PROXIES` 값을 잡아낼
  수 없습니다. `config/config.php`나 환경 변수에서 `TRUSTED_PROXIES` 값을 직접
  확인하세요.
