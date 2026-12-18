import type { SigninSecKey } from "../signinsec.i18n";

export const signinSecStrings: Record<SigninSecKey, string> = {
  ssoProvisionUnverified: "Create users from unverified emails",
  ssoProvisionUnverifiedDesc: "When on, new users are also created when the identity provider does not send email_verified. With providers that let account owners set any address, this can get around the allowed domains, so leave it off. Settings saved before this option existed have it on, to keep their previous behaviour.",
  siRecoveryLeft: "{n} recovery codes left",
  siEnrollNoCode: "Can enrol without a code · issue an enrolment code",
  siEnrollCodeExpired: "Enrolment code expired",
  siEnrollCodeUntil: "Enrolment code until {date}",
  siIssueEnrollCode: "Issue enrolment code",
  siEnrollCodeIssued: "New enrolment code issued",
  siEnrollCodeTitle: "Two-step enrolment code",
  siEnrollCodeDesc: "The user enters this code along with their password when they first sign in and register an authenticator app. Hand it over separately from the password.",
  siEnrollCodeWarn: "This code is shown only now. If it gets lost, issue a new one; issuing a new code makes the previous one stop working.",
  hlPinShort: "This PIN was set when 4 characters were enough, so it may be shorter than 6. Short PINs are easy to guess from many addresses: set a new PIN of at least 6 characters.",
  rule_signin_failed: "Repeated login page failures",
  ruled_signin_failed: "Alerts when failed or refused sign-ins on one host's login page exceed the threshold, counted across all client addresses.",
  rule_signin_2fa: "Sign-in user two-step sign-in",
  ruled_signin_2fa: "Alerts when a sign-in user registers an authenticator app or signs in with a recovery code.",
};
