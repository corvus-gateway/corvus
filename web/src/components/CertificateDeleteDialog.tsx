import type { ProxyHost, RedirectionHost, Stream } from "../api";
import { useResource } from "../hooks/useResource";
import { useI18n } from "../i18n";
import { protoLabel } from "../lib/streams";
import { ConfirmDialog } from "./ui/overlay";

const ITEM_PREVIEW_LIMIT = 5;

// Mount only while the dialog is open so each deletion checks fresh references.
// Mirrors Store.DeleteCertificate, which refuses while any proxy host, redirection host or stream uses the certificate.
export function CertificateDeleteDialog({ certificate, onClose, onConfirm }: {
  certificate: { id: number; name: string }; onClose: () => void; onConfirm: () => Promise<void>;
}) {
  const { t } = useI18n();
  const proxyHosts = useResource<ProxyHost[]>("/api/proxy-hosts");
  const redirects = useResource<RedirectionHost[]>("/api/redirection-hosts");
  const streams = useResource<Stream[]>("/api/streams");
  const loading = proxyHosts.loading || redirects.loading || streams.loading;
  const hostData = proxyHosts.error ? null : proxyHosts.data;
  const redirectData = redirects.error ? null : redirects.data;
  const streamData = streams.error ? null : streams.data;
  const checked = Array.isArray(hostData) && Array.isArray(redirectData) && Array.isArray(streamData);
  const items = checked ? [
    ...hostData.filter((h) => h.certificate_id === certificate.id).map((h) => h.domains[0]),
    ...redirectData.filter((r) => r.certificate_id === certificate.id).map((r) => r.domains[0]),
    ...streamData.filter((s) => s.certificate_id === certificate.id).map((s) => `${s.incoming_port} ${protoLabel(s)}`),
  ] : [];
  let description = t("deleteCertUnused");
  if (loading) description = t("deleteCertChecking");
  else if (!checked) description = t("deleteCertUnavailable");
  else if (items.length) {
    const names = items.slice(0, ITEM_PREVIEW_LIMIT).join(", ");
    const remaining = items.length - ITEM_PREVIEW_LIMIT;
    description = t("deleteCertInUse", { items: remaining > 0 ? `${names} +${remaining}` : names });
  }

  return (
    <ConfirmDialog open onOpenChange={(open) => !open && onClose()} title={t("deleteCertTitle")}
      description={<span aria-live="polite" className="break-words">{description}</span>} confirmLabel={t("delete")}
      confirmDisabled={!checked || items.length > 0} onConfirm={onConfirm}>
      <div className="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm font-medium">{certificate.name}</div>
    </ConfirmDialog>
  );
}
