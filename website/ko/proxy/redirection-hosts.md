---
description: "리디렉션 호스트로 한 도메인을 다른 주소로 보냅니다. 예: 옛 도메인을 새 도메인으로, example.com을 www로."
---

# 리디렉션 호스트

리디렉션 호스트는 한 도메인의 방문자를 다른 주소로 보냅니다. 예를 들어 옛 도메인을 새 도메인으로,
`example.com`을 `www.example.com`으로 보낼 수 있습니다.

![리디렉션 호스트](../img/redirection-hosts.png){ .shot }

**리디렉션 추가**를 누르고 다음을 설정합니다.

| 필드 | 의미 |
|---|---|
| **도메인** | 응답할 도메인 |
| **스킴** | `auto`는 요청의 스킴(http 또는 https)을 유지합니다. 항상 `http` / `https`로 정할 수도 있습니다 |
| **대상 도메인** | 방문자를 보낼 곳(`http://` 없이). 포트와 경로를 붙일 수 있습니다: `example.com`, `example.com/blog` |
| **상태 코드** | `301` 영구(기본값), `302` 임시, `303`, `307` / `308`(요청 메서드 유지) |
| **경로 유지** | 요청 경로와 쿼리를 대상 뒤에 붙입니다: `old.example.com/a?b=1` → `new.example.com/a?b=1`. 끄면 모든 요청이 대상 주소로 갑니다 |
| **TLS** | 프록시 호스트와 같이 인증서, HTTPS로 강제 이동, HTTP/2 |
| **보호 → 알려진 공격 경로 차단** | 흔한 공격 경로(`/.env`, `/.git` 등)를 차단합니다. 새 리디렉션에서는 기본으로 켜져 있습니다 |
| **고급 → 고급 nginx 설정** | 관리자만 편집할 수 있으며(나머지 사용자는 읽기 전용) 프록시 호스트와 같은 규칙으로 검사합니다. `location / { … }`를 정의하면 그 위치 블록이 리디렉션을 대신합니다 |
| **상태 → 사용** | 끄면 리디렉션 설정은 유지되지만 배포되지 않습니다 |
| **메모** | 선택 사항, 사람이 보는 용도([프록시 호스트와 같음](proxy-hosts.md#notes)) |

IP 차단과 모든 호스트에 적용되는 보안 규칙은 항상 리디렉션 호스트를 보호하며, 공격 경로 차단은 **알려진 공격 경로 차단**이 켜져 있을 때 적용됩니다.

리디렉션 호스트도 [NPM에서 가져옵니다](../getting-started/migrate-npm.md).

## `example.com`을 `www.example.com`으로 보내기 { #redirect-example-com-to-www-example-com }

1. **도메인**에 `example.com`, **대상 도메인**에 `www.example.com`, **상태 코드**에 `301`을 설정하고 **경로 유지**를 켭니다.
2. **TLS**에서 `example.com`을 포함하는 인증서를 선택하거나 발급합니다. 인증서가 없으면 `https://example.com`이 리디렉션되지 않으며, **HTTPS로 강제 이동**도 비활성화됩니다(`HTTPS redirect requires a certificate`).
3. `example.com`이 다른 프록시 호스트나 리디렉션 호스트에 함께 등록되어 있지 않은지 확인하세요. 중복되면 `example.com is already used by proxy host #N` 오류로 저장되지 않습니다.
