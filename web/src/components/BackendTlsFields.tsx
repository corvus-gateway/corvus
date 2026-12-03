import { ShieldAlert } from "lucide-react";
import type { BackendTLS } from "../api";
import { useI18n } from "../i18n";
import { Callout } from "./ui/display";
import { IdField, Input, SwitchRow, Textarea, fieldErr } from "./ui/form";

/** A host from before the setting existed: verification off, as the gateway behaved then. */
export const legacyBackendTls: BackendTLS = { verify: false, name: "", ca: "" };
/** A new host verifies the certificate of an HTTPS backend. */
export const defaultBackendTls: BackendTLS = { verify: true, name: "", ca: "" };

/**
 * Certificate check for a proxy host's HTTPS backends (forward host, pool and custom
 * locations). Shown only while the host forwards to an https target.
 */
export function BackendTlsFields({ value, onChange, error }: { value: BackendTLS; onChange: (v: BackendTLS) => void; error: unknown }) {
  const { t } = useI18n();
  return (
    <div className="space-y-3">
      <SwitchRow label={t("btVerify")} description={t("btVerifyDesc")} checked={value.verify} onChange={(verify) => onChange({ ...value, verify })} />
      {value.verify ? (
        <>
          <IdField label={t("btName")} hint={t("btNameHint")} error={fieldErr(error, "backend_tls.name")}>
            {(id) => <Input id={id} className="font-mono" value={value.name} onChange={(e) => onChange({ ...value, name: e.target.value })} placeholder="app.example.com" invalid={!!fieldErr(error, "backend_tls.name")} />}
          </IdField>
          <IdField label={t("btCa")} hint={t("btCaHint")} error={fieldErr(error, "backend_tls.ca")}>
            {(id) => <Textarea id={id} rows={4} spellCheck={false} className="font-mono text-xs leading-5" value={value.ca} onChange={(e) => onChange({ ...value, ca: e.target.value })} placeholder={"-----BEGIN CERTIFICATE-----"} invalid={!!fieldErr(error, "backend_tls.ca")} />}
          </IdField>
        </>
      ) : (
        <Callout tone="warn" icon={ShieldAlert} title={t("btOffWarnTitle")}>{t("btOffWarn")}</Callout>
      )}
    </div>
  );
}
