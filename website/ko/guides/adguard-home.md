---
description: "Corvus 뒤에 AdGuard Home을 두는 방법입니다. DNS-over-HTTPS, 신뢰할 프록시 설정, 관리 화면 로그인 보호와 보안 설정을 설명합니다."
keywords: [AdGuard Home, 리버스 프록시, DNS-over-HTTPS, DoH, trusted_proxies, DNS 필터링, 로그인 페이지]
---

# Corvus 뒤의 AdGuard Home

AdGuard Home은 네트워크 전체의 DNS 필터링 기능을 제공하며
DNS-over-HTTPS(DoH)를 지원합니다. Corvus에서 HTTPS 연결을 종료하고,
관리 화면은 로그인 페이지로 보호하면서 DNS 클라이언트는 로그인 없이
DNS 질의를 보낼 수 있게 할 수 있습니다.

## 1. 프록시 호스트 추가하기 { #add-the-proxy-host }

AdGuard Home을 Corvus와 공유하는 Docker 네트워크에 두고(방법은
[Corvus를 다른 컨테이너와 연결하기](../getting-started/first-host.md#before-you-start) 참고),
프록시 호스트를 만듭니다.

| 항목 | 값 |
|---|---|
| 도메인 | `dns.example.com` |
| 프로토콜 | `http` |
| 호스트 / IP | AdGuard Home 컨테이너 이름(예: `adguard-home`) |
| 포트 | AdGuard Home에 설정한 웹 포트 |

AdGuard Home은 처음에 설정 마법사용으로 `3000` 포트를 사용합니다.
설정을 마친 뒤에는 마법사에서 선택한 웹 포트를 쓰세요. 이 값은
`AdGuardHome.yaml`의 `http.address`에 저장됩니다.

**TLS** 섹션에서 Let's Encrypt 인증서를 요청(또는 기존 인증서 선택)하고
**HTTPS로 강제 이동**을 켭니다.
[인증서](../proxy/certificates.md)를 참고하세요.

웹 포트를 Docker 호스트에 공개할 필요는 없습니다. 공유 Docker 네트워크를
통해서만 접근할 수 있게 하면 공개된 웹 포트로 Corvus를 우회하는 것을
막을 수 있습니다.

## 2. DNS-over-HTTPS 켜기 { #dns-over-https }

Corvus는 클라이언트의 HTTPS 연결을 종료하고 AdGuard Home으로 HTTP 요청을
전달합니다. 따라서 AdGuard Home은 이 내부 연결에서 암호화되지 않은
HTTP를 통한 DoH 요청을 받아들일 수 있어야 합니다.

AdGuard Home을 중지한 뒤 `AdGuardHome.yaml`을 편집합니다.

AdGuard Home v0.107.74 이상에서는 기존 `http` 섹션에 다음 값을 설정합니다.

```yaml
http:
  doh:
    insecure_enabled: true
```

이 기능을 지원하는 이전 버전에서는 기존 `tls` 섹션에 다음 값을 설정합니다.

```yaml
tls:
  allow_unencrypted_doh: true
```

설정을 저장한 뒤 AdGuard Home을 다시 시작합니다. AdGuard Home의
[암호화 문서](https://github.com/AdguardTeam/AdGuardHome/wiki/Encryption)와
[설정 문서](https://github.com/AdguardTeam/AdGuardHome/wiki/Configuration)를
참고하세요.

공개 DoH 주소는 다음과 같습니다.

```text
https://dns.example.com/dns-query
```

DNS 클라이언트에서 Corvus까지의 연결은 암호화된 상태로 유지됩니다.
Corvus와 AdGuard Home 사이의 암호화되지 않은 연결은 신뢰할 수 있는
네트워크 안에 두세요.

이 구성은 AdGuard Home v1.0.3과 Corvus v1.13.0에서 테스트했습니다.

## 3. 클라이언트 IP 유지하기 { #client-ip }

신뢰할 프록시를 설정하지 않으면 AdGuard Home은 방문자 IP 대신
Corvus 컨테이너의 IP를 보게 됩니다. 이 경우 IP 기반 클라이언트 식별과
필터링이 의도대로 동작하지 않습니다.

AdGuard Home v0.107.0부터는 신뢰할 프록시에서 온 요청의 전달 헤더만
신뢰합니다.

Corvus는 `X-Real-IP`를 설정하고 `X-Forwarded-For`를 검증된 방문자 IP로
덮어씁니다
([서비스가 받는 헤더](../proxy/proxy-hosts.md#what-your-service-receives) 참고).

AdGuard Home에서 Corvus가 연결할 때 사용하는 주소를 신뢰하도록 설정합니다.
예를 들어 공유 Docker 네트워크에서 Corvus의 주소가 `172.21.0.2`라면
`AdGuardHome.yaml`의 기존 `dns` 섹션을 다음과 같이 수정합니다.

```yaml
dns:
  trusted_proxies:
    - 127.0.0.0/8
    - ::1/128
    - 172.21.0.2/32
```

설정 파일을 편집하기 전에 AdGuard Home을 중지하고, 수정한 뒤 다시
시작합니다.

예시 주소를 실제 Corvus 컨테이너 주소로 바꾸세요. 컨테이너를 다시 만들면
IP 주소가 바뀔 수 있으므로 고정 주소를 쓰거나 필요할 때 설정을 갱신하세요.

직접 관리하는 프록시 주소만 신뢰하세요. 임의의 클라이언트 주소나
필요 이상으로 넓은 네트워크 범위를 신뢰하지 마세요.

이제 AdGuard Home의 질의 로그에 Corvus가 확인한 방문자 IP가 표시됩니다.
IP 기반 클라이언트별 필터링 규칙도 적용할 수 있습니다.
Corvus에 도달하기 전에 다른 네트워크 장치에서 주소 변환이 이루어지면
해당 장치의 주소가 기록될 수 있습니다.

## 4. 관리 화면을 로그인 페이지로 보호하기 { #login-page }

Corvus 로그인 페이지로 AdGuard Home의 관리 화면을 보호하면서
DNS 클라이언트는 브라우저 세션 없이 `/dns-query`를 사용할 수 있게 합니다.

1. AdGuard Home 프록시 호스트를 편집해 **보호** 섹션으로 갑니다.
2. **로그인 요구**를 **로그인 페이지**로 정하고 인증 방식을 설정합니다.
3. **로그인 없이 열 경로**에 `/dns-query`를 추가합니다.
4. **저장 및 배포**를 누릅니다.

이 예외가 없으면 로그인하지 않은 DoH 요청은 DNS 응답 대신 HTTP `401`을
받습니다.

예외는 경로의 앞부분을 글자 그대로 비교합니다. 로그인 요구만 해제하며
다른 보안 기능은 그대로 적용됩니다.
[로그인 없이 열 경로](../security/login-page.md#paths-without-sign-in)를
참고하세요.

DNS 클라이언트는 브라우저 챌린지를 풀거나 대기열에서 기다릴 수 없습니다.
DoH 호스트의 **공격 대응 모드**와 **접속 대기열**을 끄고,
`/dns-query`에 걸리는 챌린지 규칙도 추가하지 마세요.

## 5. 요청 제한과 공격 패턴 차단 { #limits }

여러 기기가 하나의 공인 IP를 공유하는 가정이나 네트워크에서는 짧은 시간에
많은 DNS 질의가 발생할 수 있습니다.

- **Rate Limit 정책**: 먼저 관찰 모드로 시작하고 정상 DNS 트래픽을
  처리할 수 있도록 제한을 설정합니다. 너무 낮은 제한은 HTTP `429`를
  반환해 DNS 이름 확인을 방해할 수 있습니다. 관리 화면이나 로그인용
  제한 정책을 그대로 쓰지 말고 DoH 호스트에 별도 정책을 사용하세요.
  경로별 요청 제한은 호스트 전체 정책에 추가로 적용됩니다.
  `/dns-query`에 더 높은 제한을 설정해도 호스트 전체의 낮은 제한을
  무효화할 수 없습니다.
- **알려진 공격 경로 차단**: 정상 DNS 요청이 차단되지 않는다면 켜 둬도
  됩니다.
- **요청 본문 검사**: 차단 모드를 적용하기 전에 GET과 POST 방식의
  DoH 요청을 모두 테스트하세요. GET 요청은 `dns` 질의 매개변수에
  base64url로 인코딩된 DNS 메시지를 담고, POST 요청은
  `application/dns-message` Content-Type으로 바이너리 DNS 메시지를
  전송합니다. Corvus는 전용 DNS 메시지 파서 대신 일반 본문 정규화
  경로에서 `application/dns-message`를 처리합니다.

로컬 테스트에서 낮은 요청 제한을 적용하자 연속된 DoH 요청 10개 중
9개가 HTTP `429`를 받았습니다. 제한이 풀린 뒤에는 다시 요청이
성공했습니다.

공격 경로 차단을 켜고 요청 본문 검사를 **차단**으로 설정한 상태에서도
`example.org`에 대한 정상 GET 및 POST 요청은 모두 성공했습니다.
이 요청에는 별도의 검사 예외가 필요하지 않았습니다.

모든 DNS 메시지가 검사를 통과한다는 뜻은 아닙니다. 정상 질의가 차단되면
보호 설정을 변경하기 전에 요청 로그를 확인하세요.

요청 제한 설정은 [차단과 요청 제한](../security/bans.md#rate-limits)을
참고하세요.

## 6. 이 가이드에서 다루지 않는 것 { #not-covered }

일반 DNS(TCP/UDP 포트 `53`)와 DNS-over-TLS(TCP 포트 `853`)는 HTTP
프로토콜이 아니므로 HTTP 프록시 호스트로 전달할 수 없습니다.

대신 [스트림](../proxy/streams.md)으로 TCP 또는 UDP를 전달하세요.
HTTP 프록시 호스트와 달리 일반 스트림 전달에는 방문자 IP를 전달하는
HTTP 헤더가 없습니다. 따라서 일반 스트림 전달에서는 AdGuard Home이
Corvus의 주소를 보게 됩니다.

## 7. 제대로 됐는지 확인하기 { #check-that-it-worked }

DNS 클라이언트에서 다음 주소를 사용하도록 설정합니다.

```text
https://dns.example.com/dns-query
```

또는 DoH를 지원하는 curl을 사용합니다.

```bash
curl --doh-url https://dns.example.com/dns-query https://example.org
```

다음 항목을 확인합니다.

- Corvus에 로그인하지 않아도 DNS 질의가 성공합니다.
- AdGuard Home의 질의 로그에 DNS-over-HTTPS 요청이 기록됩니다.
- 클라이언트 주소가 Corvus 컨테이너 주소가 아닌 Corvus에서 확인한
  방문자 IP와 일치합니다.
- IP 기반 클라이언트별 필터링이 정상적으로 동작합니다.
- 로그인하지 않은 브라우저에서 `https://dns.example.com/`을 열면
  Corvus 로그인 페이지가 표시됩니다.

의도한 경우가 아니라면 접근 제한이 없는 공개 DNS 리졸버를 운영하지
마세요. 배포 환경에 맞는 클라이언트 접근 제한을 설정하세요.
