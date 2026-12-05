import type { ProxyProtocolKey } from "../proxyprotocol.i18n";

export const proxyProtocolStrings: Record<ProxyProtocolKey, string> = {
  ppTitle: "Aceptar PROXY protocol",
  ppDesc: "Actívelo cuando un túnel TCP o un balanceador de carga (FRP, HAProxy) pase la IP del cliente en una cabecera PROXY protocol (v1/v2). Los puertos 80/443 no cambian; la cabecera se acepta en puertos aparte.",
  ppHttpPort: "Puerto HTTP",
  ppHttpsPort: "Puerto HTTPS",
  ppPortInvalid: "Introduzca un puerto entre 1 y 65535.",
  ppTrusted: "Orígenes de PROXY protocol de confianza",
  ppTrustedHint: "Direcciones de los túneles o balanceadores que envían la cabecera. Solo en las conexiones desde ellas se usa la IP del cliente que trae la cabecera. Es una lista distinta de la de proxies de confianza de arriba: no añada allí el túnel.",
  ppHint: "Apunte el túnel a estos puertos y publíquelos en docker-compose. Si el túnel está en el mismo host, publíquelos solo en loopback (p. ej., '127.0.0.1:8443:8443'); si no, permita solo la dirección del túnel con un cortafuegos.",
};
