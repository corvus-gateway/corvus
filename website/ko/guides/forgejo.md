---
description: "Corvus 뒤에 Forgejo 또는 Gitea를 두는 방법입니다. 프록시 호스트, ROOT_URL과 REVERSE_PROXY_TRUSTED_PROXIES, Corvus 스트림을 통한 SSH Git 클론, 업로드 크기 제한, 401 오탐 차단 방지 방법을 설명합니다."
keywords: [Forgejo, Gitea, 리버스 프록시, Git over SSH, 스트림, REVERSE_PROXY_TRUSTED_PROXIES, 413, 401]
---

# Corvus 뒤에 Forgejo 또는 Gitea 두기

Forgejo와 Gitea는 같은 설정 키를 사용하므로 이 가이드에서 함께 다룹니다.
본문은 Forgejo를 기준으로 설명하며, 환경 변수 접두사(`FORGEJO__` 대신
`GITEA__`)처럼 다른 부분은 함께 적었습니다.

## 1. 프록시 호스트 추가하기 { #add-proxy-host }

Forgejo용 도메인으로 프록시 호스트를 만듭니다. Forgejo는 전용 하위 도메인(예:
`git.example.com`)에 두는 것을 권장합니다. Forgejo의 리버스 프록시 문서는 하위
경로(subpath)로 서비스하면 보안상 안전하지 않을 수 있다고 경고하며, 컨테이너
레지스트리는 항상 고정 경로 `/v2`를 사용합니다.

**전달 대상**을 다음과 같이 설정하세요.

| 항목 | 값 |
|---|---|
| **프로토콜** | `http` |
| **호스트 / IP** | 컨테이너 이름(예: `forgejo` 또는 `gitea`) |
| **포트** | `3000` |

