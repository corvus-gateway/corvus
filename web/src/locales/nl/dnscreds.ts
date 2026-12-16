import type { DnsCredsKey } from "../dnscreds.i18n";

export const dnsCredsStrings: Record<DnsCredsKey, string> = {
  dnsCredsTitle: "DNS-inloggegevens",
  dnsCredsDesc: "API-tokens van DNS-providers voor DNS-01-certificaten. Eenmaal opgeslagen worden ze gedeeld door certificaten en hun vernieuwingen. Geheimen worden versleuteld opgeslagen en nooit meer getoond.",
  dnsCredsEmpty: "Nog geen opgeslagen inloggegevens. Inloggegevens die je invoert bij het aanvragen van een DNS-01-certificaat, worden hier opgeslagen.",
  dnsCredAdd: "Inloggegevens toevoegen",
  dnsCredAddDesc: "Sla een DNS-provider en API-token één keer op en kies ze daarna gewoon bij het aanvragen van DNS-01-certificaten.",
  dnsCredUsedBy: "Certificaten",
  dnsCredSelect: "DNS-inloggegevens",
  dnsCredNew: "Nieuwe inloggegevens invoeren",
  dnsCredName: "Naam van de inloggegevens",
  dnsCredNameHint: "Worden onder deze naam opgeslagen, zodat het volgende certificaat ze kan kiezen. Laat leeg voor een automatische naam.",
  dnsCredReplace: "Geheim vervangen",
  dnsCredReplaceDesc: "Voer de nieuwe inloggegevens in. Certificaten die ze gebruiken, gebruiken de nieuwe vanaf hun volgende vernieuwing; er wordt nu niets opnieuw uitgegeven.",
  dnsCredRename: "Naam wijzigen",
  dnsCredSaved: "Inloggegevens opgeslagen",
  dnsCredDeleted: "Inloggegevens verwijderd",
  dnsCredDeleteTitle: "DNS-inloggegevens verwijderen?",
  dnsCredDeleteDesc: "Het opgeslagen geheim wordt verwijderd. Dit kan niet ongedaan worden gemaakt.",
  dnsCredInUse: "In gebruik door certificaten en kan daarom niet worden verwijderd",
};
