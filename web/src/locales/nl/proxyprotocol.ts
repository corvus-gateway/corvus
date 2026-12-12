import type { ProxyProtocolKey } from "../proxyprotocol.i18n";

export const proxyProtocolStrings: Record<ProxyProtocolKey, string> = {
  ppTitle: "PROXY protocol accepteren",
  ppDesc: "Schakel dit in als een TCP-tunnel of load balancer (FRP, HAProxy) het client-IP doorgeeft in een PROXY protocol-header (v1/v2). Poort 80/443 blijft ongewijzigd; aparte poorten accepteren de header.",
  ppHttpPort: "HTTP-poort",
  ppHttpsPort: "HTTPS-poort",
  ppPortInvalid: "Voer een poort tussen 1 en 65535 in.",
  ppTrusted: "Vertrouwde PROXY protocol-bronnen",
  ppTrustedHint: "Adressen van de tunnels of load balancers die de header sturen. Alleen verbindingen vanaf deze adressen gebruiken het client-IP uit de header. Los van de vertrouwde proxy's hierboven: voeg de tunnel daar niet toe.",
  ppHint: "Richt de tunnel op deze poorten en publiceer ze in docker-compose. Draait de tunnel op dezelfde host, publiceer ze dan alleen op loopback (bijv. '127.0.0.1:8443:8443'); sta anders met een firewall alleen het adres van de tunnel toe.",
};
