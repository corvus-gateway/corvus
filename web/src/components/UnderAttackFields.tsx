import { AlertTriangle, Siren } from "lucide-react";
import type { BotsStatus, FakeBots, UnderAttackConfig, UnderAttackMode, UnderAttackStatus } from "../api";
import { useI18n } from "../i18n";
import { FAKE_BOTS, challengeSettingsShown, fakeBotsHint, verifiedBotsOn } from "../lib/bots";
import { CH_DIFFICULTY, CH_TTLS, ttlLabel } from "../lib/challenge";
import { fmtDateTime } from "../lib/utils";
import { Button } from "./ui/button";
import { Callout } from "./ui/display";
import { Field, FormSection, IdField, Input, NumberInput, Segmented, Select, SwitchRow, fieldErr } from "./ui/form";

// "Under attack" mode of a proxy host: mode select, challenge settings and auto thresholds.

/** Active automatic activation: when it ends and why, with "deactivate now". */
export function UnderAttackActive({ st, onDeactivate, busy, can }: { st: UnderAttackStatus; onDeactivate: () => void; busy?: boolean; can: boolean }) {
  const { t, lang } = useI18n();
  return (
    <Callout tone="danger" icon={Siren} title={t("uaBadge")}
      action={can ? <Button size="sm" onClick={onDeactivate} loading={busy}>{t("uaDeactivate")}</Button> : undefined}>
      <p>{t("uaActiveUntil", { until: fmtDateTime(st.until, lang) })}</p>
      {st.reason && <p className="mt-1">{t("uaReason")}: {st.reason}</p>}
      <p className="mt-1 text-fg-subtle">{t("uaDeactivateHint")}</p>
    </Callout>
  );
}

