import type { SigninSecKey } from "../signinsec.i18n";

export const signinSecStrings: Record<SigninSecKey, string> = {
  ssoProvisionUnverified: "Crear usuarios con correos no verificados",
  ssoProvisionUnverifiedDesc: "Si se activa, también se crean usuarios nuevos cuando el proveedor de identidad no envía email_verified. Con proveedores que permiten a los titulares elegir cualquier dirección, esto puede eludir los dominios permitidos, así que déjelo desactivado. Los ajustes guardados antes de que existiera esta opción la tienen activada para conservar su comportamiento anterior.",
  siRecoveryLeft: "Quedan {n} códigos de recuperación",
  siEnrollNoCode: "Se puede configurar sin código · emita un código de registro",
  siEnrollCodeExpired: "Código de registro caducado",
  siEnrollCodeUntil: "Código de registro hasta {date}",
  siIssueEnrollCode: "Emitir código de registro",
  siEnrollCodeIssued: "Se emitió un nuevo código de registro",
  siEnrollCodeTitle: "Código de registro de la verificación en dos pasos",
  siEnrollCodeDesc: "El usuario introduce este código junto con su contraseña la primera vez que inicia sesión y registra una aplicación de autenticación. Entrégueselo por una vía distinta de la contraseña.",
  siEnrollCodeWarn: "Este código solo se muestra ahora. Si se pierde, emita uno nuevo; al emitir uno nuevo, el anterior deja de funcionar.",
  hlPinShort: "Este PIN se estableció cuando bastaban 4 caracteres, así que puede tener menos de 6. Los PIN cortos son fáciles de adivinar desde muchas direcciones: establezca uno nuevo de al menos 6 caracteres.",
  rule_signin_failed: "Fallos repetidos en la página de acceso",
  ruled_signin_failed: "Alerta cuando los inicios de sesión fallidos o rechazados en la página de acceso de un host superan el umbral, contados entre todas las direcciones de cliente.",
  rule_signin_2fa: "Verificación en dos pasos de usuarios de acceso",
  ruled_signin_2fa: "Alerta cuando un usuario de acceso registra una aplicación de autenticación o inicia sesión con un código de recuperación.",
};
