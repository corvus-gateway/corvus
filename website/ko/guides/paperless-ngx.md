---
description: "Corvus 뒤에 Paperless-ngx를 두는 방법입니다. 8000 포트 프록시 호스트 설정, Django CSRF 403 오류를 막는 PAPERLESS_URL, X-Real-IP 기반 실제 클라이언트 IP, WebSocket 상태 알림, 업로드 크기, /api/ 예외 경로를 설명합니다."
keywords: [Paperless-ngx, 리버스 프록시, PAPERLESS_URL, CSRF, X-Real-IP, PAPERLESS_ALLAUTH_TRUSTED_CLIENT_IP_HEADER, WebSocket, Docker]
---

# Corvus 뒤의 Paperless-ngx

Paperless-ngx는 Django 기반의 셀프 호스팅 문서 보관소입니다. 리버스 프록시 뒤에서 가장
자주 막히는 부분은 `PAPERLESS_URL`입니다. 이 값이 없으면 Django가 로그인 `POST` 요청을
`403`(*"CSRF verification failed"*)으로 거부합니다. 이 가이드에서는 프록시 호스트 설정,
Paperless 환경 변수, 실제 클라이언트 IP 처리, 모바일 앱과 업로드 스크립트를 계속 쓰는
방법을 설명합니다.

## 1. 프록시 호스트 추가하기 { #add-the-proxy-host }

Paperless-ngx는 하위 경로가 아니라 `docs.example.com` 같은 전용 서브도메인 루트에서
서비스하세요. `PAPERLESS_URL`에는 경로를 넣을 수 없고, 하위 경로를 쓰려면
`PAPERLESS_FORCE_SCRIPT_NAME`과 접두사 제거 설정이 추가로 필요합니다.

