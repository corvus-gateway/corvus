import type { SigninSecKey } from "../signinsec.i18n";

export const signinSecStrings: Record<SigninSecKey, string> = {
  ssoProvisionUnverified: "Créer des utilisateurs à partir d'e-mails non vérifiés",
  ssoProvisionUnverifiedDesc: "Activé, de nouveaux utilisateurs sont aussi créés quand le fournisseur d'identité n'envoie pas email_verified. Avec un fournisseur qui laisse les titulaires choisir n'importe quelle adresse, cela permet de contourner les domaines autorisés ; laissez-le désactivé. Les réglages enregistrés avant l'existence de cette option l'ont activée, pour garder leur comportement précédent.",
  siRecoveryLeft: "{n} codes de récupération restants",
  siEnrollNoCode: "Configuration possible sans code · émettez un code d'enregistrement",
  siEnrollCodeExpired: "Code d'enregistrement expiré",
  siEnrollCodeUntil: "Code d'enregistrement jusqu'au {date}",
  siIssueEnrollCode: "Émettre un code d'enregistrement",
  siEnrollCodeIssued: "Nouveau code d'enregistrement émis",
  siEnrollCodeTitle: "Code d'enregistrement de la connexion en deux étapes",
  siEnrollCodeDesc: "L'utilisateur saisit ce code avec son mot de passe lors de sa première connexion, quand il enregistre une application d'authentification. Transmettez-le séparément du mot de passe.",
  siEnrollCodeWarn: "Ce code n'est affiché que maintenant. S'il est perdu, émettez-en un nouveau ; un nouveau code rend le précédent inutilisable.",
  hlPinShort: "Ce PIN a été défini quand 4 caractères suffisaient : il peut donc en compter moins de 6. Un PIN court se devine facilement depuis de nombreuses adresses : définissez un nouveau PIN d'au moins 6 caractères.",
  rule_signin_failed: "Échecs répétés sur la page de connexion",
  ruled_signin_failed: "Alerte quand les connexions échouées ou refusées sur la page de connexion d'un hôte dépassent le seuil, toutes adresses clientes confondues.",
  rule_signin_2fa: "Connexion en deux étapes des utilisateurs de connexion",
  ruled_signin_2fa: "Alerte quand un utilisateur de connexion enregistre une application d'authentification ou se connecte avec un code de récupération.",
};
