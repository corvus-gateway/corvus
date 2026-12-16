import type { StaticPageKey } from "../staticpage.i18n";

export const staticPageStrings: Record<StaticPageKey, string> = {
  spContent: "Inhoud",
  spForward: "Doorsturen naar een dienst",
  spPage: "Een pagina tonen",
  spPageDesc: "De gateway antwoordt zelf met een pagina, zonder backend. Beveiligingsregels, Basic-authenticatie, snelheidslimieten, HTTPS, het toegangslog en de statistieken blijven gelden; eigen locaties blijven doorsturen naar hun backends.",
  spTemplate: "Sjabloon",
  spTplParked: "Geparkeerd domein",
  spTplComingSoon: "Binnenkort beschikbaar",
  spTplMaintenance: "Onderhoud",
  spTplCustom: "Eigen HTML",
  spStatus: "HTTP-status",
  spStatusHint: "Bij onderhoud is 503 gebruikelijk: zoekmachines komen later terug in plaats van de pagina te indexeren. Andere antwoorden dan 200 worden nooit gecachet.",
  spTitle: "Titel",
  spMessage: "Bericht",
  spTextHint: "Laat leeg voor de standaardtekst in de browsertaal van de bezoeker. Je tekst wordt getoond zoals ingevoerd (zonder HTML).",
  spHtmlHint: "Wordt precies zo geleverd als ingevoerd. Neem afbeeldingen en CSS op in de pagina of laad ze van een andere website.",
  spPreviewHint: "Voorbeeld in de taal van de console; bezoekers zien de standaardteksten in hun browsertaal.",
  spPreviewFailed: "Het voorbeeld kon niet worden getoond",
  spListPage: "Pagina: {name}",
  spHtmlNotLoaded: "De HTML van de pagina kon niet worden geladen. Die blijft zoals opgeslagen, tenzij je hier nieuwe HTML invoert.",
};