Paperless `webserver` 컨테이너를 Corvus와 공유하는 Docker 네트워크에 두고(방법은
[Corvus를 다른 컨테이너와 연결하기](../getting-started/first-host.md#before-you-start) 참고),
프록시 호스트를 만듭니다.

| 항목 | 값 |
|---|---|
| 도메인 | `docs.example.com` |
| 프로토콜 | `http` |
| 호스트 / IP | Paperless 웹 컨테이너 이름(예: `webserver`) |
| 포트 | `8000` (Paperless 기본값 `PAPERLESS_PORT`) |

**TLS** 섹션에서 Let's Encrypt 인증서를 요청(또는 기존 인증서 선택)하고 **HTTPS로 강제 이동**을
켭니다. 아직 인증서가 없다면 [인증서](../proxy/certificates.md)를 참고하세요.

## 2. PAPERLESS_URL 설정하기 { #paperless-url }

Corvus는 TLS를 종료하고 평문 `http`로 Paperless에 전달합니다. `PAPERLESS_URL`이 없으면
Django의 CSRF Origin 검사가 브라우저의 `https://` Origin을 자신이 받은 평문 `http://`
연결 기준으로 비교해 로그인 시 `403`(*"CSRF verification failed. Origin checking failed ...
does not match any trusted origins"*) 오류가 납니다.

Paperless의 `docker-compose.yml` 또는 `docker-compose.env`에 `PAPERLESS_URL`을
설정하세요([Paperless-ngx 설정 문서](https://docs.paperless-ngx.com/configuration/) 참고).

```yaml
services:
  webserver:
    image: ghcr.io/paperless-ngx/paperless-ngx:latest
    environment:
      - PAPERLESS_URL=https://docs.example.com
      - PAPERLESS_ALLAUTH_TRUSTED_CLIENT_IP_HEADER=X-Real-IP
      # 선택 사항(Paperless가 Corvus를 통해서만 접근 가능할 때만 사용):
      # - PAPERLESS_PROXY_SSL_HEADER=["HTTP_X_FORWARDED_PROTO", "https"]
      # - PAPERLESS_COOKIE_SECURE=true
```

- **`PAPERLESS_URL`**을 설정하면 `CSRF_TRUSTED_ORIGINS`, `CORS_ALLOWED_HOSTS`,
  `ALLOWED_HOSTS`가 자동으로 채워집니다.
- 이 값을 설정한 뒤에는 해당 호스트 이름과 루프백 주소로만 접속할 수 있습니다. LAN IP나 다른
  주소로 열면 `400` 오류가 나므로, 필요하면 `PAPERLESS_ALLOWED_HOSTS`에 그 주소를 추가하세요.
- **`PAPERLESS_PROXY_SSL_HEADER='["HTTP_X_FORWARDED_PROTO", "https"]'`**와
  **`PAPERLESS_COOKIE_SECURE=true`**는 선택 사항입니다. Corvus는 항상 `X-Forwarded-Proto`를
  직접 설정하므로([서비스가 받는 헤더](../proxy/proxy-hosts.md#what-your-service-receives) 참고)
  Corvus 뒤에서 안전하게 쓸 수 있지만, Corvus를 거치지 않고 Paperless에 직접 접속할 수 없는
  환경에서만 켜세요.
- `Referrer-Policy: no-referrer`를 보내는 Nginx Proxy Manager와 달리 Corvus에서는 별도의
  `Referrer-Policy` 우회 설정이 필요 없습니다. **보안 헤더**의 기본값은 **끔**이며, **기본**·**엄격**
  프리셋도 같은 출처 요청에 Referer를 유지하는 `strict-origin-when-cross-origin`을 보냅니다.

환경 변수를 바꾼 뒤 Paperless `webserver` 컨테이너를 다시 시작합니다.

## 3. 실제 방문자 IP 설정하기 { #client-ip }

Corvus는 `X-Forwarded-For`를 검증된 단일 방문자 IP로 덮어쓰고 `X-Real-IP`도 같은 주소로
설정합니다([서비스가 받는 헤더](../proxy/proxy-hosts.md#what-your-service-receives) 참고).

[Paperless-ngx 리버스 프록시 위키](https://github.com/paperless-ngx/paperless-ngx/wiki/Using-a-Reverse-Proxy-with-Paperless-ngx)는
프록시가 `X-Forwarded-For`에 자기 주소를 덧붙이지 않고 덮어쓸 때 `PAPERLESS_TRUSTED_PROXIES`를
켜면 로그인 실패 시 *"Unable to determine IP address"* 로그가 남을 수 있다고 안내합니다.
`X-Forwarded-For`에 주소를 덧붙이는 대신 다음과 같이 설정하세요.

- **`PAPERLESS_ALLAUTH_TRUSTED_CLIENT_IP_HEADER=X-Real-IP`**를 설정해 django-allauth의
  로그인 시도 제한과 로그가 `X-Real-IP`에서 검증된 방문자 IP를 읽게 합니다.
- Paperless `webserver` 컨테이너에서 외부에 공개한 `8000:8000` 포트를 제거해 요청이
  Corvus를 통해서만 들어오게 하고, 외부에서 `X-Real-IP` 헤더를 위조하지 못하게 합니다.

## 4. WebSocket과 파일 업로드 { #websocket-and-uploads }

- **WebSocket:** Paperless는 업로드 진행 상태와 *"document added"* 알림을 `/ws/status/`로
  전달합니다. 새 프록시 호스트에는 **WebSocket 지원**이 기본으로 켜져 있습니다(**업스트림
  타임아웃**을 비워 두면 기본 타임아웃이 60초에서 1시간으로 늘어납니다). Nginx Proxy Manager에서
  가져온 호스트에서 WebSocket이 꺼져 있었다면 호스트를 편집해 **WebSocket 지원**을 켜세요
  ([전달 대상](../proxy/proxy-hosts.md#forward-targets) 참고).
- **업로드 크기:** Corvus의 기본 **최대 업로드 크기**는 **100 MB**입니다(Paperless 공식 nginx
  예시의 10 MB보다 큽니다). 대부분의 문서 스캔에는 충분하며, 아주 큰 PDF를 올릴 때만 *고급*에서
  값을 늘리세요.
- **요청 본문 검사:** Corvus는 업로드된 파일의 내용은 검사하지 않으므로 **요청 본문 검사**를
  켜 둔 채로 써도 됩니다.

## 5. 호스트 전체에 켜면 안 되는 것 { #what-not-to-turn-on }

Paperless 모바일 앱, 데스크톱 스캐너, 업로드 스크립트는 API 토큰으로 `/api/` 아래의 REST
API를 호출합니다.

- 호스트 전체에 **공격 대응 모드**나 **접속 대기열**을 켜면 브라우저가 아닌 클라이언트가 챌린지를
  통과하거나 대기열을 기다릴 수 없어 막힙니다
  ([챌린지와 공격 대응 모드](../security/challenge.md) 참고).
- 웹 UI 앞에 Corvus **로그인 페이지**를 두고 싶다면 **로그인 없이 열 경로**에 `/api/`를
  추가하세요. 모바일 앱과 업로드 스크립트는 계속 동작하면서 Paperless 자체 API 인증도 그대로
  유지됩니다([로그인 없이 열 경로](../security/login-page.md#paths-without-sign-in) 참고).

## 6. 제대로 됐는지 확인하기 { #check-that-it-worked }

로컬 네트워크 밖(예: 모바일 데이터)에서 확인합니다.

- `https://docs.example.com/`을 열어 로그인했을 때 `403` CSRF 오류 없이 정상 로그인됩니다.
- PDF를 업로드하면 페이지를 새로 고치지 않아도 진행 상태와 *"document added"* 알림이 실시간으로
  표시됩니다.
- 로그인을 일부러 한 번 실패해 보고 Paperless 로그와 Corvus **트래픽 관제** 양쪽에 실제 공인 IP가
  기록되는지 확인합니다.
