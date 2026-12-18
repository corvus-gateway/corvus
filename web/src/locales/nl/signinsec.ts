import type { SigninSecKey } from "../signinsec.i18n";

export const signinSecStrings: Record<SigninSecKey, string> = {
  ssoProvisionUnverified: "Gebruikers aanmaken met niet-geverifieerde e-mailadressen",
  ssoProvisionUnverifiedDesc: "Als dit aan staat, worden nieuwe gebruikers ook aangemaakt wanneer de identiteitsprovider geen email_verified meestuurt. Bij providers waar accounthouders elk adres kunnen kiezen, kan zo de beperking op toegestane domeinen worden omzeild; laat het daarom uit. Instellingen die zijn opgeslagen voordat deze optie bestond, hebben haar aan staan zodat ze zich blijven gedragen als voorheen.",
  siRecoveryLeft: "Nog {n} herstelcodes",
  siEnrollNoCode: "Instellen zonder code mogelijk · geef een registratiecode uit",
  siEnrollCodeExpired: "Registratiecode verlopen",
  siEnrollCodeUntil: "Registratiecode tot {date}",
  siIssueEnrollCode: "Registratiecode uitgeven",
  siEnrollCodeIssued: "Nieuwe registratiecode uitgegeven",
  siEnrollCodeTitle: "Registratiecode voor tweestapsverificatie",
  siEnrollCodeDesc: "De gebruiker voert deze code samen met het wachtwoord in bij de eerste aanmelding, wanneer een authenticator-app wordt geregistreerd. Geef de code apart van het wachtwoord door.",
  siEnrollCodeWarn: "Deze code wordt alleen nu getoond. Raakt hij kwijt, geef dan een nieuwe uit; een nieuwe code maakt de vorige ongeldig.",
  hlPinShort: "Deze pincode is ingesteld toen 4 tekens genoeg waren en kan dus korter zijn dan 6. Korte pincodes zijn vanaf veel adressen makkelijk te raden: stel een nieuwe pincode van minstens 6 tekens in.",
  rule_signin_failed: "Herhaalde mislukte aanmeldingen op de aanmeldpagina",
  ruled_signin_failed: "Meldt wanneer mislukte of geweigerde aanmeldingen op de aanmeldpagina van een host de drempel overschrijden, opgeteld over alle clientadressen.",
  rule_signin_2fa: "Tweestapsverificatie van aanmeldgebruikers",
  ruled_signin_2fa: "Meldt wanneer een aanmeldgebruiker een authenticator-app registreert of zich aanmeldt met een herstelcode.",
};
