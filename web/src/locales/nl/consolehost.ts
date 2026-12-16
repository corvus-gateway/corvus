import type { ConsoleHostKey } from "../consolehost.i18n";

export const consoleHostStrings: Record<ConsoleHostKey, string> = {
  consoleHostTitle: "Je gebruikt de console via deze host",
  consoleHostEdit: "Een verkeerde wijziging kan je op dit adres buitensluiten van de console. Open in dat geval poort 9443 van de server rechtstreeks (https://server-ip:9443).",
  consoleHostDisableTitle: "De host uitschakelen die de console gebruikt?",
  consoleHostDisable: "Zodra deze host is uitgeschakeld, is de console op dit adres niet meer bereikbaar. Controleer eerst of je poort 9443 van de server rechtstreeks kunt openen (https://server-ip:9443).",
  consoleHostDelete: "Je gebruikt de console via deze host. Na het verwijderen is de console op dit adres niet meer bereikbaar. Controleer eerst of je poort 9443 van de server rechtstreeks kunt openen (https://server-ip:9443).",
  consoleHostBadge: "Console",
  disable: "Uitschakelen",
};
