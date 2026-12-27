-- Corvus (Corvus) — waiting room enforcement in the OpenResty data plane.
--
-- Request path cost:
--   * valid admission token, younger than `refresh` s  → local HMAC check only (no Redis)
--   * older token                                      → 1 Redis heartbeat, token re-issued
--   * no/invalid token                                 → 1 Redis "enter" (admit or queue)
-- An unreachable Redis follows the room's fail policy ("open" | "closed"); a slow one
-- is treated as overload ("busy"). A holder of a still-valid admission token is always
-- let through.

local redis = require("resty.redis")
local cjson = require("cjson.safe")
local challenge = require("corvus.challenge")
local crypto = require("corvus.crypto")
local ipkey = require("corvus.ipkey")

local ngx = ngx
local _M = {}

local NOT_FOUND, ACTIVE, _WAITING, FULL, LIMITED = 0, 1, 2, 4, 5 -- result codes of gateway/redis/waitroom.lua
local PROMOTE_MAX = 200
local COOKIE_PREFIX = "corvus_"

local SECRET, DEBUG_KEY, REDIS_HOST, REDIS_PORT, REDIS_USER, REDIS_PASS
local hmac_key, CURRENT, KEYS -- defined in the token section below
local SCRIPT, SCRIPT_SHA
local ROOMS = {}

local DEFAULTS = {
  capacity = 500, -- max concurrently admitted sessions
  active_ttl = 120, -- s; an admitted session with no request for this long frees its slot
  grant_ttl = 30, -- s; time a promoted waiter has to come back and claim the slot
  queue_ttl = 300, -- s; a waiter that stops polling for this long loses its place
  refresh = 15, -- s; token age after which the gateway re-checks Redis (revocation lag)
  admit_rate = 0, -- admissions per second (0 = unlimited, capacity only)
  fail = "open", -- behaviour when Redis is unavailable: "open" | "closed"
  poll_min = 3, -- s; suggested poll interval near the front of the line
  poll_max = 30, -- s; suggested poll interval far back in the line
  max_queue = 100000, -- waiters per room; beyond this new visitors get 429 (protects Redis memory)
  max_new_per_ip = 60, -- new queue entries per client IP per minute, across all gateways (0 = unlimited)
  shuffle_window = 10, -- s; visitors arriving this soon after the line forms are put in random order (0 = off)
  bind_ip = false, -- also bind queue and admission tokens to the client's network (/24, IPv6 /48)
}

-- ---------------------------------------------------------------- init

local function read_file(path)
  local f, err = io.open(path, "rb")
  if not f then error("corvus: cannot read " .. path .. ": " .. tostring(err)) end
  local data = f:read("*a")
  f:close()
  return data
end

-- policy_path: the policy.json of the configuration version being loaded
-- (falls back to $CORVUS_POLICY_FILE, then /etc/corvus/policy.json).
function _M.init(policy_path)
  SECRET = os.getenv("CORVUS_WR_SECRET")
  if not SECRET or #SECRET < 32 then error("corvus: CORVUS_WR_SECRET must be set (at least 32 characters)") end
  CURRENT = hmac_key(SECRET)
  KEYS = { [CURRENT.kid] = CURRENT }
  local prev = os.getenv("CORVUS_WR_SECRET_PREV")
  if prev and #prev >= 32 then
    local pk = hmac_key(prev)
    KEYS[pk.kid] = pk
  end
  DEBUG_KEY = os.getenv("CORVUS_DEBUG_KEY")
  if DEBUG_KEY == "" then DEBUG_KEY = nil end
  REDIS_HOST = os.getenv("CORVUS_REDIS_HOST") or "redis"
  local raw_port = os.getenv("CORVUS_REDIS_PORT") or "6379"
  if not raw_port:match("^%d+$") then
    error(("corvus: CORVUS_REDIS_PORT must be a port number (1-65535), got %q"):format(raw_port))
  end
  REDIS_PORT = tonumber(raw_port)
  if not REDIS_PORT or REDIS_PORT < 1 or REDIS_PORT > 65535 then
    error(("corvus: CORVUS_REDIS_PORT must be a port number (1-65535), got %q"):format(raw_port))
  end
  REDIS_USER = os.getenv("CORVUS_REDIS_USER") or "corvus"
  REDIS_PASS = os.getenv("CORVUS_REDIS_PASSWORD")
  if REDIS_PASS == "" then REDIS_PASS = nil end

  SCRIPT = read_file(os.getenv("CORVUS_REDIS_SCRIPT") or "/opt/corvus/redis/waitroom.lua")
  SCRIPT_SHA = crypto.to_hex(ngx.sha1_bin(SCRIPT))

  local policy, err = cjson.decode(read_file(policy_path or os.getenv("CORVUS_POLICY_FILE") or "/etc/corvus/policy.json"))
  if not policy then error("corvus: invalid policy file: " .. tostring(err)) end
  for name, cfg in pairs(policy.waitrooms or {}) do
    if type(name) ~= "string" or #name > 32 or not name:match("^[a-z0-9][a-z0-9-]*$") then
      error("corvus: invalid waiting room name: " .. tostring(name))
    end
    local c = { name = name, cookie = name:gsub("-", "_") }
    for k, v in pairs(DEFAULTS) do
      if cfg[k] == nil then
        c[k] = v
      else
        c[k] = cfg[k]
      end
    end
    if c.fail ~= "open" and c.fail ~= "closed" then error("corvus: room " .. name .. ": fail must be open|closed") end
    c.enabled = cfg.enabled ~= false
    ROOMS[name] = c
  end
