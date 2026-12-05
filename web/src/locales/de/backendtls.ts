import type { BackendTlsKey } from "../backendtls.i18n";

export const backendTlsStrings: Record<BackendTlsKey, string> = {
  btVerify: "Backend-Zertifikat verifizieren",
  btVerifyDesc: "Anfragen an ein HTTPS-Backend werden nur gesendet, wenn dessen Zertifikat von einer vertrauenswürdigen CA ausgestellt ist und zum Namen passt. Schlägt die Prüfung fehl, wird nichts gesendet (keine Cookies, kein Authorization-Header) und der Besucher erhält einen 502.",
  btOffWarnTitle: "Das Backend-Zertifikat wird nicht verifiziert",
  btOffWarn: "Die Verbindung zum Backend ist verschlüsselt, aber das Gateway prüft nicht, ob es wirklich mit dem echten Backend spricht. Lassen Sie das nur aus, wenn Sie dem Netzwerk zwischen Gateway und Backend vertrauen. Bei einem selbstsignierten Zertifikat ist es sicherer, die Verifizierung einzuschalten und dieses Zertifikat (oder Ihre private CA) unten einzufügen.",
  btName: "Zertifikatsname",
  btNameHint: "Der Name, für den das Zertifikat ausgestellt sein muss (wird auch als SNI gesendet). Leer: der Weiterleitungshost. Tragen Sie ihn ein, wenn der Weiterleitungshost eine IP-Adresse oder ein interner Name ist, den das Zertifikat nicht enthält.",
  btCa: "Vertrauenswürdige CA-Zertifikate (PEM)",
  btCaHint: "Leer: öffentliche CAs (das System-Bundle). Fügen Sie eine private CA oder das selbstsignierte Zertifikat des Backends ein, dann vertraut dieser Host nur diesem.",
  ccCertificateTitle: "Zertifikat nicht vertrauenswürdig",
  ccCertificateHint: "Das Backend antwortet mit TLS, aber sein Zertifikat ist nicht vertrauenswürdig oder für einen anderen Namen ausgestellt. Prüfen Sie den Zertifikatsnamen oder fügen Sie Ihre private CA bzw. das selbstsignierte Zertifikat unter „Vertrauenswürdige CA-Zertifikate“ ein. Wenn Sie dem Netzwerk vertrauen, können Sie die Verifizierung für diesen Host deaktivieren.",
};
