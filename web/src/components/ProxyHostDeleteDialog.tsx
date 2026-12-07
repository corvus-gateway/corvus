import type { ProxyHost } from "../api";
import { useResource } from "../hooks/useResource";
import { useI18n } from "../i18n";
import { ConfirmDialog } from "./ui/overlay";

const HOST_PREVIEW_LIMIT = 5;

// Mount only while the dialog is open so each deletion checks fresh references.
export function ProxyHostDeleteDialog({ record, reference, uses, title, defaultDescription, confirmLabel, onClose, onConfirm }: {
  record: { id: number; name: string }; reference?: "rate_limit_id" | "waitroom_id";
  uses?: (host: ProxyHost) => boolean; title: string; defaultDescription?: string; confirmLabel?: string;
  onClose: () => void; onConfirm: () => Promise<void>;
}) {
  const { t } = useI18n();
  const hosts = useResource<ProxyHost[]>("/api/proxy-hosts");
  const data = hosts.error ? null : hosts.data;
  const checked = Array.isArray(data);
  const attached = checked ? data.filter((host) => (uses ? uses(host) : reference !== undefined && host[reference] === record.id)) : [];
  let description = defaultDescription ?? t("confirmDelete");
  if (hosts.loading) description = t("deleteHostsChecking");
  else if (!checked) description = t("deleteHostsUnavailable");
  else if (attached.length) {
    const names = attached.slice(0, HOST_PREVIEW_LIMIT).map((host) => host.domains[0]).join(", ");
    const remaining = attached.length - HOST_PREVIEW_LIMIT;
    description = t("deleteHostsInUse", { hosts: remaining > 0 ? `${names} +${remaining}` : names });
  }

  return (
    <ConfirmDialog open onOpenChange={(open) => !open && onClose()} title={title}
      description={<span aria-live="polite" className="break-words">{description}</span>} confirmLabel={confirmLabel ?? t("delete")}
      confirmDisabled={!checked || attached.length > 0} onConfirm={onConfirm}>
      <div className="rounded-lg border border-line bg-surface-2 px-3 py-2 text-sm font-medium">{record.name}</div>
    </ConfirmDialog>
  );
}
