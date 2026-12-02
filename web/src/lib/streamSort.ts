// Sorting for the Streams page, kept out of the component so it can be unit tested.
export interface StreamSort { key: "incoming" | "forward"; dir: 1 | -1 }

export interface SortableStream {
  incoming_port: number;
  forward_host: string;
  forward_port: number;
}

/** Sorts streams by incoming port (as a number) or by forward host, then forward port. */
export function sortStreams(a: SortableStream, b: SortableStream, s: StreamSort): number {
  if (s.key === "incoming") return (a.incoming_port - b.incoming_port) * s.dir;
  return (a.forward_host.localeCompare(b.forward_host) || a.forward_port - b.forward_port) * s.dir;
}
