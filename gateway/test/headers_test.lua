-- Unit tests for corvus/headers.lua (cookie flags and the header filter). Run with plain LuaJIT from the
-- repository root (CI lua job):  luajit gateway/test/headers_test.lua
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
local eq = T.eq
local headers = require("corvus.headers")
local flags = headers.cookie_flags

eq(flags("sid=abc; Path=/", false), "sid=abc; Path=/; HttpOnly; SameSite=Lax", "plain cookie over HTTP")
eq(flags("sid=abc; Path=/", true), "sid=abc; Path=/; HttpOnly; SameSite=Lax; Secure", "plain cookie over HTTPS")
eq(flags("sid=abc", true), "sid=abc; HttpOnly; SameSite=Lax; Secure", "bare cookie")
eq(flags("sid=abc; Path=/;", false), "sid=abc; Path=/; HttpOnly; SameSite=Lax", "trailing semicolon")
eq(
  flags("sid=abc; Secure; HttpOnly; SameSite=Strict", true),
  "sid=abc; Secure; HttpOnly; SameSite=Strict",
  "complete cookie untouched"
)
eq(
  flags("sid=abc; secure; httponly; samesite=none", true),
  "sid=abc; secure; httponly; samesite=none",
  "case-insensitive attributes"
)
eq(flags("sid=abc;HTTPONLY", true), "sid=abc;HTTPONLY; SameSite=Lax; Secure", "keeps existing HttpOnly without space")
eq(flags("sid=abc; SameSite = None", true), "sid=abc; SameSite = None; HttpOnly; Secure", "SameSite with spaces")
-- The cookie's own name is not an attribute: a cookie called "HttpOnly" still gets the flag.
eq(flags("HttpOnly=1", false), "HttpOnly=1; HttpOnly; SameSite=Lax", "cookie named like an attribute")
-- Commas in Expires must not split the cookie.
eq(
  flags("a=1; Expires=Wed, 21 Oct 2026 07:28:00 GMT", false),
  "a=1; Expires=Wed, 21 Oct 2026 07:28:00 GMT; HttpOnly; SameSite=Lax",
  "Expires with comma"
)
eq(flags("", true), "", "empty value")
eq(flags(nil, true), nil, "nil value")

-- ---------------------------------------------------------------- header_filter
local function filter(level, h, https)
  ngx.header = h
  ngx.var = { https = https and "on" or "" }
  headers.header_filter(level)
  return h
end
local h = filter("off", { ["X-Powered-By"] = "PHP/8.3" })
eq(h["X-Powered-By"], "PHP/8.3", "off: nothing is changed")
eq(h["X-Content-Type-Options"], nil, "off: nothing is added")
eq(filter(nil, {})["X-Frame-Options"], nil, "unknown level: nothing is added")

h = filter("basic", { ["X-Powered-By"] = "PHP/8.3", ["X-Frame-Options"] = "DENY", ["Set-Cookie"] = "sid=abc" })
eq(h["X-Powered-By"], nil, "basic: X-Powered-By removed")
eq(h["X-Content-Type-Options"], "nosniff", "basic: nosniff added")
eq(h["X-Frame-Options"], "DENY", "the application's own header wins")
eq(h["Referrer-Policy"], "strict-origin-when-cross-origin", "basic: Referrer-Policy added")
eq(h["Permissions-Policy"], "browsing-topics=()", "basic: Permissions-Policy added")
eq(h["Content-Security-Policy-Report-Only"], nil, "basic: no CSP")
eq(h["Set-Cookie"], "sid=abc", "basic: cookies untouched")

h = filter("strict", { ["Cross-Origin-Opener-Policy"] = "unsafe-none" }, true)
eq(h["Content-Security-Policy-Report-Only"] ~= nil, true, "strict: report-only CSP added")
eq(h["Cross-Origin-Opener-Policy"], "unsafe-none", "strict: existing COOP kept")
eq(h["X-Content-Type-Options"], "nosniff", "strict includes basic")
eq(h["Set-Cookie"], nil, "strict: no cookie, nothing to flag")
h = filter("strict", { ["Set-Cookie"] = "sid=abc; Path=/" }, true)
eq(h["Set-Cookie"], "sid=abc; Path=/; HttpOnly; SameSite=Lax; Secure", "strict over HTTPS: one cookie flagged")
h = filter("strict", { ["Set-Cookie"] = { "a=1", "b=2; HttpOnly; SameSite=None; Secure" } }, false)
eq(h["Set-Cookie"][1], "a=1; HttpOnly; SameSite=Lax", "strict over HTTP: no Secure")
eq(h["Set-Cookie"][2], "b=2; HttpOnly; SameSite=None; Secure", "strict: a complete cookie is left alone")

T.done("headers_test")
