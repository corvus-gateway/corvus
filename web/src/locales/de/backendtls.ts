import type { BackendTlsKey } from "../backendtls.i18n";

export const backendTlsStrings: Record<BackendTlsKey, string> = {
  btVerify: "Backend-Zertifikat prüfen",
  btVerifyDesc: "Anfragen werden nur an ein HTTPS-Backend gesendet, wenn dessen Zertifikat von einer vertrauenswürdigen CA ausgestellt wurde und zum Namen passt. Schlägt die Prüfung fehl, wird nichts gesendet (keine Cookies, kein Authorization-Header) und der Besucher erhält 502.",
  btOffWarnTitle: "Das Backend-Zertifikat wird nicht geprüft",
  btOffWarn: "Die Verbindung zum Backend ist verschlüsselt, aber das Gateway prüft nicht, ob es mit dem echten Backend spricht. Lassen Sie dies nur aus, wenn Sie dem Netzwerk zwischen Gateway und Backend vertrauen. Bei einem selbstsignierten Zertifikat ist es sicherer, die Prüfung einzuschalten und das Zertifikat (oder Ihre private CA) unten einzufügen.",
  btName: "Zertifikatsname",
  btNameHint: "Der Name, den das Zertifikat tragen muss (wird auch als SNI gesendet). Leer: der Weiterleitungshost. Geben Sie ihn an, wenn der Weiterleitungshost eine IP-Adresse oder ein interner Name ist, der nicht im Zertifikat steht.",
  btCa: "Vertrauenswürdiges CA-Zertifikat (PEM)",
  btCaHint: "Leer: öffentliche CAs (Systembündel). Fügen Sie eine private CA oder das selbstsignierte Zertifikat des Backends ein; dieser Host vertraut dann nur diesem.",
  ccCertificateTitle: "Zertifikat nicht vertrauenswürdig",
  ccCertificateHint: "Das Backend antwortet mit TLS, aber sein Zertifikat ist nicht vertrauenswürdig oder für einen anderen Namen ausgestellt. Prüfen Sie den Zertifikatsnamen oder fügen Sie Ihre private CA bzw. das selbstsignierte Zertifikat unter „Vertrauenswürdiges CA-Zertifikat“ ein. Wenn Sie dem Netzwerk vertrauen, können Sie die Prüfung für diesen Host ausschalten.",
};