Corvus가 Forgejo 컨테이너와 Docker 네트워크를 공유해야 합니다. `corvus` 서비스에
해당 네트워크를 추가하세요. 방법은
[Corvus를 다른 컨테이너와 연결하기](../getting-started/first-host.md#before-you-start)를
참고하세요. **호스트 / IP**에는 컨테이너 이름을, 포트에는 Forgejo가 컨테이너
**안에서** 수신하는 포트 `3000`을 넣습니다. 자세한 내용은
[전달 대상](../proxy/proxy-hosts.md#forward-targets)을 참고하세요.

Let's Encrypt 인증서를 발급받고 **HTTPS로 강제 이동**을 켜세요. 아직 인증서가
없다면 [인증서](../proxy/certificates.md)를 참고하세요.

## 2. Forgejo 설정하기 { #configure-forgejo }

Corvus 뒤에서 클론 URL, 이메일 링크, 방문자 IP 기록이 올바르게 동작하도록
Forgejo의 `app.ini`에 두 가지 키를 설정합니다.

- `[server] ROOT_URL = https://git.example.com/`은 클론 URL과 이메일 안의
  링크가 HTTPS와 공개 도메인을 사용하도록 합니다.
- `[security] REVERSE_PROXY_TRUSTED_PROXIES`에는 `X-Forwarded-For`와
  `X-Real-IP` 헤더를 보낼 수 있는 주소를 적습니다. 기본값은
  `127.0.0.0/8,::1/128`이므로 이 설정이 없으면 Forgejo가 방문자 대신 Corvus
  컨테이너의 주소를 기록합니다. Corvus 컨테이너 주소나 공유 Docker 네트워크의
  서브넷(예: `172.18.0.0/16`)을 넣으세요.

`app.ini` 예시:

```ini
[server]
ROOT_URL = https://git.example.com/

[security]
REVERSE_PROXY_TRUSTED_PROXIES = 172.18.0.0/16
```

`app.ini`를 직접 수정하는 대신 Docker 환경 변수로 설정하려면
`FORGEJO__section__KEY` 접두사(Gitea는 `GITEA__section__KEY`)를 사용하세요.

```yaml
environment:
  - FORGEJO__server__ROOT_URL=https://git.example.com/
  - FORGEJO__security__REVERSE_PROXY_TRUSTED_PROXIES=172.18.0.0/16
  # Gitea는 GITEA__server__ROOT_URL, GITEA__security__REVERSE_PROXY_TRUSTED_PROXIES 사용
```

Corvus는 `X-Forwarded-For`를 검증된 단일 방문자 IP로 바꾸고 `X-Real-IP`도 같은
주소로 설정하므로 Forgejo는 실제 방문자 IP를 봅니다. 자세한 내용은
[서비스가 받는 헤더](../proxy/proxy-hosts.md#what-your-service-receives)를
참고하세요.

## 3. SSH로 Git 사용하기 { #git-over-ssh }

HTTP 프록시 호스트는 SSH 트래픽을 전달하지 않습니다. 두 가지 방법 중 하나를
선택하세요.

### 방법 A: Forgejo 컨테이너의 SSH 포트를 직접 게시하기 { #publish-ssh-directly }

`docker-compose.yml`에서 Forgejo 컨테이너의 SSH 포트를 직접 게시합니다(예:
`2222:22`). 이 경우 Corvus는 SSH 트래픽에 관여하지 않습니다. 클론 URL에 공개 포트가 표시되도록
Forgejo에 `[server] SSH_PORT = 2222`를 설정하세요.

### 방법 B: Corvus 스트림으로 SSH 전달하기 { #forward-ssh-through-corvus }

1. Corvus에서 **스트림**을 열고 **스트림 추가**를 클릭합니다.
2. **수신 포트**를 `2222`, **프로토콜**을 **TCP**로 설정합니다.
3. **전달 대상**에 Forgejo 컨테이너 이름과 Forgejo가 컨테이너 안에서 SSH를
   수신하는 포트를 넣습니다. 사용 중인 이미지를 확인하세요. 표준 이미지는
   OpenSSH를 `22`번 포트에서 실행하지만, rootless 이미지와 내장 SSH 서버는
   다른 포트(보통 `2222`)를 사용합니다.
4. Corvus의 `docker-compose.yml`에서 `2222`번 포트를 게시합니다(`"2222:2222"`).
   자세한 내용은 [스트림](../proxy/streams.md#publish-the-port)을 참고하세요.
5. Forgejo의 `app.ini`에서 `[server] SSH_PORT = 2222`(필요하면 `SSH_DOMAIN`도)를
   설정해 웹 UI의 클론 URL에 올바른 포트가 표시되도록 합니다. `SSH_PORT`는
   표시되는 포트만 바꾸지만, 내장 SSH 서버의 포트인 `SSH_LISTEN_PORT`는
   기본적으로 `SSH_PORT`를 따릅니다. 내장 SSH 서버를 쓴다면 `SSH_LISTEN_PORT`도
   컨테이너 포트(예: `2222`)로 함께 지정해야 리스너 포트가 바뀌지 않습니다.

이 절차는 Corvus 1.13.0과 Forgejo 표준 이미지(`codeberg.org/forgejo/forgejo:17.0.5`,
OpenSSH는 `22`번 포트)로 테스트했으며, HTTPS와 스트림을 거친 SSH 모두에서 클론과
푸시가 정상적으로 동작했습니다. 이 이미지에서는 `SSH_PORT = 2222`를 설정해도
OpenSSH의 포트가 바뀌지 않으므로, **전달 대상**의 포트는 `22`로 그대로 둡니다.

스트림에는 요청 로그가 남지 않고 보안 규칙도 적용되지 않지만,
[IP 차단은 적용됩니다](../proxy/streams.md#ip-bans). 차단된 주소는 새 SSH 연결을
열 수 없습니다. 다음 절의 설정을 하지 않으면, Forgejo는 SSH 연결이 방문자가 아니라
Corvus 컨테이너에서 들어온 것으로 인식합니다.

### 선택 사항: SSH에서 방문자 주소 받기 { #ssh-proxy-protocol }

Forgejo의 내장 SSH 서버는 Corvus가 보내는 PROXY protocol 헤더에서 방문자 주소를
읽을 수 있습니다. 표준 이미지에 포함된 OpenSSH는 이 헤더를 읽지 못하므로, 이 방법은
내장 SSH 서버를 사용할 때만 적용됩니다.

1. Forgejo에서 내장 SSH 서버와 PROXY protocol을 켭니다.

    ```ini
    [server]
    START_SSH_SERVER = true
    SSH_LISTEN_PORT = 2222
    SSH_SERVER_USE_PROXY_PROTOCOL = true
    ```

    환경 변수로 설정한다면 `FORGEJO__server__START_SSH_SERVER=true`,
    `FORGEJO__server__SSH_LISTEN_PORT=2222`,
    `FORGEJO__server__SSH_SERVER_USE_PROXY_PROTOCOL=true`를 사용합니다. Gitea에서는
    접두사로 `GITEA__`를 사용합니다.

2. 스트림의 **전달 대상** 포트를 `2222`로 바꾸고 **백엔드에 PROXY protocol 보내기**를
   켭니다. 자세한 내용은 [PROXY protocol](../proxy/streams.md#proxy-protocol)을
   참고하세요.

두 설정은 반드시 함께 바꿔야 합니다. Forgejo가 헤더를 기다리는 상태에서는 헤더가 없는
SSH 연결이 실패하며, `git`은 "Please make sure you have the correct access rights
and the repository exists"라는 일반적인 메시지만 출력합니다. 이 방법은 같은 이미지에서
내장 SSH 서버를 `2222`번 포트로 띄워 테스트했으며, 두 설정을 모두 켰을 때 Forgejo가
헤더로 방문자 주소를 전달받았고 클론도 정상적으로 동작했습니다.

## 4. 대용량 푸시를 위해 업로드 크기 제한 늘리기 { #upload-size }

Corvus의 **최대 업로드 크기** 기본값은 `100 MB`입니다. HTTPS를 통한 대용량
푸시, Git LFS 객체, 컨테이너 이미지 레이어는 100 MB를 넘어 `413` 오류가 날 수
있습니다.

프록시 호스트 설정에서 **최대 업로드 크기**를 늘리거나(Forgejo의 nginx 예시는
`512M` 사용) 제한 없이 쓰려면 `0`으로 설정하세요. 자세한 내용은
[최대 업로드 크기](../proxy/proxy-hosts.md#advanced)를 참고하세요.

## 5. 401 응답으로 인한 오탐 차단 피하기 { #avoid-false-401-bans }

HTTPS로 비공개 저장소에 접속할 때 Git은 첫 요청에 `401` 응답을 받고, 그다음
인증 정보를 담아 다시 요청합니다. 클론을 자주 실행하는 CI 러너는 한 주소에서
많은 `401` 응답을 받을 수 있습니다. Corvus의 두 가지 선택적 차단 설정이 이를
차단할 수 있으며, 각각 다른 조치가 필요합니다.

- **나쁜 행동 즉시 차단**: 기본 기준은 IP·사이트당 60초에 오류 응답 10회이며,
  **대상 상태 코드**에는 `401`이 포함됩니다. 오탐 차단을 막으려면 다음 중 하나를
  적용하세요. 신뢰할 수 있는 러너 주소를 **예외 네트워크**에 추가하거나, **오류 응답 수**
  기준을 높이거나, **대상 상태 코드**에서 `401`을 빼거나, **나쁜 행동 판정에서 뺄
  호스트·경로**에 Forgejo 호스트를 추가하세요. 러너 주소만 예외로 두면 다른 사용자는
  계속 보호됩니다. 호스트 전체를 제외하면 비밀번호 추측으로 인한 `401`이나 경로 탐색으로
  인한 `404`를 포함해 해당 호스트의 모든 나쁜 행동 집계가 중단됩니다.
- **스캐너 의심 IP도 차단**: 마찬가지로 **예외 네트워크**를 쓰거나, **스캐너
  판정에서 뺄 호스트·경로**에 Forgejo 호스트를 추가하세요.

두 설정의 동작 방식은 [자동 차단](../security/bans.md)을 참고하세요.

## 6. 호스트 전체에 켜면 안 되는 기능 { #whole-host-settings }

`git`, Forgejo Actions 러너, `docker login` / `docker push`는 브라우저
챌린지를 통과하거나 Corvus 로그인 페이지를 넘을 수 없습니다. 호스트 전체에
**공격 대응 모드**, **접속 대기열**, **로그인 페이지**를 켜지 마세요. 보안
규칙으로 브라우저 경로에만 제한하거나 Forgejo 자체 로그인을 사용하세요. 자세한
내용은 [챌린지와 공격 대응 모드](../security/challenge.md)를 참고하세요.

## 7. 제대로 됐는지 확인하기 { #verify }

1. HTTPS와 SSH로 각각 저장소를 클론해 봅니다.
2. 웹 요청의 경우 Forgejo 관리자 패널과 Corvus의 **트래픽 관제** 모두에서
   Corvus 컨테이너 주소가 아니라 실제 공인 IP가 보이는지 확인합니다.
