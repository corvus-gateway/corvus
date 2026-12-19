-- Corvus verified bots (ADR-011): is a request whose User-Agent claims a search engine
-- crawler or uptime monitor of the catalogue really that bot?
--
-- corvus-control renders the catalogue into rules.json "bots" (control/internal/bots):
-- every bot's User-Agent tokens and its published networks as a range file
-- (corvus/iplist.lua). Nothing is downloaded at run time.
--
-- Verdicts ($corvus_bot "<verdict>:<bot id>", set only when a check asked for one):
--   v  verified  the client address is in the bot's published networks, or (reverse DNS
--               on) its reverse DNS name ends in one of the bot's domains and that name
--               resolves back to the address (FCrDNS)
--   f  fake      definite evidence only: outside the networks of a snapshot younger than
--               its limit (30 days) with reverse DNS off, or reverse DNS answered no
--               name, a name of another domain, or a name that does not resolve back
--   u  unknown   the bot's list is unusable, the snapshot is too old, the reverse DNS
--               check failed (timeout, SERVFAIL) or was over a budget below (fail-open)
--   p  pending   the reverse DNS check runs in the background; ask again shortly
-- A request whose User-Agent claims no catalogue bot gets no verdict.
--
-- Reverse DNS (opt-in, rules.json "rdns" with a name server "ns") runs in a timer
-- (ngx.timer.at, resty.dns.resolver) and is bounded, because the client chooses which
-- name servers the PTR lookup reaches:
--   - 2 s per query, one retransmission; at most 2 PTR names of at most 253 bytes, at
--     most 8 forward answers
--   - verdicts cached in lua_shared_dict corvus_bot_dns: verified 24 h, fake 6 h,
--     unknown 5 min
--   - at most RDNS_RATE new lookups per second and RDNS_INFLIGHT running per node, and
--     one lookup per client key (IPv4 address, IPv6 /64) every 5 minutes; over a budget
--     the verdict is unknown
--   - requests for an address whose lookup is running get "pending" without a new one

local iplist = require("corvus.iplist")
local ipkey = require("corvus.ipkey")
local limiter = require("corvus.limiter")

local byte, sub, lower, find, gsub = string.byte, string.sub, string.lower, string.find, string.gsub
local type, ipairs, tonumber, tostring, concat = type, ipairs, tonumber, tostring, table.concat

local _M = {}

-- Reverse DNS budgets and cache lifetimes (seconds).
_M.RDNS_RATE = { name = "rdns", rate = 20, burst = 20 } -- new lookups per node (corvus/limiter.lua)
_M.RDNS_INFLIGHT = 32
_M.RDNS_PER_KEY = 300
_M.TTL = { v = 86400, f = 21600, u = 300 }
_M.TIMEOUT_MS = 2000
_M.MAX_PTR, _M.MAX_NAME, _M.MAX_FWD = 2, 253, 8
local PENDING_TTL = 15 -- longer than the slowest lookup (4 queries × 2 tries × 2 s)
local INFLIGHT_TTL = 60 -- the in-flight count's safety: a worker that died mid-lookup

local B -- rules.json "bots", compiled (see init); nil: verified bots are not in use

-- PCRE alternation of the tokens: lower-case literals, everything but letters and
-- digits escaped.
local function token_re(tokens)
  local parts = {}
  for i, t in ipairs(tokens) do
    parts[i] = gsub(t, "[^%w]", "\\%0")
  end
  return "(?:" .. concat(parts, "|") .. ")"
end

