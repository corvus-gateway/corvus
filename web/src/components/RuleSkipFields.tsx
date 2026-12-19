import { useState } from "react";
import { Link } from "react-router-dom";
import { useI18n } from "../i18n";
import { EXPLOIT_CATEGORIES, fromSkip, parseSignatures, toSkip, type SkipScope, type SkipState } from "../lib/ruleSkip";
import { Callout } from "./ui/display";
import { Field, IdField, Input, Segmented } from "./ui/form";

const check = "mt-0.5 h-4 w-4 accent-[rgb(var(--brand-solid))]";

/** The checks a "skip" security rule leaves out: the challenge, attack patterns (all or some
 * categories) and body inspection (all or some signatures). */
export function RuleSkipFields({ value, onChange, disabled, error }: {
  value: string[]; onChange: (v: string[]) => void; disabled?: boolean; error?: string;
}) {
  const { t } = useI18n();
  // kept here: "some" with nothing chosen yet is not in the stored list (remount per rule)
  const [s, setS] = useState<SkipState>(() => fromSkip(value));
  // the typed text, so commas and spaces survive while typing
  const [sigText, setSigText] = useState(s.signatures.join(", "));
  const set = (p: Partial<SkipState>) => {
    if (disabled) return;
    const next = { ...s, ...p };
    setS(next);
    onChange(toSkip(next));
  };
  const scopes = (all: string, some: string) => [
    { value: "none" as SkipScope, label: t("skipNone"), disabled },
    { value: "all" as SkipScope, label: all, disabled },
    { value: "some" as SkipScope, label: some, disabled },
  ];
  return (
    <div className="space-y-4">
      {error && <p role="alert" className="text-xs text-danger">{error}</p>}
      <label className="flex cursor-pointer items-start gap-2 text-sm">
        <input type="checkbox" checked={s.challenge} disabled={disabled} onChange={(e) => set({ challenge: e.target.checked })} className={check} />
        <span><span className="font-medium text-fg">{t("skipChallenge")}</span><span className="block text-xs text-fg-subtle">{t("skipChallengeDesc")}</span></span>
      </label>
      <Field label={t("skipExploits")} hint={t("skipExploitsDesc")}>
        <Segmented<SkipScope> label={t("skipExploits")} value={s.exploits} onChange={(v) => set({ exploits: v })}
          options={scopes(t("skipAllPatterns"), t("skipSomeCategories"))} />
      </Field>
      {s.exploits === "some" && (
        <fieldset className="grid gap-1.5 sm:grid-cols-3">
          <legend className="sr-only">{t("skipSomeCategories")}</legend>
          {EXPLOIT_CATEGORIES.map((c) => (
            <label key={c} className="flex cursor-pointer items-center gap-2 text-sm">
              <input type="checkbox" checked={s.categories.includes(c)} disabled={disabled} className={check}
                onChange={(e) => set({ categories: e.target.checked ? [...s.categories, c] : s.categories.filter((x) => x !== c) })} />
              <span className="font-mono text-xs">{c}</span>
            </label>
          ))}
        </fieldset>
      )}
      <Field label={t("skipBody")} hint={t("skipBodyDesc")}>
        <Segmented<SkipScope> label={t("skipBody")} value={s.body} onChange={(v) => set({ body: v, signatures: parseSignatures(sigText) })}
          options={scopes(t("skipAllBody"), t("skipSomeSignatures"))} />
      </Field>
      {s.body === "some" && (
        <IdField label={t("skipSignatures")} hint={t("skipSignaturesHint")}>
          {(id) => <Input id={id} className="font-mono" value={sigText} disabled={disabled} placeholder="react2shell, java-deser"
            onChange={(e) => { setSigText(e.target.value); set({ signatures: parseSignatures(e.target.value) }); }} />}
        </IdField>
      )}
      <Callout tone="info">
        {t("skipNote")}{" "}
        <Link to="/security-exceptions" className="text-brand underline underline-offset-2">{t("skipUseExceptions")}</Link>
      </Callout>
    </div>
  );
}
