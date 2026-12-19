-- Micro-benchmark for security exceptions (not run by CI). From the repository root:
--   luajit gateway/test/exceptions_bench.lua [exceptions]
-- Checks the ADR-010 budgets:
--   - a host without exceptions does no extra work (nothing is marked for evaluation);
--   - with 100 exceptions on the host (default), evaluating them for a request that none
--     of them match takes p50 <= 20 us, also when every path condition holds and the raw
--     path guard runs for each.
-- Each exception has a path condition (under, eq) and a method or address condition, the
-- shape the console writes. Regular expressions are left out: ngx.re needs nginx.
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
ngx.re = { find = function(s, p) return s:find(p) end }
local cond = require("corvus.cond")
local exc = require("corvus.exceptions")
local args = require("corvus.args")

local N = tonumber(arg[1]) or 100
local REQ = { uri = "/shop/products/42/reviews", method = "POST", bin = "\203\0\113\7" }
-- fields are read once per request and cached in ctx, as corvus/rules.lua does
cond.hooks(function(ctx, c)
  if c.f == "http.path_normalized" then
    local p = ctx.path
    if not p then
      p = args.path(REQ.uri)
      ctx.path = p
    end
    return p
  end
  if c.f == "http.method" then return REQ.method end
  if c.f == "ip.src" then return REQ.bin end
end, function() return false end)
ngx.var = { request_uri = REQ.uri, corvus_exc = "" }
T.set_time(1800000000)

local list = {}
for i = 1, N do
  local path = i % 2 == 0 and { f = "http.path_normalized", op = "under", v = { "/api/v" .. i } }
    or { f = "http.path_normalized", op = "eq", v = { "/hook/" .. i } }
  local other = i % 3 == 0 and { f = "ip.src", op = "in", v = { "c0000200/24" } }
    or { f = "http.method", op = "in", v = { "GET" } }
  list[i] = { id = i, m = { { path, other } }, skip = { "challenge", "exploits:sqli" } }
end
local compiled = exc.compile(list)

local function p50(fn, rounds, per)
  local t = {}
  for r = 1, rounds do
    local s = os.clock()
    for _ = 1, per do
      fn()
    end
    t[r] = (os.clock() - s) / per * 1e6
  end
  table.sort(t)
  return t[math.floor(rounds / 2) + 1]
end

-- no exceptions on the host: nothing pending, nothing evaluated
local none = {}
local ctx = {}
exc.pending(ctx, none, {})
assert(ctx.__exc == nil, "a host without exceptions marks nothing for evaluation")
local idle = p50(function()
  local c = {}
  exc.pending(c, none, {})
  exc.skipped(c, "challenge")
end, 101, 2000)

local full = p50(function()
  local c = {}
  exc.pending(c, compiled, {})
  exc.eval(c)
  assert(c.__skip == nil)
end, 101, 200)

-- every path condition holds (the raw-path guard runs each time), the second does not
local guarded = {}
for i = 1, N do
  guarded[i] = {
    id = i,
    m = { { { f = "http.path_normalized", op = "under", v = { "/shop" } }, { f = "http.method", op = "in", v = { "GET" } } } },
    skip = { "challenge" },
  }
end
guarded = exc.compile(guarded)
local worst = p50(function()
  local c = {}
  exc.pending(c, guarded, {})
  exc.eval(c)
  assert(c.__skip == nil)
end, 101, 200)

print(string.format("no exceptions: %.3f us per request", idle))
print(string.format("%d exceptions, none matching: p50 %.2f us per request", N, full))
print(string.format("%d exceptions, every path condition holding: p50 %.2f us per request", N, worst))
if N == 100 and (full > 20 or worst > 20) then
  print("FAIL: over the 20 us budget")
  os.exit(1)
end
