import type { BackendTlsKey } from "../backendtls.i18n";

export const backendTlsStrings: Record<BackendTlsKey, string> = {
  btVerify: "Verify the backend certificate",
  btVerifyDesc: "Requests are sent to an HTTPS backend only when its certificate is issued by a trusted CA and matches the name. If the check fails, nothing is sent (no cookies, no Authorization header) and the visitor gets a 502.",
  btOffWarnTitle: "The backend certificate is not verified",
  btOffWarn: "The connection to the backend is encrypted, but the gateway does not check that it is talking to the real backend. Leave this off only when you trust the network between the gateway and the backend. For a self-signed certificate it is safer to turn verification on and paste that certificate (or your private CA) below.",
  btName: "Certificate name",
  btNameHint: "The name the certificate must be issued for (also sent as SNI). Empty: the forward host. Enter it when the forward host is an IP address or an internal name the certificate does not carry.",
  btCa: "Trusted CA certificate (PEM)",
  btCaHint: "Empty: public CAs (the system bundle). Paste a private CA or the backend's self-signed certificate and this host trusts only that.",
  ccCertificateTitle: "Certificate not trusted",
  ccCertificateHint: "The backend answers with TLS, but its certificate is not trusted or is issued for another name. Check the certificate name, or paste your private CA or the self-signed certificate under “Trusted CA certificate”. If you trust the network, you can turn verification off for this host.",
};
