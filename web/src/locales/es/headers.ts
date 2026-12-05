import type { HeadersKey } from "../headers.i18n";

export const headersStrings: Record<HeadersKey, string> = {
  secHeaders: "Cabeceras de seguridad",
  secHeadersHint: "Añade cabeceras de seguridad del navegador a las respuestas. Las cabeceras que la aplicación ya envía se mantienen.",
  shOff: "Desactivado",
  shBasic: "Básico",
  shStrict: "Estricto",
  shOffDesc: "Las respuestas no se modifican.",
  shBasicDesc: "Añade X-Content-Type-Options, X-Frame-Options (SAMEORIGIN), Referrer-Policy y Permissions-Policy, y oculta el X-Powered-By del backend. Seguro para la mayoría de los sitios.",
  shStrictDesc: "Lo mismo que Básico, más una Content Security Policy solo de informe (no bloquea nada) y Cross-Origin-Opener-Policy; las cookies del backend reciben HttpOnly, SameSite=Lax y Secure (en HTTPS) si faltan. Compruébelo antes si los scripts necesitan leer cookies (p. ej., tokens CSRF) o si el sitio inicia sesión en una ventana emergente.",
  headersShort: "Cabeceras",
};
