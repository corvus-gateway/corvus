# Achievements: where they are shown and when they were added

The repository front page ([README](../../README.md), badge row at the top) and the website
footer (https://corvusgateway.org) link every achievement the project has worked for.

| Achievement | Publicly recognised | Linked from the README | Delay |
|---|---|---|---|
| [OpenSSF Best Practices, passing](https://www.bestpractices.dev/projects/16315) | 2026-11-04 01:12 UTC (`achieved_passing_at` in the [project record](https://www.bestpractices.dev/projects/16315.json)) | 2026-11-04 01:13 UTC, [#4](https://github.com/corvus-gateway/corvus/pull/4) | 1 minute |
| [OpenSSF Baseline, level 1](https://www.bestpractices.dev/projects/16315/baseline-1) | 2026-11-04 01:24 UTC (`achieved_baseline_1_at`) | 2026-11-04 01:29 UTC, [#6](https://github.com/corvus-gateway/corvus/pull/6) | 5 minutes |
| [SLSA v1.0 Build Level 3](https://corvusgateway.org/docs/reference/hardened/#verify-the-image) provenance | 2026-11-26 04:03 UTC (release 1.10.0, the first built by the isolated workflow) | 2026-11-26 06:53 UTC, [#315](https://github.com/corvus-gateway/corvus/pull/315) | 3 hours |
| [OpenSSF Scorecard](https://scorecard.dev/viewer/?uri=github.com/corvus-gateway/corvus) (a score, not a level) | continuous | since the first public commit, 2026-11-03 | — |

## Procedure

Publishing achievements is a task of the maintainer role ([GOVERNANCE.md](../../GOVERNANCE.md)):

1. When a badge level or a comparable external recognition is granted, open a pull request the
   same day that adds or updates the badge and its link in `README.md` and the translated READMEs
   in `docs/readme/`, and in the website footer (`website/landing/template.html`).
2. Merge it within 48 hours of the recognition, and add a row to the table above with both times.
3. The Best Practices and Scorecard badges are live images, so a level change (for example
   passing → silver) shows without an edit; step 1 is then only needed for the table above and
   for wording that names the level.
