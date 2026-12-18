import type { SigninSecKey } from "../signinsec.i18n";

export const signinSecStrings: Record<SigninSecKey, string> = {
  ssoProvisionUnverified: "允许以未验证的邮箱创建用户",
  ssoProvisionUnverifiedDesc: "开启后，即使身份提供方未发送 email_verified 也会创建新用户。若身份提供方允许账号所有者随意填写地址，这会绕过允许域名的限制，建议保持关闭。此选项出现之前保存的设置为保持原有行为而处于开启状态。",
  siRecoveryLeft: "剩余 {n} 个恢复码",
  siEnrollNoCode: "可在无注册码的情况下设置 · 请签发注册码",
  siEnrollCodeExpired: "注册码已过期",
  siEnrollCodeUntil: "注册码有效期至 {date}",
  siIssueEnrollCode: "签发注册码",
  siEnrollCodeIssued: "已签发新的注册码",
  siEnrollCodeTitle: "两步验证注册码",
  siEnrollCodeDesc: "用户首次登录并注册身份验证器时，需要与密码一起输入此注册码。请通过与密码不同的渠道交给用户。",
  siEnrollCodeWarn: "此注册码只显示这一次。如果丢失，请签发新的注册码；签发新注册码后旧的将失效。",
  hlPinShort: "此 PIN 设置于仅要求 4 个字符的时期，可能短于 6 个字符。短 PIN 容易被从大量地址猜中：请设置至少 6 个字符的新 PIN。",
  rule_signin_failed: "登录页失败次数过多",
  ruled_signin_failed: "某个主机登录页上失败或被限制的登录超过阈值时告警，不区分客户端地址合并统计。",
  rule_signin_2fa: "登录用户的两步验证",
  ruled_signin_2fa: "登录用户注册身份验证器或使用恢复码登录时告警。",
};
