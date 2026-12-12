import type { CertReplaceKey } from "../certreplace.i18n";

export const certReplaceStrings: Record<CertReplaceKey, string> = {
  replaceCertAction: "Vervangen",
  replaceCertTitle: "Certificaat vervangen",
  replaceCertDesc: "Plak het vernieuwde certificaat en de privésleutel. Het certificaat behoudt zijn ID en hostkoppelingen; de hosts die het gebruiken, worden opnieuw uitgerold.",
  certReplaced: "Certificaat vervangen",
  renewFailed: "Vernieuwen mislukt",
  renewFailedTip: "Vernieuwen mislukt; het huidige certificaat wordt gebruikt totdat het verloopt. Fout: {e}",
};
