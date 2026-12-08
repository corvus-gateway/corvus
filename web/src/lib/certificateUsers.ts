// Which proxy hosts, redirection hosts and streams use a certificate, kept out of the delete dialog
// so it can be unit tested. Only type imports, so it has no runtime imports and Node tests can load it.
import type { ProxyHost, RedirectionHost, Stream } from "../api";

export function certificateUsers(
  id: number,
  hosts: Pick<ProxyHost, "certificate_id" | "domains">[],
  redirects: Pick<RedirectionHost, "certificate_id" | "domains">[],
  streams: Stream[],
  streamName: (s: Stream) => string,
): string[] {
  return [
    ...hosts.filter((h) => h.certificate_id === id).map((h) => h.domains[0]),
    ...redirects.filter((r) => r.certificate_id === id).map((r) => r.domains[0]),
    ...streams.filter((s) => s.certificate_id === id).map((s) => streamName(s)),
  ];
}
