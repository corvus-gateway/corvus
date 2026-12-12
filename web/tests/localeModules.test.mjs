import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { describe, it } from "node:test";

// Guards the locale wiring that the TypeScript build cannot see.
//
// Key = keyof typeof ko, so a missing key inside an imported module is a type
// error, but a missing module file is not: without an import there is no
// constraint. Nothing failed in #745 when two new files landed in zh/ without
// being imported, and 18 strings stayed English.

const locales = new URL("../src/locales/", import.meta.url);

/** Language directories that carry per-feature modules. Korean is the source, in ko.ts. */
const LANGS = ["de", "es", "fr", "ja", "nl", "ru", "zh"];

const modulesIn = (lang) =>
  new Set(
    readdirSync(new URL(`${lang}/`, locales))
      .filter((f) => f.endsWith(".ts"))
      .map((f) => f),
  );

/**
 * Modules that a language does not have yet. Tracked in #583 and expected to
 * shrink to nothing; a file missing from this list fails the test below.
 */
const KNOWN_GAPS = {
  fr: ["a11y.ts", "backendtls.ts"],
  ja: ["a11y.ts", "backendtls.ts"],
  ru: ["a11y.ts", "backendtls.ts"],
};

const enModules = modulesIn("en");

describe("locale modules", () => {
  it("every language directory has the English module set, except the gaps tracked in #583", () => {
    const unexpected = [];
    for (const lang of LANGS) {
      const have = modulesIn(lang);
      const known = new Set(KNOWN_GAPS[lang] ?? []);
      for (const mod of enModules) {
        if (have.has(mod)) continue;
        if (known.has(mod)) continue;
        unexpected.push(`${lang}/${mod}`);
      }
    }
    assert.deepEqual(
      unexpected,
      [],
      `A language is missing a module file that is not tracked in KNOWN_GAPS: ${unexpected.join(", ")}`,
    );
  });

  it("KNOWN_GAPS does not list a file the language already has", () => {
    // Keeps the list honest: once #583 lands a file, its entry has to go.
    const stale = [];
    for (const [lang, mods] of Object.entries(KNOWN_GAPS)) {
      const have = modulesIn(lang);
      for (const mod of mods) if (have.has(mod)) stale.push(`${lang}/${mod}`);
    }
    assert.deepEqual(stale, [], `Remove these from KNOWN_GAPS, the file exists now: ${stale.join(", ")}`);
  });

  it("every module file is both imported and spread in its language dictionary", () => {
    // This is the check that would have caught #745: a file on disk that the
    // dictionary never imports is dead weight, and the strings fall back to
    // English.
    const missing = [];
    for (const lang of LANGS) {
      const dict = readFileSync(new URL(`${lang}.ts`, locales), "utf8");
      for (const mod of modulesIn(lang)) {
        const name = mod.replace(/\.ts$/, "");
        const source = readFileSync(new URL(`${lang}/${mod}`, locales), "utf8");

        const exported = source.match(/export const (\w+)\s*:/);
        if (!exported) {
          missing.push(`${lang}/${mod}: no exported const found`);
          continue;
        }
        const symbol = exported[1];

        if (!new RegExp(`import\\s*\\{[^}]*\\b${symbol}\\b[^}]*\\}\\s*from\\s*"\\./${lang}/${name}"`).test(dict)) {
          missing.push(`${lang}/${mod}: ${symbol} is not imported in ${lang}.ts`);
          continue;
        }
        if (!dict.includes(`...${symbol}`)) {
          missing.push(`${lang}/${mod}: ${symbol} is imported but never spread in ${lang}.ts`);
        }
      }
    }
    assert.deepEqual(missing, [], `Locale modules not wired into their dictionary:\n${missing.join("\n")}`);
  });
});
