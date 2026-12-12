import type { HeadersKey } from "../headers.i18n";

export const headersStrings: Record<HeadersKey, string> = {
  secHeaders: "Beveiligingsheaders",
  secHeadersHint: "Voegt browserbeveiligingsheaders toe aan antwoorden. Headers die de applicatie al stuurt, blijven ongewijzigd.",
  shOff: "Uit",
  shBasic: "Basis",
  shStrict: "Strikt",
  shOffDesc: "Antwoorden worden niet gewijzigd.",
  shBasicDesc: "Voegt X-Content-Type-Options, X-Frame-Options (SAMEORIGIN), Referrer-Policy en Permissions-Policy toe en verbergt de X-Powered-By van de backend. Veilig voor de meeste websites.",
  shStrictDesc: "Basis plus een Content Security Policy in rapportagemodus (er wordt niets geblokkeerd) en Cross-Origin-Opener-Policy; cookies van de backend krijgen HttpOnly, SameSite=Lax en Secure (bij HTTPS) waar die ontbreken. Controleer dit eerst als scripts cookies moeten lezen (bijv. CSRF-tokens) of de website aanmelden via een pop-up gebruikt.",
  headersShort: "Headers",
};
