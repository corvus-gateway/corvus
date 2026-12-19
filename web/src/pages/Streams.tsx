import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { AlertCircle, AlertTriangle, ArrowRight, Ban, Cable, Eye, Lock, Pencil, Plus, ShieldOff, Trash2 } from "lucide-react";
import { api, type Certificate, type NetworkSettings, type Stream } from "../api";
import { ppTrustedError } from "../components/ErrorHint";
import { NoteLine, NotesSection, notesMatch } from "../components/NotesField";
import { ErrorBox, PageHeader, RefreshError, Toolbar, useSubmit } from "../components/common";
import { SortTh } from "../components/hosts";
import { Button } from "../components/ui/button";
import { Badge, Callout, Card, EmptyState, Mono, TableSkeleton } from "../components/ui/display";
import { Field, FormSection, IdField, Input, NumberInput, Segmented, Select, SearchInput, Switch, SwitchRow, fieldErr } from "../components/ui/form";
import { ConfirmDialog, RowMenu, Sheet, SheetCancel, Tip, tipTrigger, useDirty } from "../components/ui/overlay";
import { Table, THead, Td, Th, Tr } from "../components/ui/table";
import { useResource } from "../hooks/useResource";
import { useCan } from "../lib/rbac";
import { toggleSort } from "../lib/sort";
import { sortStreams, type StreamSort } from "../lib/streamSort";
import { appliesBans, banFields, protoFields, protoLabel, protoOf, streamCertBadge, type Proto } from "../lib/streams";
import { useI18n } from "../i18n";
import { fmtDateTime, fmtNum, relTime } from "../lib/utils";

type Form = Omit<Stream, "id" | "created_at" | "updated_at" | "ban_rejects">;

const blank: Form = { incoming_port: NaN, tcp_forwarding: true, udp_forwarding: false, forward_host: "", forward_port: NaN, certificate_id: null, enabled: true, notes: "", proxy_protocol_in: false, proxy_protocol_out: false, ignore_bans: false };

function toForm(s: Stream): Form {
  const { id: _i, created_at: _c, updated_at: _u, ban_rejects: _r, ...rest } = s;
  return { ...blank, ...rest };
}

