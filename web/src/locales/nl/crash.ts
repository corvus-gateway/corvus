import type { CrashKey } from "../crash.i18n";

export const crashStrings: Record<CrashKey, string> = {
  crashTitle: "Deze pagina kon niet worden weergegeven",
  crashDesc: "Er ging iets mis bij het opbouwen van deze pagina. De andere menu's werken nog. Gebeurt het na het herladen opnieuw, meld dan de onderstaande details.",
  crashUpdated: "De console is bijgewerkt naar een nieuwe versie. Herlaad de pagina om verder te gaan.",
  crashReload: "Herladen",
  serverDownTitle: "Server niet bereikbaar",
  serverDownDesc: "Corvus wordt mogelijk opnieuw gestart, of de netwerkverbinding is verbroken. Deze pagina gaat vanzelf verder zodra de server weer bereikbaar is.",
  serverDownRetry: "Nu opnieuw proberen",
};
