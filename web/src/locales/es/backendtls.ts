import type { BackendTlsKey } from "../backendtls.i18n";

export const backendTlsStrings: Record<BackendTlsKey, string> = {
  btVerify: "Verificar el certificado del backend",
  btVerifyDesc: "Las solicitudes a un backend HTTPS solo se envían cuando su certificado lo emite una CA de confianza y coincide con el nombre. Si la comprobación falla, no se envía nada (ni cookies ni cabecera Authorization) y el visitante recibe un 502.",
  btOffWarnTitle: "El certificado del backend no se verifica",
  btOffWarn: "La conexión con el backend está cifrada, pero el gateway no comprueba que esté hablando con el backend real. Déjelo desactivado solo si confía en la red entre el gateway y el backend. Con un certificado autofirmado es más seguro activar la verificación y pegar ese certificado (o su CA privada) abajo.",
  btName: "Nombre del certificado",
  btNameHint: "El nombre para el que debe estar emitido el certificado (también se envía como SNI). Vacío: el host de destino. Introdúzcalo cuando el host de destino sea una dirección IP o un nombre interno que el certificado no incluya.",
  btCa: "Certificado de CA de confianza (PEM)",
  btCaHint: "Vacío: CA públicas (el paquete del sistema). Pegue una CA privada o el certificado autofirmado del backend y este host confiará solo en él.",
  ccCertificateTitle: "Certificado que no es de confianza",
  ccCertificateHint: "El backend responde con TLS, pero su certificado no es de confianza o está emitido para otro nombre. Revise el nombre del certificado o pegue su CA privada o el certificado autofirmado en «Certificado de CA de confianza». Si confía en la red, puede desactivar la verificación para este host.",
};
