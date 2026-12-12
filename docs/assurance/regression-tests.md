# Regression tests for fixed bugs

This is the record behind the project's answer to the OpenSSF Best Practices criterion
*regression_tests_added50*: regression tests are added to the automated test suite for at
least half of the bugs fixed in the last six months.

Audit date: 2026-12-02. The first commit of the repository is from 2026-11-03, so the audit
covers the whole history (about 250 commits, 250 merged pull requests, releases 1.0.0 to 1.10.8).
Updated on 2026-12-12 with the bug fixes of releases 1.10.9 to 1.10.13 (`git log v1.10.8..v1.10.13`
and the release notes), counted by the same rules.

## Result

| | |
|---|---:|
| Bug-fix pull requests merged since 2026-11-03 (releases 1.0.0 to 1.10.13) | 100 |
| … with an automated regression test in the test suite today | 72 |
| Share | **72%** |
| … of which the test was written during the 2026-12-02 audit | 3 (#154, #168 in part, #272) |
| Share at the audit, releases 1.0.0 to 1.10.8 | 41 of 54 (76%); 38 of 54 (70%) before the audit |
| Share of the releases 1.10.9 to 1.10.13 alone | 31 of 46 (67%) |

## How the list was made

- **Source:** every merged pull request (GitHub API), read together with the release notes
  ("Fixes", "Security", "Hardening" sections) and the six published security advisories.
- **What counts as a bug fix:** a pull request whose purpose is to correct wrong behaviour
  of the gateway, the control plane or the console, including security fixes and wrong
  wording in the console (as #324). A pull request that fixes several bugs is one row.
- **Not counted:** new features and changed defaults (for example #115, #131, #204, #218,
  #270, #461; since 1.10.9 #537, #571, the read-only views #575, #601, #602 and #607, and
  the Headscale upgrade support in #873), new hints, warnings and more detailed error messages
  (for example #683, #690, #709, #738, #744, #791, #792, #800, #846, #865, #866), delete
  dialogs that list what still uses a record (#713, #736, #786), translations of new
  strings (#617, #619, #745), refactoring and clean-up (#477 to #491), documentation,
  dependency and base-image updates (also the Go update for six advisories in #871), and
  fixes to the build, CI or the tests themselves (#45, #85, #366, #606, #714, #828).
  Leaving these out lowers the share: most of them came with tests.
- **What counts as a regression test:** an automated test in the repository today that
  exercises the corrected behaviour: a Go test, a gateway Lua test (`gateway/test/`), a
  console test (`web/tests/`), a console end-to-end test (`web/e2e/tests/`, since 1.10.9) or a
  check in the integration suite (`deploy/dev/itest.sh`).
  All of them run in CI on every pull request. A test that merely touches the same code
  does not count; a fix with no test is listed as "no" with the reason.
- **Limits of this count:** some pull requests bundle many fixes (#125, #127, #188, #220).
  They count as one row and as tested because they added tests for their fixes, but not
  every individual fix inside them has a test of its own. Console (React) fixes have the
  weakest record: 23 of the 28 rows without a test are console-only changes, most of them
  display, wording and accessibility fixes.

## Security advisories

All six published advisories were fixed in 1.2.5 (#188); each has regression tests:

| Advisory | Summary | Regression tests |
|---|---|---|
| [GHSA-4hp4-7pv9-rjqw](https://github.com/corvus-gateway/corvus/security/advisories/GHSA-4hp4-7pv9-rjqw) | Request body inspection can be bypassed with crafted bodies | `gateway/test/body_test.lua` (multipart anomalies, charsets, encodings, item limits, HTTP/2 bodies) |
| [GHSA-m546-q688-m9mj](https://github.com/corvus-gateway/corvus/security/advisories/GHSA-m546-q688-m9mj) | Rate limits count each IPv6 address instead of each /64 | `compiler/ipv6_test.go` TestRenderClientKeyIPv6Prefix; `gateway/test/ipkey_test.lua` |
| [GHSA-2v7w-w9mf-qj9p](https://github.com/corvus-gateway/corvus/security/advisories/GHSA-2v7w-w9mf-qj9p) | Internal console key sent to proxy hosts that only share the console port | `compiler/console_test.go` TestRenderConsoleKeyOnlyForTheConsole, TestRenderRefusesStreamToConsole |
| [GHSA-8qrf-9qx8-86m5](https://github.com/corvus-gateway/corvus/security/advisories/GHSA-8qrf-9qx8-86m5) | SSO sign-in linked to existing accounts by email address only | `api/zz_sec_sso_link_test.go` TestZZSSOLinkFollowsSubject, TestZZSSOLinkNeedsVerifiedEmail, TestZZSSOLinkTrustEmail, TestZZSSOMissingSubject |
| [GHSA-2m32-prxh-97fp](https://github.com/corvus-gateway/corvus/security/advisories/GHSA-2m32-prxh-97fp) | Webhook URLs and DNS provider tokens could appear in error messages | `acme/redact_test.go` TestRedactError; `alerts/leak_test.go` TestSendErrorsHideWebhookSecrets, TestTransportErrorRedaction |
| [GHSA-47vq-qgrw-7r39](https://github.com/corvus-gateway/corvus/security/advisories/GHSA-47vq-qgrw-7r39) | Unauthenticated requests could grow the audit log without limit | `api/zz_sec_auth_limits_test.go` TestZZSignInInputLimits, TestZZPurgeRemovesOldAudit; `store/zz_identities_test.go` TestZZAuditLimitsAndPrune |

## Bug fixes and their tests

Go test paths are relative to `control/internal/` unless they start with another directory.

| Fix | Merged | Title | Test | Regression test |
|---|---|---|---|---|
| [#7](https://github.com/corvus-gateway/corvus/pull/7) | 2026-11-04 | NPM import: show the actual reason when the data path can't be read | yes | `npmimport/npmimport_test.go` TestReadExplainsMissingDatabase |
| [#53](https://github.com/corvus-gateway/corvus/pull/53) | 2026-11-04 | Access queue: answer API requests with 429, not 503, while they wait | yes | `traffic/window_test.go` TestWaitroomHeldNotRateLimited; `deploy/dev/itest.sh` (API request held by the queue answers 429) |
| [#76](https://github.com/corvus-gateway/corvus/pull/76) | 2026-11-05 | Console: fix recent activity separators, top paths per host and missing audit labels | no | none (console display fix) |
| [#79](https://github.com/corvus-gateway/corvus/pull/79) | 2026-11-05 | Security rules in Log mode no longer lead to automatic bans | yes | `autoban/autoban_test.go` TestLogRuleMatchesDoNotBan |
| [#90](https://github.com/corvus-gateway/corvus/pull/90) | 2026-11-06 | Certificates: reuse a saved DNS credential when its token is typed again | yes | `api/dns_credentials_test.go` TestDNSCredentialsAPI ("retyped saved token" case) |
| [#97](https://github.com/corvus-gateway/corvus/pull/97) | 2026-11-06 | Access queue: a lapsed turn keeps the visitor's place in line | yes | `gateway/test/waitroom_script_test.lua` (lapsed turn, next slot, abandoned turn cases) |
| [#103](https://github.com/corvus-gateway/corvus/pull/103) | 2026-11-06 | Access queue: keep the waiting page's return address on the same site | no | none (browser script in `gateway/html/wait.html`; no script test harness for the gateway pages yet) |
| [#105](https://github.com/corvus-gateway/corvus/pull/105) | 2026-11-06 | Advanced config: check root/alias after cleaning the path | yes | `validate/advanced_paths_test.go` TestAdvancedConfigWebRoot |
| [#107](https://github.com/corvus-gateway/corvus/pull/107) | 2026-11-06 | Console: trust the gateway's X-Forwarded-For only with its per-start key | yes | `api/realip_test.go` TestConsoleVisitorAddress (key cases) |
| [#109](https://github.com/corvus-gateway/corvus/pull/109) | 2026-11-06 | Refuse forward targets on Corvus's internal loopback ports | yes | `compiler/internal_target_test.go` TestInternalTarget, TestRenderRefusesInternalTargets |
| [#111](https://github.com/corvus-gateway/corvus/pull/111) | 2026-11-06 | Setup token: keep it when creating the admin fails; trim the preset value | yes | `auth/auth_test.go` TestSetupTokenSingleUse (restored token) |
| [#113](https://github.com/corvus-gateway/corvus/pull/113) | 2026-11-06 | Streams: listen on IPv6 too; cap how long old workers live after a reload | yes | `compiler/streams_test.go` TestRenderStreamsIPv6 |
| [#121](https://github.com/corvus-gateway/corvus/pull/121) | 2026-11-06 | Access queue: emergency release, idle POSTs, store restarts | yes | `compiler/waitroom_disabled_test.go` TestRenderDisabledRoom; `gateway/test/waitroom_script_test.lua` (store lost its state) |
| [#122](https://github.com/corvus-gateway/corvus/pull/122) | 2026-11-06 | Security hardening from code review | yes | `api/tokens_test.go` TestSessionOnlySettings; `netcfg/netcfg_test.go` TestNormalizeCIDRsMapped; `compiler/internal_target_test.go` |
| [#125](https://github.com/corvus-gateway/corvus/pull/125) | 2026-11-06 | Control plane: deploys, rollbacks, certificates, alerts, bans | yes | `alerts` TestErrorRateFlapping; `deploy/startup_test.go` TestEnsureCurrentKeepsVersions, TestReloadNotAccepted; `store` TestReplaceRecoveryCodesCAS; `traffic/source_test.go` TestEventsByIPSurvivesFlood — several fixes in one PR |
| [#127](https://github.com/corvus-gateway/corvus/pull/127) | 2026-11-06 | NPM import, config generation and security engine fixes | yes | `api/npm_protect_test.go` TestNPMImportKeepsProtection; `compiler` TestForceSSLWithOwnRootLocation; `compiler/toplevel_test.go` TestTopLevelDirective; `traffic` TestHostCapEvictsIdle, TestWindowIgnoresBanned — several fixes in one PR |
| [#129](https://github.com/corvus-gateway/corvus/pull/129) | 2026-11-06 | Console: keep edits, show errors, quieter audit log | yes | `api/alert_channel_keep_test.go` TestAlertChannelToggleKeepsMattermostOverrides — the console-only parts have no test |
| [#135](https://github.com/corvus-gateway/corvus/pull/135) | 2026-11-07 | Console: show failed renewals of still-valid certificates | no | none (console display fix) |
| [#137](https://github.com/corvus-gateway/corvus/pull/137) | 2026-11-07 | Users: an admin password reset deletes the user's API tokens | yes | `api/token_reset_test.go` TestPasswordResetRevokesTokens |
| [#139](https://github.com/corvus-gateway/corvus/pull/139) | 2026-11-07 | Access queue: remove a deleted queue's state from Valkey | yes | `live/live_test.go` TestForget |
| [#141](https://github.com/corvus-gateway/corvus/pull/141) | 2026-11-07 | Bans: automatic bans cover the IPv6 /64 | yes | `autoban/key_test.go` TestBanKeys, TestAutoBanIPv6Prefix; `gateway/test/ipkey_test.lua` |
| [#144](https://github.com/corvus-gateway/corvus/pull/144) | 2026-11-07 | Users: keep an active administrator under simultaneous changes | yes | `store/lastadmin_test.go` TestKeepingAdminConcurrent |
| [#145](https://github.com/corvus-gateway/corvus/pull/145) | 2026-11-07 | Sign-in: known browsers are not kept out by the account lock | yes | `api/device_test.go` TestKnownDeviceSkipsAccountLock |
| [#148](https://github.com/corvus-gateway/corvus/pull/148) | 2026-11-08 | Code scanning: path check on restore, hash-pinned docs dependencies | no | none (defence in depth behind a check that already had tests (TestStageRejects traversal cases); no input reaches the new check alone) |
| [#154](https://github.com/corvus-gateway/corvus/pull/154) | 2026-11-08 | Backup: reject entry names containing ".." before extracting | yes | `backup/backup_test.go` TestStageRejects/dots_in_a_name — test added in this audit; fails with the fix reverted |
| [#164](https://github.com/corvus-gateway/corvus/pull/164) | 2026-11-09 | Save traffic history before waiting for console requests on shutdown | no | none (ordering of shutdown steps in `main.run`) |
| [#166](https://github.com/corvus-gateway/corvus/pull/166) | 2026-11-09 | Explain the access queue page when JavaScript is off | no | none (static text of the waiting page) |
| [#168](https://github.com/corvus-gateway/corvus/pull/168) | 2026-11-09 | Inspect HTTP/2 bodies without Content-Length; don't auto-ban on the queue IP limit | yes | `gateway/test/body_test.lua` (HTTP/2 request without Content-Length, added in #188); `gateway/test/rules_request_test.lua` ("access queue answer 'ip-limit' is not bad behaviour", "invalid regex reported once at load") — the rules.lua cases were added in this audit; both fail with the fix reverted |
| [#170](https://github.com/corvus-gateway/corvus/pull/170) | 2026-11-09 | Fix double-counted traffic, renewed certificates after a failed redeploy and other control fixes | yes | `alerts` TestCertExpiryNotForNeverIssued; `certs/write_test.go` TestWriteReplacesPair; `compiler/accesslog_test.go` TestOwnAccessLogOnlyAtServerLevel |
| [#172](https://github.com/corvus-gateway/corvus/pull/172) | 2026-11-09 | Show failed deploys and row actions in the console; confirm bans and disabling users | no | none (console fix) |
| [#182](https://github.com/corvus-gateway/corvus/pull/182) | 2026-11-09 | Change your own password only on the Account page | yes | `api/zz_auth_users_test.go` TestZZUsersUpdate (own password refused) |
| [#184](https://github.com/corvus-gateway/corvus/pull/184) | 2026-11-09 | Fix repeated ban lift, setup token order, feed refresh of a deleted list; allow clearing optional fields | yes | `api/zz_clear_fields_test.go` TestClearOptionalFields; `api/zz_sec_bans_test.go`, `zz_auth_server_test.go`, `zz_sec_rules_test.go` (changed cases) |
| [#186](https://github.com/corvus-gateway/corvus/pull/186) | 2026-11-09 | Access queue: bind cookies to the browser, count each place in line once; IPv6 challenge passes by /64 | yes | `gateway/test/waitroom_token_test.lua`, `challenge_test.lua`, `waitroom_script_test.lua` (new places in line); `traffic/window_test.go` TestQueuedCountsNewPlacesOnly |
| [#188](https://github.com/corvus-gateway/corvus/pull/188) | 2026-11-10 | Hardening for 1.2.5 | yes | 39 tests, see the advisory table above — fixes the six published advisories |
| [#201](https://github.com/corvus-gateway/corvus/pull/201) | 2026-11-11 | DNS-01: wait up to 10 minutes for the record to propagate | yes | `acme/propagation_test.go` TestDNSPropagationTimeout |
| [#206](https://github.com/corvus-gateway/corvus/pull/206) | 2026-11-11 | Alerts: keep a retried delivery error on one log line | no | none (log formatting of a retried delivery) |
| [#211](https://github.com/corvus-gateway/corvus/pull/211) | 2026-11-12 | Rejected reload: report the gateway's error (e.g. a port in use) | yes | `gateway/errlog_test.go` TestErrLogKeepsSeriousLines, TestErrLogBounds; `hints/hints_test.go` TestNotAcceptedErrorMessage |
| [#220](https://github.com/corvus-gateway/corvus/pull/220) | 2026-11-15 | Stability and console fixes for 1.4.1 | yes | 47 tests, e.g. `cmd/corvus-control/degraded_test.go` TestGatewayBootFailure, TestStartRedisRetries; `acme` TestIssuedButNotRecordedIsNotOrderedAgain, TestHungOrderTimesOut; `backup/journal_test.go`; `gateway/test/bans_test.lua`, `accesslog_test.lua` — many fixes in one PR; not every one has its own test |
| [#239](https://github.com/corvus-gateway/corvus/pull/239) | 2026-11-18 | Review fixes for the connection check, upstream errors and internal endpoints | yes | `api` TestCheckConnectionLimits, TestCheckConnectionInternalByName, TestStatusKeySent; `conncheck` TestCheckAllAddresses, TestCheckRefuse; `gateway/test/bans_test.lua` (status key) |
| [#251](https://github.com/corvus-gateway/corvus/pull/251) | 2026-11-19 | Request log: review fixes for traffic sources and masked IPs | yes | `traffic/parse_test.go` TestParseTruncatedDatagram; `api` TestLogsSearchMaskedIPs; `gateway/test/accesslog_test.lua`; `deploy/dev/itest.sh` |
| [#269](https://github.com/corvus-gateway/corvus/pull/269) | 2026-11-22 | Hardening: limits and stricter checks from a code review | yes | `alerts` TestZonedLinkLocalRefused; `traffic` TestDayLogSizeCap, TestSourceSlotsBounded; `validate` TestAdvancedConfigFileWrites, TestAdvancedConfigWebRootDataDir; `gateway/test/body_test.lua` |
| [#272](https://github.com/corvus-gateway/corvus/pull/272) | 2026-11-23 | Compiler: keep the request's template name out of the error | yes | `compiler/staticpage_test.go` TestRenderStaticPageTemplates (unknown template) — assertion added in this audit; fails with the fix reverted |
| [#320](https://github.com/corvus-gateway/corvus/pull/320) | 2026-11-27 | Console: active alert titles in the console language | yes | `alerts/security_test.go` TestSecurityAlertsWithoutBlocking (subject), `zz_cov_alerts_test.go` — control-plane part; the console part has no test |
| [#324](https://github.com/corvus-gateway/corvus/pull/324) | 2026-11-27 | Korean console: no more '접속 대기열 대기열' | no | none (wording in the Korean console) |
| [#326](https://github.com/corvus-gateway/corvus/pull/326) | 2026-11-27 | DNS-01: look DNS zones up afresh for each order | yes | `hints/hints_test.go` TestACME ("zone walked up to the tld") — the hint; the zone lookup itself calls the DNS library |
| [#346](https://github.com/corvus-gateway/corvus/pull/346) | 2026-11-30 | Console: hide empty-state Add buttons from read-only users | no | none (console fix) |
| [#363](https://github.com/corvus-gateway/corvus/pull/363) | 2026-11-30 | fix(console): only report copied when domain copy succeeds | no | none (console fix) |
| [#385](https://github.com/corvus-gateway/corvus/pull/385) | 2026-12-01 | fix(web): hide certificate actions in the empty state from read-only users | no | none (console fix) |
| [#427](https://github.com/corvus-gateway/corvus/pull/427) | 2026-12-01 | fix(web): distinguish empty audit and event searches | no | none (console fix) |
| [#449](https://github.com/corvus-gateway/corvus/pull/449) | 2026-12-02 | Access queue: the API defaults queue_ttl to 300 s, like the console | yes | `api/zz_hosts_resources_test.go` (queue_ttl default) |
| [#451](https://github.com/corvus-gateway/corvus/pull/451) | 2026-12-02 | fix(web): fmtCompact moves to the next unit when rounding reaches 1000 | yes | `web/tests/units.test.mjs` (fmtCompact rounding to the next unit) |
| [#474](https://github.com/corvus-gateway/corvus/pull/474) | 2026-12-02 | Advanced config: one tokenizer for the root location and top-level directive checks | yes | `validate` TestAdvancedStatements; `compiler` TestTopLevelDirectiveTokens, TestHasRootLocationCases, TestNestedLocationInLocationSnippet |
| [#475](https://github.com/corvus-gateway/corvus/pull/475) | 2026-12-02 | SSO and alerts: one shared outbound dial guard | yes | `netcfg/ranges_test.go` TestBlockedDialAddr; `sso` TestCovDialGuard |
| [#476](https://github.com/corvus-gateway/corvus/pull/476) | 2026-12-02 | Console: an empty role is read-only, and the Traffic page no longer reads out the language code | yes | `web/tests/roleCaps.test.mjs` (empty role is read-only) |
| [#531](https://github.com/corvus-gateway/corvus/pull/531) | 2026-12-03 | Console: show exact timestamps on hover | no | none (console fix) |
| [#540](https://github.com/corvus-gateway/corvus/pull/540) | 2026-12-03 | Console: accessibility fixes, end-to-end suite with axe-core | yes | `web/e2e/tests/` (axe-core check of every screen and the gateway pages, keyboard paths, focus return), `web/tests/radio.test.mjs`, `chart.test.mjs` — the suite was added with the fixes |
| [#551](https://github.com/corvus-gateway/corvus/pull/551) | 2026-12-03 | Console: translate the chip remove button's screen reader label | no | none (console fix) |
| [#552](https://github.com/corvus-gateway/corvus/pull/552) | 2026-12-03 | Bans: show the Make permanent spinner only on the ban being changed | no | none (console fix) |
| [#553](https://github.com/corvus-gateway/corvus/pull/553) | 2026-12-03 | Console: say what the Bans, Rate limits and Certificates search boxes search | no | none (console fix) |
| [#570](https://github.com/corvus-gateway/corvus/pull/570) | 2026-12-03 | Console: menus, dialogs and the code boxes keep focus where the user is | yes | `web/e2e/tests/20-proxy-hosts.spec.ts` (focus back in the field after Keep editing), `60-shell.spec.ts` (code boxes cleared, focus on the first box) — the menu reopening fix has no test of its own |
| [#554](https://github.com/corvus-gateway/corvus/pull/554) | 2026-12-04 | Console: make a disabled TagInput look read-only | no | none (console fix) |
| [#574](https://github.com/corvus-gateway/corvus/pull/574) | 2026-12-04 | Console: copying keeps focus where the user is | yes | `web/tests/clipboard.test.mjs` (fallback without touching focus or selection) |
| [#592](https://github.com/corvus-gateway/corvus/pull/592) | 2026-12-04 | Console: label the sso_unlinked and reset_local audit verbs | yes | `web/tests/auditLabels.test.mjs` (a label for every audit action the server writes, added in #603) |
| [#598](https://github.com/corvus-gateway/corvus/pull/598) | 2026-12-05 | Console: identify row action menus by record name | yes | `web/tests/rowMenuLabels.test.mjs` (RowMenu requires a record label, no generic fallback; added in #682) |
| [#599](https://github.com/corvus-gateway/corvus/pull/599) | 2026-12-05 | Managed rules: report oversized uploads | yes | `api/zz_hosts_settings_test.go` TestZZHManagedRules (oversized bundle answers 413 too_large) |
| [#608](https://github.com/corvus-gateway/corvus/pull/608) | 2026-12-05 | Login page: refuse dot segments with path parameters under paths without sign-in | yes | `gateway/test/login_test.lua` (dot segment with path parameter refused) |
| [#609](https://github.com/corvus-gateway/corvus/pull/609) | 2026-12-05 | Body inspection: read JSON values with lone surrogate escapes | yes | `gateway/test/body_test.lua` (lone UTF-16 surrogates) |
| [#610](https://github.com/corvus-gateway/corvus/pull/610) | 2026-12-05 | Access queue: keep the cookie-check redirect on the same host | yes | `gateway/test/waitroom_access_test.lua` (cookie check redirects to a path on this host only) |
| [#611](https://github.com/corvus-gateway/corvus/pull/611) | 2026-12-05 | Security rules: match Unicode regular expressions the way they were validated | yes | `gateway/test/rules_test.lua` (`\p{Han}`, `\x{4e2d}`, Hangul class) |
| [#612](https://github.com/corvus-gateway/corvus/pull/612) | 2026-12-05 | Sign-in users: save users and groups in one transaction and drop repeated IDs | yes | `api/signin_test.go` TestSigninRepeatedIDsAPI; `store/signin_test.go` TestSigninSaveIsAtomic |
| [#613](https://github.com/corvus-gateway/corvus/pull/613) | 2026-12-05 | Proxy hosts: keep protections with an own location /, let advanced timeouts win | yes | `compiler/rootlocation_test.go` TestRootLocationKeepsProtections; `compiler/limits_test.go` (advanced timeouts) |
| [#614](https://github.com/corvus-gateway/corvus/pull/614) | 2026-12-05 | ACME, console certificate: wait out long DNS propagation and pick up new CORVUS_ADMIN_HOSTS | yes | `acme/propagation_test.go` TestDNSPropagationTimeout (order timeout covers the wait); `certs/zz_cov_certs_test.go` TestCovEnsureSelfSigned (host added later) |
| [#615](https://github.com/corvus-gateway/corvus/pull/615) | 2026-12-05 | Alerts, auto bans: count host alerts and scanner re-bans from complete data | yes | `traffic/eventcounts_test.go` TestEventCountsSurviveDisplayRing, TestIPCountsKeepCountingWhenMinuteFull; `autoban` TestScannerRebannedAfterBanEnds, TestWindowAtMostOneHour; `alerts/window_test.go` |
| [#616](https://github.com/corvus-gateway/corvus/pull/616) | 2026-12-05 | Console: keep unsaved edits on reloads and ask before closing changed forms | yes | `web/tests/formSync.test.mjs`; `web/e2e/tests/30-security.spec.ts` (refreshing the Cloudflare list keeps unsaved edits) |
| [#620](https://github.com/corvus-gateway/corvus/pull/620) | 2026-12-06 | Translations: Spanish console addresses the user as usted throughout | no | none (wording in the Spanish console) |
| [#644](https://github.com/corvus-gateway/corvus/pull/644) | 2026-12-06 | Active alerts: plain links instead of a button inside a link | no | none (console fix) |
| [#661](https://github.com/corvus-gateway/corvus/pull/661) | 2026-12-07 | Managed rules: say when a downloaded bundle is larger than 8 MB | yes | `sigs/zz_cov_sigs_test.go` TestGetBundleSizeLimit |
| [#682](https://github.com/corvus-gateway/corvus/pull/682) | 2026-12-07 | Name the record on Streams, Redirection hosts and Access queue Actions buttons | yes | `web/tests/rowMenuLabels.test.mjs` |
| [#684](https://github.com/corvus-gateway/corvus/pull/684) | 2026-12-07 | Streams: show danger badge with tooltip for failed TLS certificates | yes | `web/tests/streams.test.mjs` (streamCertBadge) |
| [#685](https://github.com/corvus-gateway/corvus/pull/685) | 2026-12-07 | Console: prevent accidental dismissal of one-time secret dialogs | yes | `web/tests/dialogDismiss.test.mjs` |
| [#687](https://github.com/corvus-gateway/corvus/pull/687) | 2026-12-07 | Sign-in: translate invalid email or password and other sign-in failures | yes | `web/tests/signinErrors.test.mjs` |
| [#692](https://github.com/corvus-gateway/corvus/pull/692) | 2026-12-07 | Fix deploy message Enter key, View files spinner and translated author label | yes | `web/tests/deployAuthor.test.mjs` |
| [#693](https://github.com/corvus-gateway/corvus/pull/693) | 2026-12-07 | Console: show a copy failure toast on token, password, recovery code and SSO copy buttons | yes | `web/tests/copyFeedback.test.mjs` |
| [#739](https://github.com/corvus-gateway/corvus/pull/739) | 2026-12-07 | Users and Account: submit password reset and two-step verification disable modals on Enter | yes | `web/tests/modalEnterSubmit.test.mjs` |
| [#740](https://github.com/corvus-gateway/corvus/pull/740) | 2026-12-07 | Dashboard: show card load errors instead of empty states | yes | `web/tests/dashboardCardErrors.test.mjs` |
| [#753](https://github.com/corvus-gateway/corvus/pull/753) | 2026-12-07 | i18n: translate the hardcoded console words in three places | no | none (console fix) |
| [#754](https://github.com/corvus-gateway/corvus/pull/754) | 2026-12-07 | i18n: translate the MFA and setup error messages | yes | `web/tests/signinErrors.test.mjs` (two-step and setup messages) |
| [#755](https://github.com/corvus-gateway/corvus/pull/755) | 2026-12-07 | Audit log: show the category filter in words, not internal names | no | none (console fix) |
| [#784](https://github.com/corvus-gateway/corvus/pull/784) | 2026-12-08 | Traffic: show the export spinner only on the clicked button | no | none (console fix) |
| [#797](https://github.com/corvus-gateway/corvus/pull/797) | 2026-12-08 | Dashboard: name the target of each View all link | no | none (console fix) |
| [#799](https://github.com/corvus-gateway/corvus/pull/799) | 2026-12-08 | Console: keep dialogs open when Escape belongs to an IME composition | yes | `web/tests/dialogDismiss.test.mjs` (IME composition) |
| [#826](https://github.com/corvus-gateway/corvus/pull/826) | 2026-12-09 | Chinese console: full-width punctuation and one access-queue term | no | none (wording in the Chinese console) |
| [#829](https://github.com/corvus-gateway/corvus/pull/829) | 2026-12-09 | Command line: handle help and version before starting Corvus | yes | `cmd/corvus-control/command_test.go` TestCommand, TestUsageListsCommands |
| [#830](https://github.com/corvus-gateway/corvus/pull/830) | 2026-12-09 | Console: use the console locale for decimals everywhere | yes | `web/tests/units.test.mjs` (locale-aware decimal marks) |
| [#843](https://github.com/corvus-gateway/corvus/pull/843) | 2026-12-10 | Console: use the two-step verification term in the SSO sign-in note | no | none (wording in the console) |
| [#844](https://github.com/corvus-gateway/corvus/pull/844) | 2026-12-10 | Console: use sign in terminology on the sign-in screen | no | none (wording in the console) |
| [#845](https://github.com/corvus-gateway/corvus/pull/845) | 2026-12-10 | Audit log: say which entry each Details button belongs to | yes | `web/tests/auditDetailsLabel.test.mjs` |
| [#868](https://github.com/corvus-gateway/corvus/pull/868) | 2026-12-10 | Chinese console: use 两步验证 in the SSO two-step note | no | none (wording in the Chinese console) |
| [#870](https://github.com/corvus-gateway/corvus/pull/870) | 2026-12-10 | Startup: stop with a clear message when only one of CORVUS_ADMIN_CERT and CORVUS_ADMIN_KEY is set | yes | `cmd/corvus-control/admincert_test.go` TestAdminCertPaths, TestAdminCertPathsWarnings |
| [#873](https://github.com/corvus-gateway/corvus/pull/873) | 2026-12-11 | Security hardening: cross-site sign-in, Secure console cookies behind a proxy | yes | `gateway/test/rules_request_test.lua` (sign-in from another site or a sibling subdomain refused, Referrer-Policy); `api/realip_test.go` TestSecureCookieBehindTrustedProxy — the non-WebSocket upgrades in the same PR are a new feature |

## Tests written during this audit

Three fixes had no test of their own. Each new test was run against the code with the fix
taken out again, to confirm that it fails there and passes with the fix:

| Fix | Test | Without the fix |
|---|---|---|
| #154 backup entry names containing ".." | `control/internal/backup/backup_test.go` TestStageRejects/dots_in_a_name | `want ErrInvalid, got <nil>` |
| #168 the queue's per-IP limit is not bad behaviour | `gateway/test/rules_request_test.lua` "access queue answer 'ip-limit' is not bad behaviour" | counted (`got: 1`) |
| #168 invalid regular expressions are detected | `gateway/test/rules_request_test.lua` "invalid regex reported once at load" | not reported (`got: 0`) |
| #272 template name kept out of the error | `control/internal/compiler/staticpage_test.go` TestRenderStaticPageTemplates | `the error repeats the requested template name` |

## Keeping it up

[CONTRIBUTING.md](../../CONTRIBUTING.md) asks for a test that fails without the fix in every
bug-fix pull request, and reviewers check for it. This file is updated when a release is
prepared: new bug-fix pull requests are added with their tests, and the share is recomputed.