export default function Streams() {
  const { t, lang } = useI18n();
  const { can } = useCan();
  const ro = !can;
  const streams = useResource<Stream[]>("/api/streams", { poll: 15000 });
  const certs = useResource<Certificate[]>("/api/certificates");

  const [q, setQ] = useState("");
  const [editing, setEditing] = useState<{ id: number | null; form: Form } | null>(null);
  const dirty = useDirty(editing);
  const [deleting, setDeleting] = useState<Stream | null>(null);
  const { busy, error, setError, run } = useSubmit();
  const rowAction = useSubmit({ toastAll: true });

  const cert = (id: number | null) => certs.data?.find((c) => c.id === id);

  const [sort, setSort] = useState<StreamSort | null>(null);
  const filtered = useMemo(() => {
    const s = q.trim().toLowerCase();
    const rows = (streams.data ?? []).filter((x) => !s || String(x.incoming_port).includes(s) || x.forward_host.toLowerCase().includes(s) || String(x.forward_port).includes(s) || notesMatch(x.notes, s));
    if (sort) rows.sort((a, b) => sortStreams(a, b, sort));
    return rows;
  }, [streams.data, q, sort]);
  const onSort = (key: StreamSort["key"]) => setSort((cur) => toggleSort(cur, key));

  const open = (s?: Stream) => { setError(null); setEditing({ id: s?.id ?? null, form: s ? toForm(s) : { ...blank } }); };
  const f = editing?.form;
  const set = (patch: Partial<Form>) => setEditing((e) => (e ? { ...e, form: { ...e.form, ...patch } } : e));
  const setProto = (p: Proto) => set(protoFields(p));
  const incomplete = !f || !Number.isFinite(f.incoming_port) || !Number.isFinite(f.forward_port) || !f.forward_host.trim();
  const pending = !!f?.certificate_id && cert(f.certificate_id)?.status === "pending";
  // Accepting the PROXY protocol needs the trusted sources on the Network page.
  const net = useResource<NetworkSettings>(editing ? "/api/settings/network" : null);
  const noTrusted = !!net.data?.proxy_protocol && !net.data.proxy_protocol.trusted?.length;
  const ppErrIn = ppTrustedError(t, error, "proxy_protocol_in");
  const ppErr = ppErrIn ?? fieldErr(error, "proxy_protocol_out");

  const save = async () => {
    if (!editing || ro) return;
    const { id, form } = editing;
    const r = await run(() => (id ? api.put(`/api/streams/${id}`, form) : api.post("/api/streams", form)), { success: t("savedDeployed") });
    if (r !== undefined) { setEditing(null); streams.reload(); window.dispatchEvent(new Event("corvus:refresh")); }
  };

  const toggle = async (s: Stream, enabled: boolean) => {
    const r = await rowAction.run(() => api.patch(`/api/streams/${s.id}`, { enabled }), { success: enabled ? t("hostEnabled") : t("hostDisabled") });
    if (r !== undefined) { streams.reload(); window.dispatchEvent(new Event("corvus:refresh")); }
  };

  const remove = async () => {
    if (!deleting) return;
    const r = await rowAction.run(() => api.del(`/api/streams/${deleting.id}`), { success: t("deletedDeployed") });
    if (r !== undefined) { streams.reload(); window.dispatchEvent(new Event("corvus:refresh")); }
  };

  return (
    <>
      <PageHeader title={t("navStreams")} description={t("streamsDesc")} actions={can && <Button variant="primary" onClick={() => open()}><Plus className="h-4 w-4" />{t("addStream")}</Button>} />
      <Card>
        <Toolbar>
          <SearchInput className="w-full sm:w-72" value={q} onChange={setQ} placeholder={t("searchStreams")} />
          <span className="ml-auto text-xs text-fg-subtle num">{t("nItems", { n: filtered.length })}</span>
        </Toolbar>
        <RefreshError res={streams} className="m-3" />
        {streams.loading ? <TableSkeleton cols={4} /> : streams.error && !streams.data ? <div className="p-4"><ErrorBox error={streams.error} /></div> :
          !streams.data?.length ? (
            <EmptyState icon={Cable} title={t("noStreams")} description={t("noStreamsDesc")} action={can ? <Button variant="primary" onClick={() => open()}><Plus className="h-4 w-4" />{t("addStream")}</Button> : undefined} />
          ) : !filtered.length ? (
            <EmptyState icon={Cable} title={t("noResults")} description={t("noResultsDesc")} />
          ) : (
            <Table>
              <THead><tr>
                <SortTh label={t("incomingPort")} k="incoming" sort={sort} onSort={onSort} /><SortTh label={t("forwardTo")} k="forward" sort={sort} onSort={onSort} className="hidden md:table-cell" /><Th className="hidden sm:table-cell">{t("sslCol")}</Th>
                <Th>{t("status")}</Th><Th className="w-12"><span className="sr-only">{t("actions")}</span></Th>
              </tr></THead>
              <tbody>
                {filtered.map((s) => {
                  const tls = streamCertBadge(cert(s.certificate_id), t("certError"));
                  return (
                    <Tr key={s.id}>
                      <Td>
                        <div className="flex items-center gap-2"><button type="button" onClick={() => open(s)} className="text-left hover:text-brand"><Mono className="font-medium text-fg hover:text-brand">{s.incoming_port}</Mono></button><Badge>{protoLabel(s)}</Badge></div>
                        <div className="mt-0.5 text-xs text-fg-subtle"><time dateTime={s.updated_at} title={fmtDateTime(s.updated_at, lang)}>{relTime(s.updated_at, lang)}</time></div>
                        <NoteLine notes={s.notes} />
                      </Td>
                      <Td className="hidden md:table-cell">
                        <Mono className="inline-flex items-center gap-1.5 text-fg-muted"><ArrowRight className="h-3 w-3 text-fg-subtle" aria-hidden />{s.forward_host}:{s.forward_port}</Mono>
                      </Td>
                      <Td className="hidden sm:table-cell">
                        {!tls ? (
                          <span className="text-xs text-fg-subtle">{t("sslNone")}</span>
                        ) : tls.tone === "danger" ? (
                          <Tip label={tls.tip}><span tabIndex={0} aria-label={tls.ariaLabel} className={tipTrigger}><Badge tone="danger" icon={AlertCircle}>{tls.text}</Badge></span></Tip>
                        ) : (
                          <Badge tone={tls.tone} icon={Lock}>{tls.text}</Badge>
                        )}
                      </Td>
                      <Td>
                        <div className="flex items-center gap-2">
                          <Switch checked={s.enabled} onCheckedChange={(v) => toggle(s, v)} label={`${s.incoming_port} ${t("enabled")}`} disabled={rowAction.busy || !can} />
                          <span className="hidden text-xs text-fg-muted xl:inline">{s.enabled ? t("enabled") : t("disabled")}</span>
                        </div>
                        {!appliesBans(s) ? (
                          <div className="mt-1"><Badge icon={ShieldOff}>{t("streamBansOff")}</Badge></div>
                        ) : !!s.ban_rejects && (
                          <Tip label={t("streamBansRefusedTip")}><span tabIndex={0} aria-label={`${t("streamBansRefused", { n: fmtNum(s.ban_rejects) })}: ${t("streamBansRefusedTip")}`} className={`mt-1 inline-flex ${tipTrigger}`}><Badge tone="warn" icon={Ban}>{t("streamBansRefused", { n: fmtNum(s.ban_rejects) })}</Badge></span></Tip>
                        )}
                      </Td>
                      <Td className="text-right">
                        <RowMenu label={t("actionsFor", { name: `${s.incoming_port} ${protoLabel(s)}` })} items={[
                          { label: t("edit"), icon: Pencil, onSelect: () => open(s) },
                          ...(can ? [{ label: t("delete"), icon: Trash2, danger: true, separatorBefore: true, onSelect: () => setDeleting(s) }] : []),
                        ]} />
                      </Td>
                    </Tr>
                  );
                })}
              </tbody>
            </Table>
          )}
      </Card>

      <Sheet open={!!editing} onOpenChange={(o) => !o && setEditing(null)} onSubmit={save} dirty={dirty} error={error} width="max-w-[34rem]"
        title={ro ? t("viewStream") : editing?.id ? t("editStream") : t("addStream")} description={t("streamSheetDesc")}
        footer={ro ? <Button onClick={() => setEditing(null)}>{t("close")}</Button> : <><SheetCancel /><Button type="submit" variant="primary" loading={busy} disabled={incomplete || !can}>{t("saveAndDeploy")}</Button></>}>
        {f && (<>
          {ro && <div className="px-6 pt-5"><Callout tone="neutral" icon={Eye}>{t("readOnlyNotice")}</Callout></div>}
          {error && <div className="px-6 pt-5"><ErrorBox error={error} /></div>}
          <fieldset disabled={ro} className="min-w-0">
            <FormSection title={t("secStreamSource")}>
              <IdField label={t("incomingPort")} required hint={t("incomingPortHint")} error={fieldErr(error, "incoming_port")}>
                {(id) => <NumberInput id={id} min={1} max={65535} value={f.incoming_port} onChange={(v) => set({ incoming_port: v })} placeholder="5432" />}
              </IdField>
              <Field label={t("streamProtocol")} hint={t("streamProtocolHint")} error={fieldErr(error, "tcp_forwarding")}>
                <Segmented label={t("streamProtocol")} value={protoOf(f)} onChange={setProto}
                  options={[{ value: "tcp", label: "TCP" }, { value: "udp", label: "UDP" }, { value: "both", label: "TCP + UDP" }]} />
              </Field>
            </FormSection>

            <FormSection title={t("secStreamForward")}>
              <div className="grid gap-4 sm:grid-cols-[2fr_1fr]">
                <IdField label={t("forwardHost")} required error={fieldErr(error, "forward_host")}>
                  {(id) => <Input id={id} className="font-mono" value={f.forward_host} onChange={(e) => set({ forward_host: e.target.value })} placeholder="db" invalid={!!fieldErr(error, "forward_host")} />}
                </IdField>
                <IdField label={t("forwardPort")} required error={fieldErr(error, "forward_port")}>
                  {(id) => <NumberInput id={id} min={1} max={65535} value={f.forward_port} onChange={(v) => set({ forward_port: v })} placeholder="5432" />}
                </IdField>
              </div>
            </FormSection>

            <FormSection title={t("secTls")}>
              <IdField label={t("certificate")} hint={pending ? t("streamTlsPending") : t("streamTlsHint")} error={fieldErr(error, "certificate_id")}>
                {(id) => (
                  <Select id={id} value={f.certificate_id ?? ""} disabled={!f.tcp_forwarding} onChange={(e) => set({ certificate_id: e.target.value ? Number(e.target.value) : null })}>
                    <option value="">{t("certNone")}</option>
                    {certs.data?.map((c) => <option key={c.id} value={c.id}>{c.name} · {c.domains.slice(0, 2).join(", ")}{c.status === "pending" ? ` (${t("certStatusPending")})` : c.status === "error" ? ` (${t("certError")})` : ""}</option>)}
                  </Select>
                )}
              </IdField>
            </FormSection>

            {f.tcp_forwarding && (
              <FormSection title={t("secStreamPP")} description={f.udp_forwarding ? t("streamPPBoth") : undefined}>
                <div className="divide-y divide-line">
                  <SwitchRow label={t("streamPPIn")} description={t("streamPPInDesc")} checked={!!f.proxy_protocol_in} onChange={(v) => set({ proxy_protocol_in: v })} />
                  <SwitchRow label={t("streamPPOut")} description={t("streamPPOutDesc")} checked={!!f.proxy_protocol_out} onChange={(v) => set({ proxy_protocol_out: v })} />
                </div>
                {ppErr ? (
                  <p role="alert" className="text-xs text-danger">{ppErr}{ppErrIn && <> <Link to="/network#proxy-protocol" target="_blank" rel="noopener" className="whitespace-nowrap underline underline-offset-2">{t("streamPPOpenNetwork")} →</Link></>}</p>
                ) : f.proxy_protocol_in && noTrusted ? (
                  <Callout tone="warn" icon={AlertTriangle}>
                    {t("streamPPNoTrusted")}{" "}
                    <Link to="/network#proxy-protocol" target="_blank" rel="noopener" className="whitespace-nowrap text-brand underline underline-offset-2">{t("streamPPOpenNetwork")} →</Link>
                  </Callout>
                ) : f.proxy_protocol_in && (
                  <Link to="/network#proxy-protocol" target="_blank" rel="noopener" className="inline-block text-xs text-brand underline underline-offset-2">{t("streamPPOpenNetwork")} →</Link>
                )}
              </FormSection>
            )}

            <FormSection title={t("secStreamBans")}>
              <SwitchRow label={t("streamBansApply")} description={t("streamBansApplyDesc")} checked={appliesBans(f)} onChange={(v) => set(banFields(v))} />
            </FormSection>

            <NotesSection value={f.notes ?? ""} onChange={(v) => set({ notes: v })} error={error} disabled={!can} />

            <FormSection title={t("status")}>
              <SwitchRow label={t("enabled")} description={t("streamEnabledDesc")} checked={f.enabled} onChange={(v) => set({ enabled: v })} />
            </FormSection>
          </fieldset>
        </>)}
      </Sheet>

      <ConfirmDialog open={!!deleting} onOpenChange={(o) => !o && setDeleting(null)} title={t("deleteStreamTitle")} confirmLabel={t("delete")}
        description={t("confirmDelete")} onConfirm={remove}>
        {deleting && <div className="rounded-lg border border-line bg-surface-2 px-3 py-2 font-mono text-xs">{deleting.incoming_port} {protoLabel(deleting)} → {deleting.forward_host}:{deleting.forward_port}</div>}
      </ConfirmDialog>
    </>
  );
}
