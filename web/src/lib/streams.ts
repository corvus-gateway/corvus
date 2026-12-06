// TCP/UDP forwarding of a stream: the protocol choice of the edit sheet.
import type { Stream } from "../api";

export type Proto = "tcp" | "udp" | "both";

export const protoOf = (s: Pick<Stream, "tcp_forwarding" | "udp_forwarding">): Proto =>
  (s.tcp_forwarding && s.udp_forwarding ? "both" : s.udp_forwarding ? "udp" : "tcp");

export const protoLabel = (s: Pick<Stream, "tcp_forwarding" | "udp_forwarding">) =>
  [s.tcp_forwarding && "TCP", s.udp_forwarding && "UDP"].filter(Boolean).join(" + ");

/** The fields set when the user picks a protocol. UDP clears the certificate and the PROXY
 *  protocol settings, because TLS and the PROXY protocol only work over TCP. */
export function protoFields(p: Proto): Partial<Pick<Stream,
  "tcp_forwarding" | "udp_forwarding" | "certificate_id" | "proxy_protocol_in" | "proxy_protocol_out">> {
  return {
    tcp_forwarding: p !== "udp",
    udp_forwarding: p !== "tcp",
    ...(p === "udp" ? { certificate_id: null, proxy_protocol_in: false, proxy_protocol_out: false } : {}),
  };
}
