import type { SigninSecKey } from "../signinsec.i18n";

export const signinSecStrings: Record<SigninSecKey, string> = {
  ssoProvisionUnverified: "Create users from unverified emails",
  ssoProvisionUnverifiedDesc: "When on, new users are also created when the identity provider does not send email_verified. With providers that let account owners set any address, this can get around the allowed domains, so leave it off. Settings saved before this option existed have it on, to keep their previous behaviour.",
};
