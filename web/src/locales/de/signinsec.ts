import type { SigninSecKey } from "../signinsec.i18n";

export const signinSecStrings: Record<SigninSecKey, string> = {
  ssoProvisionUnverified: "Benutzer auch aus nicht bestätigten E-Mail-Adressen anlegen",
  ssoProvisionUnverifiedDesc: "Wenn aktiviert, werden neue Benutzer auch angelegt, wenn der Identitätsanbieter kein email_verified sendet. Bei Anbietern, bei denen Kontoinhaber jede Adresse eintragen können, lässt sich so die Domänenbeschränkung umgehen; lassen Sie es daher aus. Einstellungen, die gespeichert wurden, bevor es diese Option gab, haben sie aktiviert, damit sich nichts ändert.",
  siRecoveryLeft: "Noch {n} Wiederherstellungscodes",
  siEnrollNoCode: "Einrichtung ohne Code möglich · Registrierungscode ausstellen",
  siEnrollCodeExpired: "Registrierungscode abgelaufen",
  siEnrollCodeUntil: "Registrierungscode bis {date}",
  siIssueEnrollCode: "Registrierungscode ausstellen",
  siEnrollCodeIssued: "Neuer Registrierungscode ausgestellt",
  siEnrollCodeTitle: "Registrierungscode für die Zwei-Schritt-Anmeldung",
  siEnrollCodeDesc: "Der Benutzer gibt diesen Code zusammen mit seinem Passwort ein, wenn er sich zum ersten Mal anmeldet und eine Authenticator-App einrichtet. Geben Sie ihn getrennt vom Passwort weiter.",
  siEnrollCodeWarn: "Dieser Code wird nur jetzt angezeigt. Geht er verloren, stellen Sie einen neuen aus; ein neuer Code macht den bisherigen ungültig.",
  hlPinShort: "Diese PIN wurde festgelegt, als 4 Zeichen genügten, und kann daher kürzer als 6 Zeichen sein. Kurze PINs lassen sich von vielen Adressen aus leicht erraten: Legen Sie eine neue PIN mit mindestens 6 Zeichen fest.",
  rule_signin_failed: "Wiederholte Fehlschläge auf der Anmeldeseite",
  ruled_signin_failed: "Warnt, wenn fehlgeschlagene oder abgewiesene Anmeldungen auf der Anmeldeseite eines Hosts den Schwellenwert überschreiten, gezählt über alle Client-Adressen.",
  rule_signin_2fa: "Zwei-Schritt-Anmeldung von Anmeldebenutzern",
  ruled_signin_2fa: "Warnt, wenn ein Anmeldebenutzer eine Authenticator-App einrichtet oder sich mit einem Wiederherstellungscode anmeldet.",
};
