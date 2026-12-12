import type { PagesKey } from "../pages.i18n";

export const pagesStrings: Record<PagesKey, string> = {
  navPages: "Blokkeer- en foutpagina's",
  pagesDesc: "Pas de pagina aan die verschijnt wanneer een beveiligingsregel, blokkade of blokkering van aanvalspatronen een verzoek weigert, en de pagina die verschijnt wanneer een backend niet bereikbaar is (502/503/504). Opslaan rolt direct uit naar de gateway.",
  blockPage: "Blokkeerpagina", errorPage: "Foutpagina",
  blockPageDesc: "Wordt getoond wanneer een verzoek wordt geweigerd door een beveiligingsregel, een automatische of handmatige blokkade, of de blokkering van aanvalspatronen.",
  errorPageDesc: "Wordt getoond wanneer de backend van een proxyhost niet antwoordt (verbinding geweigerd, time-out) of een ongeldig antwoord stuurt. Foutantwoorden van de backend zelf worden ongewijzigd doorgegeven.",
  pageCustom: "Aangepast", pageBuiltin: "Ingebouwd",
  pageHtml: "HTML", pageBytes: "{n} / {max} KB", pageTooLarge: "De pagina is te groot (max. {max} KB)",
  pagePlaceholders: "Placeholders",
  pagePlaceholdersHint: "Worden bij het leveren vervangen door de werkelijke waarden. Waarden worden HTML-geëscaped.",
  pageVarStatus: "Statuscode", pageVarRid: "Verzoek-ID", pageVarHost: "Opgevraagde website (host)", pageVarIp: "IP van de bezoeker", pageVarTime: "Tijd",
  pagePreview: "Voorbeeld", pagePreviewHint: "Weergegeven met voorbeeldwaarden. In het voorbeeld worden geen scripts uitgevoerd (ook niet de automatische vertaling van de ingebouwde pagina's).",
  pageReset: "Standaard herstellen", pageResetTitle: "De ingebouwde pagina herstellen?",
  pageResetDesc: "De aangepaste pagina wordt verwijderd en de ingebouwde pagina wordt direct uitgerold.", pageResetDone: "Ingebouwde pagina hersteld",
  unknownHosts: "Onbekende hosts",
  unknownHostsDesc: "Wat Corvus antwoordt op een HTTP-verzoek voor een hostnaam die door geen enkele proxy- of doorverwijzingshost wordt bediend. HTTPS-verbindingen voor zulke namen worden altijd tijdens de TLS-handshake geweigerd.",
  unknownMode: "Antwoorden met",
  unknownNotFound: "Pagina “Niet gevonden” (404)", unknownClose: "Verbinding sluiten", unknownRedirect: "Doorverwijzen naar een URL",
  unknownRedirectUrl: "Doorverwijzings-URL",
  unknownRedirectHint: "Een volledige URL die begint met http:// of https://. Beantwoord met 302; het opgevraagde pad wordt niet toegevoegd.",
  importUnknownHosts: "De standaardsite-instelling van NPM toepassen op onbekende hosts: {mode}",
};
