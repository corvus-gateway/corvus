// Certificate check for HTTPS backends in the proxy host form — Korean source strings.
export const koBackendTls = {
  btVerify: "백엔드 인증서 검증",
  btVerifyDesc: "HTTPS 백엔드의 인증서가 신뢰할 수 있는 CA에서 발급되었고 이름이 일치할 때만 요청을 보냅니다. 검증에 실패하면 요청(쿠키, Authorization 헤더 포함)을 보내지 않고 502로 응답합니다.",
  btOffWarnTitle: "백엔드 인증서를 검증하지 않습니다",
  btOffWarn: "게이트웨이가 백엔드와의 연결을 암호화하지만 상대가 실제 백엔드인지는 확인하지 않습니다. 게이트웨이와 백엔드 사이의 네트워크를 신뢰할 수 있을 때만 끄세요. 자체 서명 인증서라면 검증을 켜고 아래에 그 인증서(또는 사설 CA)를 붙여 넣는 것이 더 안전합니다.",
  btName: "인증서 이름",
  btNameHint: "인증서에 들어 있어야 하는 이름입니다(SNI로도 전송). 비워 두면 전달 호스트를 씁니다. 전달 호스트가 IP 주소이거나 인증서에 없는 내부 이름일 때 입력하세요.",
  btCa: "신뢰할 CA 인증서 (PEM)",
  btCaHint: "비워 두면 공개 CA(시스템 인증서 묶음)를 신뢰합니다. 사설 CA나 백엔드의 자체 서명 인증서를 붙여 넣으면 이 호스트는 그것만 신뢰합니다.",
  ccCertificateTitle: "인증서 검증 실패",
  ccCertificateHint: "백엔드는 TLS로 응답하지만 인증서를 신뢰할 수 없거나 이름이 다릅니다. 인증서 이름을 확인하거나, 사설 CA·자체 서명 인증서라면 ‘신뢰할 CA 인증서’에 붙여 넣으세요. 네트워크를 신뢰한다면 이 호스트의 검증을 끌 수도 있습니다.",
};

export type BackendTlsKey = keyof typeof koBackendTls;