end

-- ---------------------------------------------------------------- tokens

-- HMAC-SHA256 tokens: see corvus/crypto.lua (shared with the security-rule challenge).
local b64url, sha256_bin, hmac, const_eq = crypto.b64url, crypto.sha256_bin, crypto.hmac, crypto.const_eq
hmac_key = crypto.hmac_key

-- KEYS: kid → key (current + previous, for rotation); CURRENT signs new tokens.

local v6_prefix = ipkey.v6_prefix

-- Client network used for optional token binding: IPv4 /24, IPv6 /48.
local function client_net()
  local ip = ipkey.unmap(ngx.var.remote_addr or "")
  if ip:find(":", 1, true) then return v6_prefix(ip, 3) or ip end
  return ip:match("^(%d+%.%d+%.%d+)%.") or ip
end

-- Client key for per-client limits: the IPv4 address, or the IPv6 /64 (one host's
-- privacy addresses all share it).
local function client_key() return ipkey.client(ngx.var.remote_addr) end

-- Browser family: the User-Agent with every run of digits replaced by "0", so a
-- browser update keeps the family while another browser or device does not.
local function ua_family(ua) return ((ua or ""):gsub("%d+", "0")) end
_M._ua_family = ua_family -- tests

-- What a token is bound to: the browser family, plus the client network when the room
-- binds to it. A copied cookie then only works in the same kind of browser (and
-- network), like a device check: anyone else is treated as a new visitor and queues.
local function binding(room)
  local ctx = ngx.ctx
  local ua = ctx.corvus_wr_ua
  if not ua then
    ua = b64url(sha256_bin(ua_family(ngx.var.http_user_agent))):sub(1, 22)
    ctx.corvus_wr_ua = ua
  end
  if room.bind_ip then return ua .. "|" .. client_net() end
  return ua
end

-- token = v3.<kid>.<kind>.<room>.<sid>.<iat>.<exp>.<sig>   kind: a=admission, q=queue
-- `bind` (see binding) is mixed into the MAC but not carried in the token, so a token
-- only verifies for the browser (and network) it was issued to. v2 tokens (before
-- browser binding; bound to the network only when the room did) are still accepted
-- until they expire, so an upgrade does not send everyone in line to the back.
local function make_token(kind, room, sid, iat, exp, bind)
  local p = "v3." .. CURRENT.kid .. "." .. kind .. "." .. room .. "." .. sid .. "." .. iat .. "." .. exp
  return p .. "." .. b64url(hmac(CURRENT, p .. "|" .. bind))
end

-- bind: binding(room); bind_v2: what a v2 token of this kind was bound to (or nil).
local function parse_token(tok, kind, room, bind, bind_v2)
  if not tok or #tok > 240 then return nil end
  local v, kid, k, r, sid, iat, exp, sig = tok:match("^v([23])%.(%x+)%.(%l)%.([%l%d-]+)%.(%x+)%.(%d+)%.(%d+)%.([%w_-]+)$")
  if not kid or k ~= kind or r ~= room or #sid ~= 32 then return nil end
  local key = KEYS[kid]
  if not key then return nil end
  local p = "v" .. v .. "." .. kid .. "." .. k .. "." .. r .. "." .. sid .. "." .. iat .. "." .. exp
  local b
  if v == "3" then
    b = "|" .. bind
  else
    b = bind_v2 and ("|" .. bind_v2) or ""
  end
  if not const_eq(b64url(hmac(key, p .. b)), sig) then return nil end
  exp = tonumber(exp)
  if ngx.time() >= exp then return nil end
  return { sid = sid, iat = tonumber(iat), exp = exp, legacy = v == "2" }
