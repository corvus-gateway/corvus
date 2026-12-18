---
description: "docker compose pull로 Corvus를 업그레이드합니다. 설정, 인증서, 기록은 유지되고 데이터베이스 변경은 자동으로 적용됩니다."
---

# 업그레이드

```bash
docker compose pull
docker compose up -d
```

`./data`에 있는 설정, 인증서, 기록은 그대로 유지됩니다. 데이터베이스 변경은 새 버전이 시작될 때
자동으로 적용됩니다.

실시간 화면(대시보드, 트래픽 관제, 요청 로그)도 이어서 보입니다. Corvus는 멈출 때 최근 1시간을 저장하고
시작할 때 다시 불러옵니다. 비정상 종료되었거나 1시간 넘게 멈춰 있었다면 5분 단위 통계와 이벤트만 남습니다.

!!! tip "메이저 업그레이드 전에"
    먼저 백업을 내려받으세요: *데이터 보관 → 백업 및 복원 → 백업 다운로드*
    ([백업과 복원](../operations/backup.md) 참고).

## 실행 중인 버전은 무엇인가요? { #which-version-am-i-running }

`docker compose up -d`를 실행한 뒤 두 곳에서 확인할 수 있습니다.

- **콘솔:** 넓은 화면에서 사이드바를 펼치면 아래쪽에 `v1.10.9`처럼 버전이 표시됩니다.
- **로그:** `docker compose logs corvus | grep "admin UI/API listening"`을 실행하면 `version=1.10.9`로 끝나는 줄이 나옵니다.

새 릴리스가 나오면 사이드바에 버전 번호가 붙은 **업데이트** 버튼이 나타납니다. 누르면 릴리스 노트가 열리고, 업그레이드가 자동으로 되지는 않습니다. Corvus는 하루 두 번 GitHub에 최신 릴리스를 묻고 설치 정보는 보내지 않습니다. 이 확인을 끄려면 `CORVUS_UPDATE_CHECK=false`를 설정하세요([환경 변수](../reference/configuration.md) 참고).

업그레이드 후에는 두 곳 모두 방금 받은 버전을 보여야 합니다. `latest`를 쓰고 있다면 가장 최신 릴리스입니다.

## 버전 고정 { #pin-a-version }

`latest`는 항상 최신 릴리스를 가리킵니다. 업그레이드 시점을 직접 정하려면 버전 태그를
사용하세요.

```yaml
    image: 'ghcr.io/corvus-gateway/gateway:1.10.16'
```

릴리스 노트: [GitHub releases](https://github.com/corvus-gateway/corvus/releases).

## 이전 버전으로 되돌리기 { #go-back-to-the-previous-version }

데이터베이스 마이그레이션은 앞으로만 진행됩니다. 새 버전이 시작될 때 적용한 데이터베이스 변경은 되돌리지 않으므로, 이미 새 버전이 변경한 데이터베이스에 이전 이미지를 그대로 연결하면 안 됩니다. 업그레이드 전에 내려받은 백업을 사용해 되돌리세요:

1. Corvus를 중지합니다: `docker compose down`
2. 현재 `./data` 디렉터리를 삭제하지 말고 옆으로 옮깁니다: `mv data data-after-upgrade`
3. [백업과 복원](../operations/backup.md#restore-by-hand)의 *직접 복원* 절차에 따라 업그레이드 전 백업을 새 `./data` 디렉터리에 풉니다.
4. `image:`를 이전 버전 태그로 바꿉니다([버전 고정](#pin-a-version) 참고).
5. Corvus를 다시 시작합니다: `docker compose up -d`

- **PostgreSQL (`CORVUS_DB_URL`):** 백업 아카이브에는 외부 PostgreSQL 데이터베이스가 포함되지 않으므로, 업그레이드 전에 받아 둔 `pg_dump`도 함께 복원해야 합니다.
- **참고:** 업그레이드 이후에 바꾼 설정은 백업 시점 이후의 변경이므로 사라지며, 백업에서 제외되는 항목(트래픽 기록, 요청 로그, URL에서 가져온 IP 목록 항목 등 — [백업과 복원](../operations/backup.md) 참고)은 비어 있는 상태로 다시 시작합니다.

## 1.0.3 참고 사항

- 기존 호스트에도 **Gzip**이 켜집니다. 필요하면 호스트별로 *고급*에서 끌 수 있습니다.
- 콘솔의 요청 로그는 최대 0.5초 늦게 표시될 수 있습니다(묶어서 기록하기 때문입니다).
- 백엔드 이름은 요청마다가 아니라 30초마다 다시 조회합니다.
- `$proxy_host`를 쓰는 고급 설정은 이제 `corvus_up_<id>` 값을 보게 됩니다.
- 브리지 네트워크의 스트림은 `docker-compose.yml`에서 포트를 공개해야 합니다
  ([스트림](../proxy/streams.md) 참고).

## 로그인과 SSO 보안 강화 { #sign-in-and-sso-hardening }

- **SSO:** 사용자 자동 생성에는 이제 인증된 이메일 주소가 필요합니다(`email_verified: true`, 또는
  **ID 공급자가 이메일 주소를 인증함**이 켜져 있고 클레임이 없는 경우). 이 버전 전에 저장된 SSO 설정은
  **인증되지 않은 이메일로도 사용자 생성**이 켜진 상태로 보여 이전처럼 사용자를 만듭니다. 제공자에 꼭
  필요하지 않다면 끄세요([사용자](../operations/users.md) 참고).
