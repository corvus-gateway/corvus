// Named rule fields: a request header (http.header) or a query / body argument
// (http.query_arg, http.body_arg). Argument names follow the gateway's PHP-style
// normalisation (corvus/args.lua, validate.ArgName): compared in lower case, with
// "." and " " read as "_" and "a[...]" as "a".

/** Fields whose conditions test a named argument. */
export const ARG_FIELDS = ["http.query_arg", "http.body_arg"] as const;
export const isArgField = (f: string) => (ARG_FIELDS as readonly string[]).includes(f);
/** Fields with a name (header or argument). */
export const isNamedField = (f: string) => f === "http.header" || isArgField(f);

/** Argument names the server accepts: 1-128 of letters, digits and _ . - [ ], with a name before any "[". */
export const isArgName = (n: string) => /^[A-Za-z0-9_.[\]-]{1,128}$/.test(n) && argName(n) !== "";

/** The name as the gateway compares it (mirror of validate.ArgName). */
export function argName(n: string): string {
  let s = n.replace(/^ +/, "");
  let rest: string | undefined;
  const b = s.indexOf("[");
  if (b >= 0) {
    if (!s.slice(b + 1).includes("]")) rest = s.slice(b + 1);
    s = s.slice(0, b);
  }
  s = s.replace(/[. ]/g, "_");
  if (rest !== undefined) s += "_" + rest;
  return s.toLowerCase();
}