-- init(cfg): rules.json "bots" (or nil). Opens every bot's range file; one that cannot be
-- opened disables that bot only (its claims get "unknown"), with a warning.
function _M.init(cfg)
  B = nil
  if type(cfg) ~= "table" or type(cfg.list) ~= "table" then return end
  local by_token, tokens, bots = {}, {}, {}
  for _, b in ipairs(cfg.list) do
    if type(b) == "table" and type(b.id) == "string" and type(b.tokens) == "table" then
      local bot = { id = b.id, rdns = {} }
      local l = type(b.l) == "table" and b.l or {}
      local list, err = nil, "no file"
      if type(l.p) == "string" then
        list, err = iplist.open(l.p, l.h)
      end
      if list then
        bot.list = list
      else
        ngx.log(
          ngx.WARN,
          "corvus verified bots: the networks of ",
          b.id,
          " are unusable (",
          tostring(err),
          "); its claims are not verified"
        )
      end
      for _, s in ipairs(type(b.rdns) == "table" and b.rdns or {}) do
        if type(s) == "string" and s ~= "" then bot.rdns[#bot.rdns + 1] = lower(s) end
      end
      for _, t in ipairs(b.tokens) do
        if type(t) == "string" and #t >= 6 then
          t = lower(t)
          by_token[t] = bot
          tokens[#tokens + 1] = t
        end
      end
      bots[#bots + 1] = bot
    end
  end
  if #tokens == 0 then return end
  local ns = type(cfg.ns) == "table" and cfg.ns or nil
  local host = ns and type(ns.host) == "string" and ns.host or nil
  -- The cosocket takes an IPv6 address only in brackets ("::1" reads as a port).
  if host and host:find(":", 1, true) and host:sub(1, 1) ~= "[" then host = "[" .. host .. "]" end
  B = {
    re = token_re(tokens),
    by_token = by_token,
    bots = bots,
    generated = tonumber(cfg.generated) or 0,
    max_age = tonumber(cfg.max_age) or 0,
    rdns = cfg.rdns == true and host ~= nil,
    ns = host and { host, tonumber(ns.port) or 53 } or nil,
  }
end

-- in_use: whether verified bots are configured.
function _M.in_use() return B ~= nil end

-- claim(ctx): the catalogue bot the request's User-Agent claims, or nil (one regular
-- expression over every token, once per request: cached in ctx).
function _M.claim(ctx)
  local c = ctx.__bot
  if c ~= nil then return c or nil end
  c = false
  local ua = B and ngx.var.http_user_agent
  if ua then
    local m = ngx.re.match(ua, B.re, "joi")
    if m then c = B.by_token[lower(m[0])] or false end
  end
  ctx.__bot = c
  return c or nil
end

-- fresh: the snapshot is young enough to call a claim from outside its networks fake.
local function fresh(now) return B.generated > 0 and now - B.generated <= B.max_age end

-- ------------------------------------------------------------------ reverse DNS

-- arpa(ip): the PTR name of an address ("192.0.2.1" → "1.2.0.192.in-addr.arpa").
function _M.arpa(ip)
  if find(ip, ":", 1, true) then
    local full = ipkey.v6_prefix(ip, 8)
    if not full then return nil end
    local nib = {}
    local hex = gsub(full, ":", "")
    for i = #hex, 1, -1 do
      nib[#nib + 1] = sub(hex, i, i)
    end
    return concat(nib, ".") .. ".ip6.arpa"
  end
  local a, b, c, d = ip:match("^(%d+)%.(%d+)%.(%d+)%.(%d+)$")
  if not a then return nil end
  return d .. "." .. c .. "." .. b .. "." .. a .. ".in-addr.arpa"
end

-- suffix_ok(name, suffixes): the name (a trailing dot is ignored) is one of the domains
-- or a name under one, on a label boundary ("crawl-1.googlebot.com" for googlebot.com,
-- not "evilgooglebot.com" or "googlebot.com.evil.net").
function _M.suffix_ok(name, suffixes)
  if type(name) ~= "string" or #name == 0 or #name > _M.MAX_NAME + 1 then return false end
  name = lower(name)
  if byte(name, #name) == 46 then name = sub(name, 1, #name - 1) end
  for _, s in ipairs(suffixes) do
    if name == s then return true end
    local n = #name - #s
    if n > 1 and byte(name, n) == 46 and sub(name, n + 1) == s then return true end
  end
  return false
end

-- same address: canonical forms compared (IPv6 written differently by the resolver).
local function same_ip(a, b)
  if a == b then return true end
  if find(a, ":", 1, true) and find(b, ":", 1, true) then
    local x, y = ipkey.v6_prefix(a, 8), ipkey.v6_prefix(b, 8)
    return x ~= nil and x == y
  end
  return false
end

-- query(r, name, qtype): the answers of type qtype (up to max), or nil and the verdict
-- for a failure: "f" for a name that does not exist, "u" for anything else.
local function query(r, name, qtype, max)
  local ans, err = r:query(name, { qtype = qtype })
  if not ans then return nil, "u", err end
  if ans.errcode then
    if ans.errcode == 3 then return nil, "f", "NXDOMAIN" end
    return nil, "u", ans.errstr or ("rcode " .. tostring(ans.errcode))
  end
  local out = {}
  for _, a in ipairs(ans) do
    if a.type == qtype then
      out[#out + 1] = a
      if #out >= max then break end
    end
  end
  return out
end

-- fcrdns(r, ip, suffixes) → "v" | "f" | "u": forward-confirmed reverse DNS with the
-- resolver r (resty.dns.resolver).
function _M.fcrdns(r, ip, suffixes)
  local name = _M.arpa(ip)
  if not name then return "u" end
  local ptrs, why = query(r, name, r.TYPE_PTR, _M.MAX_PTR)
  if not ptrs then return why end
  local v6 = find(ip, ":", 1, true) ~= nil
  local result = "f" -- no name, or no name in the bot's domains
  for _, p in ipairs(ptrs) do
    local host = p.ptrdname
    if _M.suffix_ok(host, suffixes) then
      local addrs, fwhy = query(r, host, v6 and r.TYPE_AAAA or r.TYPE_A, _M.MAX_FWD)
      if addrs then
        for _, a in ipairs(addrs) do
          if type(a.address) == "string" and same_ip(a.address, ip) then return "v" end
        end
      elseif fwhy == "u" then
        result = "u"
      end
    end
  end
  return result
end

local function dict() return ngx.shared.corvus_bot_dns end

-- lookup: the timer that runs one check and stores its verdict.
local function lookup(premature, id, ip, suffixes, ns)
  local d = dict()
  local v = "u"
  if not premature then
    local ok, res = pcall(function()
      local resolver = require("resty.dns.resolver")
      local r, err = resolver:new({ nameservers = { ns }, retrans = 2, timeout = _M.TIMEOUT_MS, no_random = true })
      if not r then error(err) end
      return _M.fcrdns(r, ip, suffixes)
    end)
    if ok then
      v = res
    else
      ngx.log(ngx.WARN, "corvus verified bots: reverse DNS check of ", ip, " failed: ", tostring(res))
    end
  end
  d:set("c:" .. id .. "|" .. ip, v, _M.TTL[v])
  d:delete("q:" .. id .. "|" .. ip)
  d:incr("n", -1)
end

-- rdns(bot, ip, now): the cached verdict, "p" when a check runs (started now if the
-- budgets allow), or "u" over a budget.
local function rdns(bot, ip, now)
  local d = dict()
  if not d then return "u" end
  local key = bot.id .. "|" .. ip
  local v = d:get("c:" .. key)
  if v then return v end
  if d:get("q:" .. key) then return "p" end
  -- one lookup per client key and 5 minutes, then the node's rate and in-flight budgets
  if not d:add("k:" .. ipkey.client(ip), true, _M.RDNS_PER_KEY) then return "u" end
  if not limiter.take(d, _M.RDNS_RATE, "node", 1, now) then return "u" end
  local n = d:incr("n", 1, 0, INFLIGHT_TTL)
  if not n or n > _M.RDNS_INFLIGHT then
    if n then d:incr("n", -1) end
    return "u"
  end
  if not d:add("q:" .. key, true, PENDING_TTL) then
    d:incr("n", -1)
    return "p"
  end
  local ok, err = ngx.timer.at(0, lookup, bot.id, ip, bot.rdns, B.ns)
  if not ok then
    d:delete("q:" .. key)
    d:incr("n", -1)
    ngx.log(ngx.WARN, "corvus verified bots: reverse DNS check not started: ", tostring(err))
    return "u"
  end
  return "p"
end

-- verdict(ctx, bot): "v" | "f" | "u" | "p" for the request (once per request, cached in
-- ctx), also written to $corvus_bot.
function _M.verdict(ctx, bot)
  local v = ctx.__botv
  if v then return v end
  local ip, bin = ipkey.remote()
  local now = ngx.time()
  if not bot.list or not bin then
    v = "u"
  elseif iplist.has(bot.list, bin) then
    v = "v"
  elseif B.rdns and #bot.rdns > 0 then
    v = rdns(bot, ip, ngx.now())
  elseif fresh(now) then
    v = "f"
  else
    v = "u"
  end
  ctx.__botv = v
  ngx.var.corvus_bot = v .. ":" .. bot.id
  return v
end

-- check(ctx): the verdict of the request's bot claim, or nil without a claim.
function _M.check(ctx)
  local bot = _M.claim(ctx)
  if not bot then return nil end
  return _M.verdict(ctx, bot)
end

-- Exposed for tests.
_M._lookup = lookup

return _M
