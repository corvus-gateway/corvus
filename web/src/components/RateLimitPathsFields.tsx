import { Plus, X } from "lucide-react";
import type { RateLimit, RateLimitPath } from "../api";
import { useI18n } from "../i18n";
import { rateLabel } from "../lib/rateLimitSort";
import { Button, IconButton } from "./ui/button";
import { IdField, Input, Select, fieldErr } from "./ui/form";

/** Path policies of a proxy host (validate.MaxRateLimitPaths). */
const MAX_PATHS = 20;

/** Further rate limit policies for path prefixes of a proxy host, on top of its own policy. */
export function RateLimitPathsFields({ value, onChange, limits, error }: {
  value: RateLimitPath[]; onChange: (v: RateLimitPath[]) => void; limits: RateLimit[]; error: unknown;
}) {
  const { t } = useI18n();
  const setAt = (i: number, p: Partial<RateLimitPath>) => onChange(value.map((x, j) => (j === i ? { ...x, ...p } : x)));
  const err = (i: number, f: string) => fieldErr(error, `rate_limit_paths[${i}].${f}`);
  return (
    <div className="space-y-3">
      <div>
        <p className="text-sm font-medium text-fg">{t("rlPaths")}</p>
        <p className="text-xs leading-5 text-fg-subtle">{t("rlPathsDesc")}</p>
      </div>
      {fieldErr(error, "rate_limit_paths") && <p role="alert" className="text-xs text-danger">{fieldErr(error, "rate_limit_paths")}</p>}
      {value.map((p, i) => (
        <div key={i} className="flex items-start gap-2">
          <div className="grid flex-1 gap-2 sm:grid-cols-2">
            <IdField label={t("rlPath")} required error={err(i, "path")}>
              {(id) => <Input id={id} className="font-mono" value={p.path} onChange={(e) => setAt(i, { path: e.target.value })} placeholder="/login" invalid={!!err(i, "path")} />}
            </IdField>
            <IdField label={t("rateLimitPolicy")} required error={err(i, "rate_limit_id")}>
              {(id) => (
                <Select id={id} value={p.rate_limit_id || ""} onChange={(e) => setAt(i, { rate_limit_id: Number(e.target.value) })}>
                  <option value="" disabled>{t("rlChoosePolicy")}</option>
                  {limits.map((r) => <option key={r.id} value={r.id}>{r.name} · {rateLabel(r)}</option>)}
                </Select>
              )}
            </IdField>
          </div>
          <IconButton label={t("rlRemovePath", { path: p.path || "/" })} className="mt-6" onClick={() => onChange(value.filter((_, j) => j !== i))}><X className="h-4 w-4" /></IconButton>
        </div>
      ))}
      {value.length < MAX_PATHS && limits.length > 0 && (
        <Button size="sm" onClick={() => onChange([...value, { path: "", rate_limit_id: 0 }])}><Plus className="h-4 w-4" />{t("rlAddPath")}</Button>
      )}
    </div>
  );
}
