import type { LimitsKey } from "../limits.i18n";

export const limitsStrings: Record<LimitsKey, string> = {
  maxUpload: "Tamaño máximo de subida",
  maxUploadHint: "Vacío: 100 MB por defecto. 0: sin límite.",
  upstreamTimeout: "Tiempo de espera del upstream",
  upstreamTimeoutHint: "Cuánto esperar a que el backend responda o acepte la solicitud. Vacío: valor por defecto (60 s; WebSocket, 1 h).",
  gzip: "Compresión",
  gzipDesc: "Comprimir las respuestas de texto (HTML, CSS, JS, JSON, …) con gzip, Brotli o Zstandard, según lo que admita el navegador.",
};
