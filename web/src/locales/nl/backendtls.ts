import type { BackendTlsKey } from "../backendtls.i18n";

export const backendTlsStrings: Record<BackendTlsKey, string> = {
  btVerify: "Certificaat van de backend verifiëren",
  btVerifyDesc: "Verzoeken worden alleen naar een HTTPS-backend gestuurd als het certificaat is uitgegeven door een vertrouwde CA en bij de naam past. Mislukt de controle, dan wordt er niets verstuurd (geen cookies, geen Authorization-header) en krijgt de bezoeker een 502.",
  btOffWarnTitle: "Het certificaat van de backend wordt niet geverifieerd",
  btOffWarn: "De verbinding met de backend is versleuteld, maar de gateway controleert niet of hij met de echte backend praat. Laat dit alleen uit als je het netwerk tussen de gateway en de backend vertrouwt. Bij een zelfondertekend certificaat is het veiliger om verificatie in te schakelen en dat certificaat (of je eigen CA) hieronder te plakken.",
  btName: "Certificaatnaam",
  btNameHint: "De naam waarvoor het certificaat moet zijn uitgegeven (wordt ook als SNI verstuurd). Leeg: de doorstuurhost. Vul dit in als de doorstuurhost een IP-adres is of een interne naam die niet in het certificaat staat.",
  btCa: "Vertrouwd CA-certificaat (PEM)",
  btCaHint: "Leeg: publieke CA's (de systeembundel). Plak een eigen CA of het zelfondertekende certificaat van de backend; deze host vertrouwt dan alleen dat certificaat.",
  ccCertificateTitle: "Certificaat niet vertrouwd",
  ccCertificateHint: "De backend antwoordt met TLS, maar het certificaat wordt niet vertrouwd of is uitgegeven voor een andere naam. Controleer de certificaatnaam, of plak je eigen CA of het zelfondertekende certificaat onder “Vertrouwd CA-certificaat”. Als je het netwerk vertrouwt, kun je de verificatie voor deze host uitschakelen.",
};
