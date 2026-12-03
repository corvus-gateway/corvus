// Merges the Istanbul counters written by the end-to-end run (.tmp/coverage/*.json) and
// reports statement coverage of web/src: text summary, per-directory table, HTML report in
// coverage/, and coverage/coverage-summary.json.
//
//   node coverage-report.mjs [--min <percent>]     exits 1 below the minimum
//
// Every .ts/.tsx file under web/src is counted and nothing is excluded: a file that no test
// loaded is not in the browser's counters, so it is instrumented here and added with all of
// its statements uncovered (only *.d.ts files, which hold no statements, are left out).
import libCoverage from "istanbul-lib-coverage";
import libReport from "istanbul-lib-report";
import reports from "istanbul-reports";
import { createInstrumenter } from "istanbul-lib-instrument";
import { appendFileSync, existsSync, readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { relative, sep } from "node:path";

const here = fileURLToPath(new URL(".", import.meta.url));
const web = fileURLToPath(new URL("..", import.meta.url));
const dir = `${here}.tmp/coverage`;
const minArg = process.argv.indexOf("--min");
const min = minArg > 0 ? Number(process.argv[minArg + 1]) : 0;

const map = libCoverage.createCoverageMap({});
for (const f of existsSync(dir) ? readdirSync(dir) : []) {
  if (f.endsWith(".json")) map.merge(JSON.parse(readFileSync(`${dir}/${f}`, "utf8")));
}
if (!map.files().length) { console.error("no coverage data in .tmp/coverage (run the end-to-end tests first)"); process.exit(1); }

// Files no test loaded: 0 of N statements.
const instrumenter = createInstrumenter({ esModules: true, parserPlugins: ["typescript", "jsx"] });
const unloaded = [];
for (const f of readdirSync(`${web}src`, { recursive: true })) {
  const file = `${web}src/${f}`;
  if (!/\.tsx?$/.test(file) || file.endsWith(".d.ts") || map.data[file]) continue;
  instrumenter.instrumentSync(readFileSync(file, "utf8"), file);
  map.addFileCoverage(instrumenter.lastFileCoverage());
  unloaded.push(relative(web, file));
}

const ctx = libReport.createContext({ dir: `${here}coverage`, coverageMap: map, defaultSummarizer: "nested" });
for (const r of ["html", "json-summary", "lcovonly"]) reports.create(r).execute(ctx);

// Per-directory statement totals (src/pages, src/components/ui, …).
const groups = new Map();
for (const f of map.files()) {
  const rel = relative(web, f).split(sep);
  const key = rel.slice(0, rel[1] === "locales" ? 2 : Math.max(1, Math.min(rel.length - 1, 3))).join("/");
  const s = map.fileCoverageFor(f).toSummary().statements;
  const g = groups.get(key) ?? { total: 0, covered: 0, files: 0 };
  g.total += s.total; g.covered += s.covered; g.files += 1;
  groups.set(key, g);
}
const total = map.getCoverageSummary();
const pct = (c, t) => (t ? (100 * c / t).toFixed(2) : "100.00");
const lines = ["| Directory | Files | Statements | Covered | % |", "|---|---:|---:|---:|---:|"];
for (const [k, g] of [...groups].sort()) lines.push(`| ${k} | ${g.files} | ${g.total} | ${g.covered} | ${pct(g.covered, g.total)} |`);
lines.push(`| **all of web/src** | ${map.files().length} | ${total.statements.total} | ${total.statements.covered} | **${pct(total.statements.covered, total.statements.total)}** |`);
const out = [
  `Console (web/src) statement coverage: ${total.statements.pct}% (${total.statements.covered}/${total.statements.total})`,
  `branches ${total.branches.pct}% · functions ${total.functions.pct}% · lines ${total.lines.pct}%`,
  "", ...lines,
  ...(unloaded.length ? ["", `Not loaded by any test (counted as 0%): ${unloaded.length} files, e.g. ${unloaded.slice(0, 5).join(", ")}`] : []),
].join("\n");
console.log(out);
if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, `### Console statement coverage\n\n${out}\n`);

if (process.argv.includes("--files")) {
  for (const f of map.files()) {
    const s = map.fileCoverageFor(f).toSummary().statements;
    console.log(`${String(s.pct).padStart(6)}%  ${String(s.total - s.covered).padStart(4)} missed  ${relative(web, f)}`);
  }
}
if (total.statements.pct < min) { console.error(`\nstatement coverage ${total.statements.pct}% is below the required ${min}%`); process.exit(1); }
