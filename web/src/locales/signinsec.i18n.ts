// Sign-in hardening: SSO provisioning with unverified emails, login page PIN length,
// enrolment codes and recovery codes for two-step sign-in — Korean source strings.
export const koSigninSec = {
  ssoProvisionUnverified: "인증되지 않은 이메일로도 사용자 생성",
  ssoProvisionUnverifiedDesc: "켜면 ID 공급자가 email_verified를 보내지 않을 때도 새 사용자를 만듭니다. 계정 주인이 이메일을 마음대로 정할 수 있는 ID 공급자에서는 허용 도메인 제한을 우회할 수 있으니 끄는 것을 권장합니다. 이 옵션이 생기기 전에 저장된 설정은 이전 동작을 유지하도록 켜져 있습니다.",

  siRecoveryLeft: "복구 코드 {n}개 남음",
  siEnrollNoCode: "등록 코드 없이 등록 가능 · 등록 코드를 발급하세요",
  siEnrollCodeExpired: "등록 코드 만료됨",
  siEnrollCodeUntil: "등록 코드 {date}까지",
  siIssueEnrollCode: "등록 코드 발급",
  siEnrollCodeIssued: "새 등록 코드를 발급했습니다",
  siEnrollCodeTitle: "2단계 인증 등록 코드",
  siEnrollCodeDesc: "사용자가 처음 로그인해 인증 앱을 등록할 때 비밀번호와 함께 이 코드를 입력해야 합니다. 비밀번호와 다른 경로로 전달하세요.",
  siEnrollCodeWarn: "이 코드는 지금만 볼 수 있습니다. 잃어버리면 새 코드를 발급하세요. 새 코드를 발급하면 이전 코드는 더 이상 쓸 수 없습니다.",
  hlPinShort: "이 PIN은 4자만 요구하던 때 설정되어 6자보다 짧을 수 있습니다. 짧은 PIN은 여러 IP에서 추측하기 쉬우니 6자 이상의 새 PIN을 설정하세요.",
  rule_signin_failed: "로그인 페이지 실패 반복",
  ruled_signin_failed: "한 호스트의 로그인 페이지에서 실패하거나 제한된 로그인이 기준을 넘으면 알립니다. 클라이언트 IP와 관계없이 합산합니다.",
  rule_signin_2fa: "로그인 사용자 2단계 인증",
  ruled_signin_2fa: "로그인 사용자가 인증 앱을 등록하거나 복구 코드로 로그인하면 알립니다.",
} as const;

export type SigninSecKey = keyof typeof koSigninSec;
