import type { BackendTlsKey } from "../backendtls.i18n";

export const backendTlsStrings: Record<BackendTlsKey, string> = {
  btVerify: "Vérifier le certificat du backend",
  btVerifyDesc: "Les requêtes ne sont envoyées à un backend HTTPS que si son certificat est émis par une autorité de certification de confiance et correspond au nom. Si la vérification échoue, rien n'est envoyé (ni cookies ni en-tête Authorization) et le visiteur reçoit une erreur 502.",
  btOffWarnTitle: "Le certificat du backend n'est pas vérifié",
  btOffWarn: "La connexion au backend est chiffrée, mais la passerelle ne vérifie pas qu'elle parle au vrai backend. Ne laissez cette option désactivée que si vous faites confiance au réseau entre la passerelle et le backend. Pour un certificat auto-signé, il est plus sûr d'activer la vérification et de coller ce certificat (ou votre autorité privée) ci-dessous.",
  btName: "Nom du certificat",
  btNameHint: "Le nom que le certificat doit porter (également envoyé comme SNI). Vide : l'hôte de transfert. À renseigner lorsque l'hôte de transfert est une adresse IP ou un nom interne absent du certificat.",
  btCa: "Certificat d'AC de confiance (PEM)",
  btCaHint: "Vide : AC publiques (le faisceau système). Collez une autorité privée ou le certificat auto-signé du backend ; cet hôte ne fera alors confiance qu'à celui-ci.",
  ccCertificateTitle: "Certificat non fiable",
  ccCertificateHint: "Le backend répond en TLS, mais son certificat n'est pas fiable ou est émis pour un autre nom. Vérifiez le nom du certificat, ou collez votre autorité privée ou le certificat auto-signé sous « Certificat d'AC de confiance ». Si vous faites confiance au réseau, vous pouvez désactiver la vérification pour cet hôte.",
};