export function UnderAttackFields({ mode, cfg, onChange, error, status, onDeactivate, busy, can, fakeBots }: {
  mode: UnderAttackMode; cfg: UnderAttackConfig;
  /** The host's fake-bot handling: its challenge uses these challenge settings. */
  fakeBots?: FakeBots;
  onChange: (mode: UnderAttackMode, cfg: UnderAttackConfig) => void;
  error: unknown; status?: UnderAttackStatus; onDeactivate: () => void; busy?: boolean; can: boolean;
}) {
  const { t } = useI18n();
  const set = (p: Partial<UnderAttackConfig>) => onChange(mode, { ...cfg, ...p });
  const err = (f: string) => fieldErr(error, `under_attack_config.${f}`);
  return (
    <FormSection title={t("secUnderAttack")} description={t("secUnderAttackDesc")}>
      {status?.active && mode === "auto" && status.until && <UnderAttackActive st={status} onDeactivate={onDeactivate} busy={busy} can={can} />}
      <Field label={t("uaMode")} hint={mode === "on" ? t("uaOnDesc") : mode === "auto" ? t("uaAutoDesc") : t("uaOffDesc")} error={fieldErr(error, "under_attack")}>
        <Segmented<UnderAttackMode> label={t("uaMode")} value={mode} onChange={(v) => onChange(v, cfg)}
          options={[{ value: "off", label: t("uaOff") }, { value: "on", label: t("uaOn") }, { value: "auto", label: t("uaAuto") }]} />
      </Field>
      {challengeSettingsShown(mode, fakeBots) && (<>
        <Field label={t("chMode")} hint={cfg.mode === "cookie" ? t("chModeCookieDesc") : t("chModeJsDesc")} error={err("mode")}>
          <Segmented<"js" | "cookie"> label={t("chMode")} value={cfg.mode} onChange={(v) => set({ mode: v })}
            options={[{ value: "js", label: t("chModeJs") }, { value: "cookie", label: t("chModeCookie") }]} />
        </Field>
        <div className="grid gap-4 sm:grid-cols-2">
          {cfg.mode === "js" && (
            <IdField label={t("chDifficulty")} hint={t("chDifficultyHint")} error={err("difficulty")}>
              {(id) => (
                <Select id={id} value={cfg.difficulty} onChange={(e) => set({ difficulty: Number(e.target.value) })}>
                  {Array.from({ length: CH_DIFFICULTY.max - CH_DIFFICULTY.min + 1 }, (_, i) => CH_DIFFICULTY.min + i).map((b) => (
                    <option key={b} value={b}>{b}{b === CH_DIFFICULTY.def ? ` (${t("chDefault")})` : b === CH_DIFFICULTY.min ? ` (${t("chLight")})` : b === CH_DIFFICULTY.max ? ` (${t("chHeavy")})` : ""}</option>
                  ))}
                </Select>
              )}
            </IdField>
          )}
          <IdField label={t("chTtl")} hint={t("chTtlHint")} error={err("ttl_s")}>
            {(id) => (
              <Select id={id} value={cfg.ttl_s} onChange={(e) => set({ ttl_s: Number(e.target.value) })}>
                {(CH_TTLS as readonly number[]).includes(cfg.ttl_s) ? null : <option value={cfg.ttl_s}>{ttlLabel(t, cfg.ttl_s)}</option>}
                {CH_TTLS.map((s) => <option key={s} value={s}>{ttlLabel(t, s)}</option>)}
              </Select>
            )}
          </IdField>
        </div>
        <IdField label={t("chBind")} hint={t("chBindHint")} error={err("bind")}>
          {(id) => (
            <Select id={id} value={cfg.bind} onChange={(e) => set({ bind: e.target.value as "ip" | "ip_ua" })}>
              <option value="ip">{t("chBindIp")}</option><option value="ip_ua">{t("chBindIpUa")}</option>
            </Select>
          )}
        </IdField>
        {mode !== "off" && (
          <SwitchRow label={t("uaVerifiedBots")} description={t("uaVerifiedBotsDesc")} checked={verifiedBotsOn(cfg.verified_bots)}
            onChange={(v) => set({ verified_bots: v })} />
        )}
        <IdField label={t("uaCookieDomain")} hint={t("uaCookieDomainHint")} error={err("cookie_domain")}>
          {(id) => <Input id={id} className="font-mono" value={cfg.cookie_domain ?? ""} placeholder="example.com" invalid={!!err("cookie_domain")}
            onChange={(e) => set({ cookie_domain: e.target.value })} />}
        </IdField>
      </>)}
      {mode === "auto" && (
        <div className="grid gap-4 sm:grid-cols-2">
          <IdField label={t("uaRps")} hint={t("uaRpsHint")} error={err("rps")}>
            {(id) => <NumberInput id={id} min={1} max={1000000} value={cfg.rps} suffix="r/s" onChange={(v) => set({ rps: v })} />}
          </IdField>
          <IdField label={t("uaBlocked")} hint={t("uaBlockedHint")} error={err("blocked_pct")}>
            {(id) => <NumberInput id={id} min={0} max={100} value={cfg.blocked_pct} suffix="%" onChange={(v) => set({ blocked_pct: v })} />}
          </IdField>
          <IdField label={t("uaWindow")} hint={t("uaWindowHint")} error={err("window_s")}>
            {(id) => <NumberInput id={id} min={10} max={600} step={10} value={cfg.window_s} suffix="s" onChange={(v) => set({ window_s: v })} />}
          </IdField>
          <IdField label={t("uaDuration")} hint={t("uaDurationHint")} error={err("duration_s")}>
            {(id) => <NumberInput id={id} min={1} max={1440} value={Math.round(cfg.duration_s / 60)} suffix="min" onChange={(v) => set({ duration_s: Number.isFinite(v) ? v * 60 : v })} />}
          </IdField>
        </div>
      )}
    </FormSection>
  );
}

const FB_LABEL = { off: "fbOff", log: "fbLog", challenge: "fbChallenge", block: "fbBlock" } as const;
const FB_DESC = { off: "fbOffDesc", log: "fbLogDesc", challenge: "fbChallengeDesc", block: "fbBlockDesc" } as const;

/** Requests that claim a verified bot from outside its networks (ADR-011). */
export function FakeBotsFields({ value, onChange, error, bots }: {
  value: FakeBots; onChange: (v: FakeBots) => void; error: unknown; bots?: BotsStatus | null;
}) {
  const { t } = useI18n();
  const hint = fakeBotsHint(value, bots);
  return (
    <FormSection title={t("secBots")} description={t("secBotsDesc")}>
      <IdField label={t("fakeBots")} hint={t(FB_DESC[value])} error={fieldErr(error, "fake_bots")}>
        {(id) => (
          <Select id={id} value={value} onChange={(e) => onChange(e.target.value as FakeBots)}>
            {FAKE_BOTS.map((m) => <option key={m} value={m}>{t(FB_LABEL[m])}</option>)}
          </Select>
        )}
      </IdField>
      {hint && <Callout tone="warn" icon={AlertTriangle}>{t(hint)}</Callout>}
    </FormSection>
  );
}
