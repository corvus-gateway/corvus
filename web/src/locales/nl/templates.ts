import type { TemplatesKey } from "../templates.i18n";

export const templatesStrings: Record<TemplatesKey, string> = {
  fromTemplate: "Toevoegen vanuit sjabloon",
  templatesTitle: "Sjablonen voor virtuele patches",
  templatesDesc: "Regels die bekende CVE's blokkeren totdat je kunt patchen. Pas ze eerst toe als “Loggen”, controleer op fout-positieven en schakel daarna over naar “Blokkeren”.",
  tplSevCritical: "Kritiek", tplSevHigh: "Hoog",
  tplProducts: "Betreft", tplFalsePositives: "Fout-positieven",
  tplExemptList: "Uitgezonderde IP-lijst (beheernetwerk)", tplExemptNone: "Geen uitzondering",
  tplExemptHint: "Dit sjabloon kan je beheernetwerk uitzonderen. Zonder uitzondering geldt de regel voor elk IP-adres.",
  tplApply: "Regel aanmaken", tplCreated: "Regel aangemaakt vanuit sjabloon", tplSelect: "Kies een sjabloon",
  managedRules: "Beheerde regels",
  managedRulesDesc: "Bundel met signaturen voor body-inspectie en sjablonen voor virtuele patches. Alleen nieuwere, geldig ondertekende versies worden toegepast.",
  mrVersion: "Versie", mrSource: "Bron", mrBuiltin: "Ingebouwd", mrInstalled: "Bijgewerkt", mrSignatures: "Signaturen", mrTemplates: "Sjablonen", mrChecked: "Laatste controle",
  mrUrl: "Update-URL", mrUrlHint: "De handtekening wordt opgehaald van hetzelfde adres met .sig erachter (alleen https).",
  mrAuto: "Dagelijks controleren", mrCheckNow: "Nu controleren",
  mrUpload: "Uploaden", mrUploadHint: "Upload voor offline installaties bundle.json en bundle.json.sig.",
  mrBundleFile: "Bundel (bundle.json)", mrSigFile: "Handtekening (bundle.json.sig)",
  mrUploaded: "Regelbundel toegepast", mrUpToDate: "Gecontroleerd (een nieuwere versie wordt toegepast zodra die beschikbaar is)", mrSaved: "Update-instellingen opgeslagen",
};