end
_M._make_token, _M._parse_token, _M._binding = make_token, parse_token, binding -- tests
function _M._set_secret(s)
  CURRENT = hmac_key(s)
  KEYS = { [CURRENT.kid] = CURRENT }
end -- tests

local function new_sid() return crypto.random_hex(16) end

-- ---------------------------------------------------------------- cookies

local function add_cookie(name, value, max_age)
  -- SameSite=None on https: a visitor coming back from another site with a POST (for
  -- example a payment provider's 3-D Secure step) keeps the place. These cookies only
  -- hold a place in line; /leave checks the Origin. Browsers need Secure for None.
  local c = name .. "=" .. value .. "; Path=/; Max-Age=" .. max_age .. "; HttpOnly"
  if ngx.var.scheme == "https" then
    c = c .. "; Secure; SameSite=None"
  else
    c = c .. "; SameSite=Lax"
  end
  local ctx = ngx.ctx
  ctx.corvus_cookies = ctx.corvus_cookies or {}
  table.insert(ctx.corvus_cookies, c)
end

local function issue_admission(room, sid)
  local now = ngx.time()
  add_cookie(
    COOKIE_PREFIX .. "a_" .. room.cookie,
    make_token("a", room.name, sid, now, now + room.active_ttl, binding(room)),
    room.active_ttl
  )
end

local function issue_queue(room, sid)
  local now = ngx.time()
  local ttl = 86400
  add_cookie(COOKIE_PREFIX .. "q_" .. room.cookie, make_token("q", room.name, sid, now, now + ttl, binding(room)), ttl)
end

local function clear_cookie(kind, room) add_cookie(COOKIE_PREFIX .. kind .. "_" .. room.cookie, "", 0) end

local function admission_from_cookie(room)
  return parse_token(
    ngx.var["cookie_" .. COOKIE_PREFIX .. "a_" .. room.cookie],
    "a",
    room.name,
    binding(room),
    room.bind_ip and client_net() or nil
  )
end

-- A v2 queue token was never network-bound, so it is only accepted when the room
-- does not bind to the network.
local function queue_from_cookie(room)
  local q = parse_token(ngx.var["cookie_" .. COOKIE_PREFIX .. "q_" .. room.cookie], "q", room.name, binding(room), nil)
  if q and q.legacy and room.bind_ip then return nil end
  return q
end

-- same_origin: the request comes from a page of this host. Browsers send Origin with
-- every POST from fetch() and forms; a missing or opaque ("null") Origin is accepted
-- only together with Sec-Fetch-Site: same-origin.
local function same_origin()
  local origin = ngx.var.http_origin
  if origin and origin ~= "" and origin ~= "null" then
    local oh = origin:match("^https?://([^/]+)$")
    return oh ~= nil and oh:lower() == (ngx.var.http_host or ""):lower()
  end
  return ngx.var.http_sec_fetch_site == "same-origin"
end
_M._same_origin = same_origin -- tests

-- header_filter_by_lua: merge our cookies with any Set-Cookie from the upstream. A
-- response that carries a Corvus cookie is personal: it must not be stored by shared
-- caches (CDNs, proxies) and replayed to other visitors, so its Cache-Control is
-- replaced.
function _M.header_filter()
  local cookies = ngx.ctx.corvus_cookies
  if not cookies then return end
  local existing = ngx.header["Set-Cookie"]
  if type(existing) == "string" then
    table.insert(cookies, 1, existing)
  elseif type(existing) == "table" then
    for i = #existing, 1, -1 do
      table.insert(cookies, 1, existing[i])
    end
  end
  ngx.header["Set-Cookie"] = cookies
  ngx.header["Cache-Control"] = "private, no-store"
end

-- ---------------------------------------------------------------- redis

-- Circuit breaker, per room (lua_shared_dict corvus_wr_state, shared by all workers).
-- After a failure, Redis is skipped for a while so requests get an answer at once
-- instead of each waiting for a timeout: 3 s after the first failure, doubling up to
-- 30 s while it keeps failing. When that time is up the breaker is half-open: one
-- request (the probe) tries Redis while the others still get the breaker's answer; a
-- successful probe closes the breaker, a failed one opens it again for longer.
-- The reason decides the answer while it is open:
--   "down": Redis cannot be reached (connect or connection failure) → the room's fail
--           policy (open: let visitors through; closed: 503)
--   "slow": Redis was reached but did not answer in time → overload: new visitors are
--           told the queue is busy (429), never let through, so slowing Redis down
--           cannot switch a fail-open room to letting everyone in.
local BREAKER_MIN, BREAKER_MAX, PROBE_S = 3, 30, 2

-- Connect and authenticate (H12). Pooled connections are already authenticated,
-- so AUTH is sent only on a fresh connection. The third result is true when the
-- store was reached but did not answer AUTH in time (overload, not an outage).
local function redis_connect(red)
  local ok, err = red:connect(REDIS_HOST, REDIS_PORT)
  if not ok then return nil, err end
  if REDIS_PASS and red:get_reused_times() == 0 then
    ok, err = red:auth(REDIS_USER, REDIS_PASS)
    if not ok then
      red:close()
      return nil, "auth: " .. tostring(err), err == "timeout"
    end
  end
  return true
end

local function state_dict() return ngx.shared.corvus_wr_state end

-- nil when Redis may be used (closed, or this request is the half-open probe), else
-- the reason the breaker is open ("down" | "slow").
local function breaker_check(room)
  local d = state_dict()
  if not d then return nil end
  local name = room.name
  local reason = d:get("o:" .. name)
  if reason then return reason end
  reason = d:get("h:" .. name)
  if not reason then return nil end
  if d:add("p:" .. name, true, PROBE_S) then return nil end -- this request is the probe
  return reason
end

local function trip(room, reason, err)
  local d = state_dict()
  if not d then return end
  local name = room.name
  -- Already open: this request was sent before the breaker opened (many fail at once
  -- when the store goes away). Only the failure that opens it, or a failed probe,
  -- lengthens the back-off; otherwise one short stall would open it for 30 s at once.
  if d:get("o:" .. name) then return end
  local n = d:incr("n:" .. name, 1, 0, 600) or 1
  local open_s = math.min(BREAKER_MAX, BREAKER_MIN * 2 ^ (n - 1))
  d:set("o:" .. name, reason, open_s)
  d:set("h:" .. name, reason, 600)
  d:delete("p:" .. name)
  ngx.log(ngx.ERR, "corvus waitroom ", name, ": redis ", reason, ", circuit open for ", open_s, "s: ", tostring(err))
end

local function recovered(room)
  local d = state_dict()
  if not d then return end
  local name = room.name
  -- An answer to a request sent before the breaker opened does not close it: only the
  -- probe that follows the open time does.
  if d:get("o:" .. name) then return end
  if d:get("h:" .. name) then
    d:delete("h:" .. name)
    d:delete("n:" .. name)
    d:delete("p:" .. name)
    ngx.log(ngx.WARN, "corvus waitroom ", name, ": redis answers again, circuit closed")
  end
end

-- "closed" | "open" | "half-open", and the reason it was opened ("down" | "slow").
local function breaker_state(room)
  local d = state_dict()
  if not d then return "closed" end
  local name = room.name
  local reason = d:get("o:" .. name)
  if reason then return "open", reason end
  reason = d:get("h:" .. name)
  if reason then return "half-open", reason end
  return "closed"
end
_M._breaker_state = breaker_state -- tests

local function busy_result() return { code = FULL, rank = 0, ticket = 0, waiting = 0, active = 0, slow = true } end

-- The room's keys (see gateway/redis/waitroom.lua). The last one counts new entries
-- of this client's address (ipkey.client) for the per-IP limit.
local function room_keys(room)
  local p = "corvus:wr:{" .. room.name .. "}:"
  return p .. "active",
    p .. "queue",
    p .. "seen",
    p .. "seq",
    p .. "rate",
    p .. "granted",
    p .. "meta",
    p .. "ipnew:" .. (client_key() or "")
end

-- iat: issue time of the admission token (heartbeat only; see the script).
local function run(room, op, sid, iat)
  local open = breaker_check(room)
  if open == "slow" then return busy_result() end
  if open then return nil, "circuit open" end
  local red = redis:new()
  red:set_timeouts(200, 300, 300)
  local ok, err, slow = redis_connect(red)
  if not ok then
    -- A store too busy to answer AUTH on a new connection is slow, not down; otherwise
    -- loading it until new connections time out would switch a fail-open room open.
    if slow then
      trip(room, "slow", err)
      return busy_result()
    end
    trip(room, "down", err)
    return nil, "connect: " .. tostring(err)
  end
  local k1, k2, k3, k4, k5, k6, k7, k8 = room_keys(room)
  local function call(method, script)
    return red[method](
      red,
      script,
      8,
      k1,
      k2,
      k3,
      k4,
      k5,
      k6,
      k7,
      k8,
      op,
      sid or "",
      room.capacity,
      room.active_ttl * 1000,
      room.grant_ttl * 1000,
      room.queue_ttl * 1000,
      room.admit_rate,
      PROMOTE_MAX,
      room.max_queue,
      iat or "",
      room.max_new_per_ip,
      room.shuffle_window * 1000
    )
  end
  local res
  res, err = call("evalsha", SCRIPT_SHA)
  if not res and err and err:find("NOSCRIPT", 1, true) then
    res, err = call("eval", SCRIPT)
  end
  if not res then
    -- Redis out of memory is overload, not an outage: answer "busy" instead of the
    -- fail-open/closed path, so filling Redis cannot switch a room to fail-open.
    if err and err:find("^OOM") then
      red:set_keepalive(10000, 512)
      recovered(room)
      ngx.log(ngx.ERR, "corvus waitroom ", room.name, ": redis out of memory")
      return { code = FULL, rank = 0, ticket = 0, waiting = 0, active = 0 }
    end
    red:close()
    -- Transport failures open the breaker; Redis error replies do not. Redis was
    -- reached, so a timeout here is overload ("slow"), not an outage.
    if err == "timeout" then
      trip(room, "slow", err)
      return busy_result()
    end
    if err and not err:find("^%u+ ") then
      trip(room, "down", err)
    else
      recovered(room)
    end
    return nil, err
  end
  red:set_keepalive(10000, 512)
  recovered(room)
  return { code = res[1], rank = res[2], ticket = res[3], waiting = res[4], active = res[5], new = res[6] == 1 }
end

-- ---------------------------------------------------------------- responses

-- Suggested seconds until the next status check: longer far back in the line, but
-- short enough that a promoted visitor usually claims its turn within grant_ttl and a
-- waiter is never dropped as abandoned (queue_ttl) while following the suggestion.
local function poll_interval(room, rank)
  local s = room.poll_min + math.floor((rank or 0) / 500)
  local cap = math.min(room.poll_max, math.floor(room.grant_ttl / 2), math.floor(room.queue_ttl / 3))
  if s > cap then s = cap end
  if s < 1 then s = 1 end
  return s
end

_M._poll_interval = poll_interval -- tests

-- "Wait and come back" answers (cookie check, waiting, queue full) to requests that
-- cannot follow the waiting page (API calls, fetch/XHR, WebSockets): 429 + Retry-After.
-- The site is not failing, so these must not read as server errors (503) in logs, error
-- rates and 5xx alerts. Only a Redis outage with fail = "closed" answers 503. Neither
-- counts as bad behaviour or as rate limiting (rules.lua _M.log, traffic.classify).
local WAIT_STATUS = 429

local function send_json(status, body)
  ngx.status = status
  ngx.header["Content-Type"] = "application/json"
  ngx.header["Cache-Control"] = "no-store"
  ngx.print(cjson.encode(body))
  return ngx.exit(status)
end

local function wants_html()
  local m = ngx.req.get_method()
  if m ~= "GET" and m ~= "HEAD" then return false end
  local accept = ngx.var.http_accept or ""
  return accept:find("text/html", 1, true) ~= nil
end

local function send_waiting(room, res)
  local retry = poll_interval(room, res.rank)
  if wants_html() then
    ngx.header["Cache-Control"] = "no-store"
    return ngx.redirect("/__corvus/wait/" .. room.name .. "?r=" .. ngx.escape_uri(ngx.var.request_uri), 302)
  end
  ngx.header["Retry-After"] = tostring(retry)
  return send_json(WAIT_STATUS, {
    status = "waiting",
    room = room.name,
    rank = res.rank,
    ticket = res.ticket,
    waiting = res.waiting,
    retry_after = retry,
  })
end

local BUSY_HTML = [[<!doctype html><meta charset=utf-8><meta name=viewport content="width=device-width"><title>Corvus</title>]]
  .. [[<p style="font:16px system-ui;margin:20vh auto;max-width:28rem;text-align:center">]]
  .. [[대기 인원이 많아 지금은 대기열에 들어갈 수 없습니다. 잠시 후 다시 시도해 주세요.<br>]]
  .. [[<small>The queue is full right now. Please try again shortly.</small></p>]]

-- Too many new entries from one address: retries by itself after a minute.
local BUSY_HTML_RETRY = [[<!doctype html><meta charset=utf-8><meta name=viewport content="width=device-width">]]
  .. [[<meta http-equiv=refresh content=60><title>Corvus</title>]]
  .. [[<p style="font:16px system-ui;margin:20vh auto;max-width:28rem;text-align:center">]]
  .. [[같은 네트워크에서 접속이 많아 잠시 기다려야 합니다. 이 페이지는 1분 뒤 자동으로 다시 시도합니다.<br>]]
  .. [[<small>Many visitors share your network address. This page retries automatically in a minute.</small></p>]]

local function send_busy(room)
  ngx.ctx.corvus_wr = "full"
  ngx.header["Retry-After"] = "30"
  ngx.header["Cache-Control"] = "no-store"
  if wants_html() then
    ngx.status = WAIT_STATUS
    ngx.header["Content-Type"] = "text/html; charset=utf-8"
    ngx.print(BUSY_HTML)
    return ngx.exit(WAIT_STATUS)
  end
  return send_json(WAIT_STATUS, { status = "full", room = room.name, retry_after = 30 })
end

-- Limits how many new queue entries one client IP may create per minute.
-- Returns false when over the limit; sids already seen are not counted again.
local function allow_new_entry(room, sid)
  local d = ngx.shared.corvus_wr_ip
  -- A first, gateway-local check that bounds the store work one address can cause;
  -- the store counts new entries per address across all gateways (see run()).
  if not d or room.max_new_per_ip <= 0 then return true end
  if d:get("s:" .. sid) then return true end
  local n = d:incr("n:" .. room.name .. ":" .. client_key(), 1, 0, 60)
  if n and n > room.max_new_per_ip then return false end
  d:set("s:" .. sid, true, room.queue_ttl + room.active_ttl)
  return true
end

-- Per-session request budget for the status/leave API: browsers poll every few
-- seconds, so more than 3 calls per second from one session is abuse. Bounds the
-- Redis work any single session can cause, independent of shared (NAT) IPs.
local function session_over_budget(sid)
  local d = ngx.shared.corvus_wr_ip
  if not d then return false end
  local n = d:incr("p:" .. sid, 1, 0, 1)
  return n and n > 3
end

local function send_too_many(room)
  ngx.ctx.corvus_wr = "ip-limit"
  ngx.header["Retry-After"] = "60"
  ngx.header["Cache-Control"] = "no-store"
  if wants_html() then
    -- people behind a shared address (office, mobile carrier) get a page that retries
    ngx.status = 429
    ngx.header["Content-Type"] = "text/html; charset=utf-8"
    ngx.print(BUSY_HTML_RETRY)
    return ngx.exit(429)
  end
  return send_json(429, { status = "rate_limited", room = room.name, retry_after = 60 })
end

local function fail(room, err)
  if err ~= "circuit open" then
    ngx.log(ngx.ERR, "corvus waitroom ", room.name, ": redis unavailable (", tostring(err), "), policy=fail-", room.fail)
  end
  ngx.ctx.corvus_wr = "fail-" .. room.fail
  if room.fail == "open" then return end
  if wants_html() then
    ngx.header["Cache-Control"] = "no-store"
    ngx.header["Retry-After"] = "10"
    ngx.status = 503
    ngx.header["Content-Type"] = "text/html; charset=utf-8"
    ngx.print(
      "<!doctype html><meta charset=utf-8><title>Corvus</title><p>잠시 후 다시 시도해 주세요. / Please try again shortly.</p>"
    )
    return ngx.exit(503)
  end
  ngx.header["Retry-After"] = "10"
  return send_json(503, { status = "unavailable", room = room.name, retry_after = 10 })
end

-- ---------------------------------------------------------------- access phase

-- access_by_lua: protect a location. Requires `set $corvus_room <name>;`.
function _M.access()
  local room = ROOMS[ngx.var.corvus_room or ""]
  if not room then
    ngx.log(ngx.ERR, "corvus: unknown waiting room '", tostring(ngx.var.corvus_room), "'")
    return ngx.exit(500)
  end
  -- a security exception lets the request past the queue (flag "w" of $corvus_exc, set in
  -- the rewrite phase by corvus/rules.lua): no cookie, no Redis, logged as "exempt"
  local exc = ngx.var.corvus_exc
  local flags = exc and exc ~= "" and string.match(exc, "^([a-z]*):")
  if flags and string.find(flags, "w", 1, true) then
    ngx.ctx.corvus_wr = "exempt"
    return
  end

  local tok = admission_from_cookie(room)
  if tok and ngx.time() - tok.iat < room.refresh then
    ngx.ctx.corvus_wr = "pass"
    return -- fast path: no Redis
  end

  if tok then
    local res = run(room, "heartbeat", tok.sid, tok.iat)
    if not res or res.code == FULL then
      ngx.ctx.corvus_wr = "pass-stale"
      return -- valid token holders are never blocked by a Redis outage or a full store
    end
    if res.code == ACTIVE then
      issue_admission(room, tok.sid)
      ngx.ctx.corvus_wr = "refresh"
      return
    end
  end

  local q = queue_from_cookie(room)
  local sid = (q and q.sid) or (tok and tok.sid)
  if not sid then
    -- Cookie check: a first visit creates no server-side state. The client gets a
    -- signed queue cookie and must come back with it before Redis is touched, so
    -- cookie-less floods can neither fill the queue nor take admission slots.
    issue_queue(room, new_sid())
    ngx.ctx.corvus_wr = "cookie-check"
    ngx.header["Cache-Control"] = "no-store"
    -- back to the same path on this host only: a request target such as "//evil.com"
    -- would otherwise be sent back as a Location to another site
    if wants_html() then return ngx.redirect(challenge.safe_return(ngx.var.request_uri), 302) end
    ngx.header["Retry-After"] = "1"
    return send_json(WAIT_STATUS, { status = "retry", room = room.name, retry_after = 1 })
  end
  if not allow_new_entry(room, sid) then return send_too_many(room) end
  local res, err = run(room, "enter", sid)
  if not res then return fail(room, err) end
  if res.code == FULL then return send_busy(room) end
  if res.code == LIMITED then return send_too_many(room) end

  if res.code == ACTIVE then
    -- The queue cookie (signed sid, 24 h) is kept: a visitor idle for longer than
    -- active_ttl (admission cookie gone) is then recognised and, with nobody waiting,
    -- admitted at once instead of getting a cookie check (which a POST cannot follow).
    if not q or q.legacy then issue_queue(room, sid) end
    issue_admission(room, sid)
    ngx.ctx.corvus_wr = "admit"
    return
  end

  if not q or q.sid ~= sid or q.legacy then issue_queue(room, sid) end
  -- "queue": the visitor just joined the line; "wait": already in line (a reload or a
  -- retried API call), so traffic statistics count each place in line once.
  ngx.ctx.corvus_wr = res.new and "queue" or "wait"
  return send_waiting(room, res)
end

-- ---------------------------------------------------------------- control endpoints

-- content_by_lua for /__corvus/wr/<room>/<action>
function _M.endpoint()
  local name, action = ngx.var.uri:match("^/__corvus/wr/([a-z0-9-]+)/(%l+)$")
  local room = name and ROOMS[name]
  -- A host only serves the status API of the room it is attached to.
  local host_room = ngx.var.corvus_host_room
  if host_room and host_room ~= "" and host_room ~= name then room = nil end
  if not room then return send_json(404, { status = "unknown_room" }) end
  local method = ngx.req.get_method()

  if action == "status" and method == "GET" and not room.enabled then
    -- Room disabled (emergency release): everyone may go in.
    return send_json(200, { status = "active", room = room.name, released = true })
  end

  if action == "status" and method == "GET" then
    local q = queue_from_cookie(room)
    local tok = admission_from_cookie(room)
    local sid = (q and q.sid) or (tok and tok.sid)
    if sid and session_over_budget(sid) then return send_too_many(room) end
    local res, err
    if q then
      -- Queue cookies are handed out without any state, so a client can come with a new
      -- session on every call: one this gateway has not seen counts as a new entry
      -- before it may cause work in Redis (visitors sent here by access() are known).
      if not allow_new_entry(room, q.sid) then return send_too_many(room) end
      res, err = run(room, "poll", q.sid)
      if res and res.code == NOT_FOUND then -- new or dropped → (re)join at the back
        if not allow_new_entry(room, q.sid) then return send_too_many(room) end
        res, err = run(room, "enter", q.sid)
      end
    elseif tok then
      res, err = run(room, "heartbeat", tok.sid, tok.iat)
      if res and res.code == FULL then res = { code = ACTIVE, active = 0 } end
      if res and res.code == NOT_FOUND then
        if not allow_new_entry(room, tok.sid) then return send_too_many(room) end
        res, err = run(room, "enter", tok.sid)
      end
    else
      -- No cookie yet: hand one out without touching Redis (see access()).
      issue_queue(room, new_sid())
      return send_json(200, { status = "waiting", room = room.name, rank = 0, ticket = 0, waiting = 0, pending = true, poll = 1 })
    end
    if res and res.code == FULL then return send_busy(room) end
    if res and res.code == LIMITED then return send_too_many(room) end
    if not res then
      -- The breaker opening is logged once by trip(); polling pages must not repeat it.
      if err ~= "circuit open" then
        ngx.log(ngx.ERR, "corvus waitroom ", room.name, ": status failed: ", tostring(err))
      end
      if room.fail == "open" then return send_json(200, { status = "active", room = room.name, degraded = true }) end
      return send_json(503, { status = "unavailable", room = room.name, retry_after = 10 })
    end
    if res.new then ngx.ctx.corvus_wr = "queue" end -- (re)joined the line from the waiting page
    if res.code == ACTIVE then
      issue_admission(room, (q and q.sid) or tok.sid)
      return send_json(200, { status = "active", room = room.name, active = res.active, capacity = room.capacity })
    end
    return send_json(200, {
      status = "waiting",
      room = room.name,
      rank = res.rank,
      ticket = res.ticket,
      waiting = res.waiting,
      active = res.active,
      capacity = room.capacity,
      poll = poll_interval(room, res.rank),
    })
  end

  if action == "leave" and method == "POST" then
    -- Cookies are SameSite=None on https, so only same-origin requests may leave.
    if not same_origin() then return send_json(403, { status = "forbidden" }) end
    local tok = admission_from_cookie(room)
    local q = queue_from_cookie(room)
    local sid = (tok and tok.sid) or (q and q.sid)
    if sid and session_over_budget(sid) then return send_too_many(room) end
    if sid then
      local res = run(room, "release", sid)
      -- a slow store may not have released the place: keep the cookies
      if not res or res.slow then return send_json(503, { status = "unavailable" }) end
    end
    clear_cookie("a", room)
    clear_cookie("q", room)
    return send_json(200, { status = "left", room = room.name })
  end

  local key = ngx.var.http_x_corvus_debug_key
  -- compare digests so neither the content nor the length of the key leaks via timing
  local debug_ok = DEBUG_KEY and key and const_eq(sha256_bin(key), sha256_bin(DEBUG_KEY))

  -- Test-only: wipe a room's state. Requires the debug key.
  if action == "reset" and method == "POST" then
    if not debug_ok then return send_json(403, { status = "forbidden" }) end
    local red = redis:new()
    red:set_timeouts(200, 300, 300)
    local ok, err = redis_connect(red)
    if not ok then return send_json(503, { status = "unavailable", error = tostring(err) }) end
    local k1, k2, k3, k4, k5, k6, k7 = room_keys(room)
    red:del(k1, k2, k3, k4, k5, k6, k7)
    red:set_keepalive(10000, 512)
    return send_json(200, { status = "reset", room = room.name })
  end

  if action == "stats" and method == "GET" then
    if not debug_ok then return send_json(403, { status = "forbidden" }) end
    local res, err = run(room, "stats", "")
    local circuit, circuit_reason = breaker_state(room)
    if not res or res.slow then
      return send_json(
        503,
        { status = "unavailable", error = tostring(err or "slow"), circuit = circuit, circuit_reason = circuit_reason }
      )
    end
    return send_json(200, {
      room = room.name,
      circuit = circuit,
      circuit_reason = circuit_reason,
      capacity = room.capacity,
      active = res.active,
      waiting = res.waiting,
      server_time_ms = math.floor(ngx.now() * 1000),
    })
  end

  return send_json(404, { status = "not_found" })
end

return _M
