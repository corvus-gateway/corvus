// Sign-in hardening: SSO provisioning with unverified emails, login page PIN length,
// enrolment codes and recovery codes for two-step sign-in — Korean source strings.
export const koSigninSec = {
  ssoProvisionUnverified: "인증되지 않은 이메일로도 사용자 생성",
  ssoProvisionUnverifiedDesc: "켜면 ID 공급자가 email_verified를 보내지 않을 때도 새 사용자를 만듭니다. 계정 주인이 이메일을 마음대로 정할 수 있는 ID 공급자에서는 허용 도메인 제한을 우회할 수 있으니 끄는 것을 권장합니다. 이 옵션이 생기기 전에 저장된 설정은 이전 동작을 유지하도록 켜져 있습니다.",
} as const;

export type SigninSecKey = keyof typeof koSigninSec;
