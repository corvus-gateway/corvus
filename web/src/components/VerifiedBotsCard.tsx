import { AlertTriangle, BadgeCheck } from "lucide-react";
import { api, type BotsStatus } from "../api";
import { useResource } from "../hooks/useResource";
import { useI18n } from "../i18n";
import { useCan } from "../lib/rbac";
import { fmtDateTime, fmtNum } from "../lib/utils";
import { ErrorBox, useSubmit } from "./common";
import { Callout, Card, TableSkeleton } from "./ui/display";
import { SwitchRow } from "./ui/form";
import { Table, THead, Td, Th, Tr } from "./ui/table";

// Verified bots (ADR-011): the network list built into this version, how old it is, and
// the global reverse DNS setting.
export function VerifiedBotsCard() {
  const { t, lang } = useI18n();
  const { isAdmin } = useCan();
  const res = useResource<BotsStatus>("/api/bots", { poll: 300000 });
  const save = useSubmit();
  const d = res.data;
  if (res.missing) return null;

  const setRdns = async (on: boolean) => {
    const r = await save.run(() => api.put<{ bots: BotsStatus }>("/api/settings/bots", { reverse_dns: on }), { success: t("vbSaved") });
    if (r !== undefined) res.reload();
  };

  return (
    <Card className="mt-6">
      <div className="flex items-start gap-3 p-5">
        <BadgeCheck className="mt-0.5 h-5 w-5 shrink-0 text-fg-subtle" aria-hidden />
        <div className="min-w-0 flex-1">
          <h2 className="text-sm font-semibold">{t("vbTitle")}</h2>
          <p className="mt-0.5 text-xs text-fg-subtle">{t("vbDesc")}</p>
          {res.error && !d ? <div className="mt-3"><ErrorBox error={res.error} /></div> : !d ? <div className="mt-3"><TableSkeleton cols={3} rows={2} /></div> : (
            <>
              <dl className="mt-4 text-sm">
                <dt className="text-xs text-fg-subtle">{t("vbSnapshot")}</dt>
                <dd>{d.generated ? <>{fmtDateTime(d.generated, lang)} <span className="text-fg-subtle">· {t("vbAge", { n: d.age_days })}</span></> : "–"}</dd>
              </dl>
              {d.stale && <div className="mt-3"><Callout tone="warn" icon={AlertTriangle}>{t("vbStale", { n: d.max_age_days })}</Callout></div>}
              {d.error && <div className="mt-3"><Callout tone="danger"><span className="font-mono text-xs">{d.error}</span></Callout></div>}
              <div className="mt-4 overflow-x-auto">
                <Table>
                  <THead><tr><Th>{t("vbBot")}</Th><Th>{t("vbCategory")}</Th><Th className="text-right">{t("vbNetworks")}</Th><Th className="hidden md:table-cell">User-Agent</Th></tr></THead>
                  <tbody>
                    {d.bots.map((b) => (
                      <Tr key={b.id}>
                        <Td>{b.name}</Td>
                        <Td className="text-fg-muted">{b.category === "search" ? t("vbCatSearch") : b.category === "monitoring" ? t("vbCatMonitoring") : b.category}</Td>
                        <Td className="num text-right">{fmtNum(b.networks_v4 + b.networks_v6)}</Td>
                        <Td className="hidden font-mono text-xs text-fg-muted md:table-cell">{b.tokens.join(", ")}</Td>
                      </Tr>
                    ))}
                  </tbody>
                </Table>
              </div>
              <div className="mt-4">
                <SwitchRow label={t("vbRdns")} description={t("vbRdnsDesc")} checked={d.settings.reverse_dns}
                  disabled={!isAdmin || save.busy || (!d.resolver_usable && !d.settings.reverse_dns)} onChange={(v) => void setRdns(v)} />
                {!d.resolver_usable && <div className="mt-2"><Callout tone="warn" icon={AlertTriangle}>{t("vbResolverUnusable", { resolver: d.resolver })}</Callout></div>}
              </div>
              {save.error != null && <div className="mt-3"><ErrorBox error={save.error} /></div>}
            </>
          )}
        </div>
      </div>
    </Card>
  );
}
