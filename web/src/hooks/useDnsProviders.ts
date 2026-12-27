import { useMemo } from "react";
import { useResource } from "./useResource";

export interface DnsProvider { id: string; name: string; credentials_template: string }

export const FALLBACK_PROVIDERS: DnsProvider[] = [{
  id: "cloudflare", name: "Cloudflare",
  credentials_template: "# Cloudflare API token\ndns_cloudflare_api_token=0123456789abcdef0123456789abcdef01234567",
}];

/** DNS providers from the backend; falls back to a built-in Cloudflare entry when the endpoint is missing/empty. */
export function useDnsProviders(): DnsProvider[] {
  const r = useResource<DnsProvider[]>("/api/acme/dns-providers");
  // The first item preselects the credential template. Keep the same default
  // when the API adds an alphabetically earlier provider.
  return useMemo(() => {
    if (!r.data?.length) return FALLBACK_PROVIDERS;
    const first = r.data.find((provider) => provider.id === "cloudflare");
    if (!first || first === r.data[0]) return r.data;
    return [first, ...r.data.filter((provider) => provider !== first)];
  }, [r.data]);
}
