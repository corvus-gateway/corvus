// TCP/UDP forwarding of a stream: the protocol choice of the edit sheet and TLS badge state.
import type { Certificate, Stream } from "../api";

export type Proto = "tcp" | "udp" | "both";

export type StreamCertBadge =
  | { tone: "ok" | "info"; text: string }
  | { tone: "danger"; text: string; tip: string; ariaLabel: string };

/** Badge state for a stream's TLS certificate: error shows a danger badge with the reason
 *  in a tooltip, while pending and valid keep their existing info/ok badges. */
export function streamCertBadge(
  cert: Pick<Certificate, "name" | "status" | "last_error"> | undefined,
  errorLabel: string,
): StreamCertBadge | null {
  if (!cert) return null;
  if (cert.status === "error") {
    const why = cert.last_error || errorLabel;
    const text = `${cert.name} · ${errorLabel}`;
    return { tone: "danger", text, tip: why, ariaLabel: `${text}: ${why}` };
  }
  return { tone: cert.status === "pending" ? "info" : "ok", text: cert.name };
}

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

/** The "Apply IP bans" switch is the inverse of the stored ignore_bans flag. */
export const appliesBans = (s: Pick<Stream, "ignore_bans">): boolean => !s.ignore_bans;
export const banFields = (apply: boolean): Pick<Stream, "ignore_bans"> => ({ ignore_bans: !apply });
