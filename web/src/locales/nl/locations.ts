import type { LocationsKey } from "../locations.i18n";

export const locationsStrings: Record<LocationsKey, string> = {
  secLocations: "Eigen locaties",
  locationsDesc: "Stuurt paden naar een andere upstream. Elke locatie behoudt de beveiliging van de host (beveiligingsregels, snelheidslimiet, Basic-authenticatie, wachtrij). Een locatie / vervangt het doorstuurdoel.",
  locationsCount: "{n} locaties",
  locationOne: "1 locatie",
  addLocation: "Locatie toevoegen",
  locPath: "Pad",
  locForwardPath: "Doorstuurpad",
  locForwardPathHint: "Optioneel. Vervangt bij het doorsturen het overeenkomende pad (bijv. /api/ → /v2/). Laat beide eindigen op / of geen van beide.",
  locAdvanced: "Geavanceerde configuratie (alleen directives, beheerders)",
};
