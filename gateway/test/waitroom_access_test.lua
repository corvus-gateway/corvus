-- Access queue request handling (corvus/waitroom.lua): init, the access phase and the
-- status / leave / reset / stats endpoints, driven end to end against the real queue
-- script (gateway/redis/waitroom.lua) through stand-ins for resty.redis and the store.
-- Run with plain LuaJIT from the repository root (CI lua job):
--   luajit gateway/test/waitroom_access_test.lua
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
local F = require("fakevalkey")
local eq = T.eq

local script = assert(loadfile("gateway/redis/waitroom.lua"))

-- ---------------------------------------------------------------- stand-ins

-- resty.redis: evalsha/eval run the queue script; `redis` switches failures on.
local redis = { calls = 0, connects = 0, auths = 0, closed = 0, kept = 0, reused = 0 }
package.loaded["resty.redis"] = {
  new = function()
    local r = {}
    function r.set_timeouts() end
    function r.connect(_, host, port)
      redis.connects = redis.connects + 1
      redis.host, redis.port = host, port
      if redis.down then return nil, "connection refused" end
      return true
    end
    function r.get_reused_times() return redis.reused end
    function r.auth(_, user)
      redis.auths = redis.auths + 1
      redis.user = user
      if redis.bad_auth then return nil, "WRONGPASS invalid username-password pair" end
      if redis.auth_err then return nil, redis.auth_err end
      return "OK"
    end
    function r.close() redis.closed = redis.closed + 1 end
    function r.set_keepalive() redis.kept = redis.kept + 1 end
    local function eval(keys_n, ...)
      redis.calls = redis.calls + 1
      if redis.on_eval then redis.on_eval() end
      if redis.reply_err then return nil, redis.reply_err end
      local a = { ... }
      local keys, argv = {}, {}
      for i = 1, keys_n do
        keys[i] = a[i]
      end
      for i = keys_n + 1, #a do
        argv[#argv + 1] = tostring(a[i])
      end
      redis.op, redis.keys, redis.argv = argv[1], keys, argv
      return F.eval(script, keys, argv)
    end
    function r.evalsha(_, sha, n, ...)
      redis.sha = sha
      if redis.noscript then
        redis.noscript = false
        return nil, "NOSCRIPT No matching script. Please use EVAL."
      end
      return eval(n, ...)
    end
    function r.eval(_, _src, n, ...)
      redis.evals = (redis.evals or 0) + 1
      return eval(n, ...)
    end
    function r.del(_, ...)
      redis.deleted = { ... }
      F.wipe()
    end
    return r
  end,
}

-- cjson.safe: the policy file holds a token for a prepared table; responses are kept as tables
local POLICY
package.loaded["cjson.safe"] = {
  decode = function(s)
    if s == "POLICY" then return POLICY end
    return nil, "bad json"
  end,
  encode = function(v) return v end,
}

local function dict()
  local d = { data = {}, exp = {} }
  function d:get(k)
    local e = self.exp[k]
    if e and e <= ngx.time() then
      self.data[k], self.exp[k] = nil, nil
    end
    return self.data[k]
  end
  function d:set(k, v, ttl)
    self.data[k], self.exp[k] = v, ttl and ttl > 0 and (ngx.time() + ttl) or nil
    return true
  end
  function d:add(k, v, ttl)
    if self:get(k) ~= nil then return false, "exists" end
    return self:set(k, v, ttl)
  end
  function d:delete(k)
    self.data[k], self.exp[k] = nil, nil
  end
  function d:incr(k, by, init, ttl)
    local cur = self:get(k)
    if cur == nil then
      self:set(k, init, ttl)
      cur = init
    end
    self.data[k] = cur + by
    return cur + by
  end
  return d
end

local ENV = {}
local real_getenv = os.getenv
os.getenv = function(k)
  if k:sub(1, 7) == "CORVUS_" then return ENV[k] end
  return real_getenv(k)
end

local errors = 0
ngx.ERR = 4
ngx.log = function(level)
  if level == ngx.ERR then errors = errors + 1 end
end
ngx.sha1_bin = function() return string.rep("\171", 20) end
ngx.escape_uri = function(s)
  return (s:gsub("[^%w/._~-]", function(c) return ("%%%02X"):format(c:byte()) end))
end
ngx.now = function() return ngx.time() + 0.5 end
ngx.req = {}

-- One request: returns what the handler answered with.
local out
local function request(o)
  out = { status = nil, headers = {}, body = nil, redirect = nil }
  ngx.ctx = {}
  ngx.status = nil
  ngx.header = out.headers
  ngx.var = {
    corvus_room = o.room,
    corvus_host_room = o.host_room,
    uri = o.uri,
    request_uri = o.request_uri or o.uri or "/",
    scheme = o.scheme or "https",
    remote_addr = o.ip or "203.0.113.7",
    http_user_agent = o.ua or "Mozilla/5.0 Firefox/133.0",
    http_accept = o.accept,
    http_origin = o.origin,
    http_host = "shop.example",
    http_sec_fetch_site = o.sfs,
    http_x_corvus_debug_key = o.debug_key,
    corvus_exc = o.exc,
  }
  for k, v in pairs(o.cookies or {}) do
    ngx.var["cookie_" .. k] = v
  end
  ngx.req.get_method = function() return o.method or "GET" end
  ngx.print = function(b) out.body = b end
  ngx.exit = function(s) out.status = s end
  ngx.redirect = function(to, s)
    out.redirect, out.status = to, s
  end
  return out
end

-- Cookies the handler set, as name → value (cleared cookies have an empty value).
local function set_cookies()
  local jar = {}
  for _, c in ipairs(ngx.ctx.corvus_cookies or {}) do
    local n, v = c:match("^([^=]+)=([^;]*)")
    jar[n] = v
  end
  return jar
end

-- ---------------------------------------------------------------- init

local wr = require("corvus.waitroom")

local dir = os.getenv("TMPDIR") or "/tmp"
local policy_path = dir .. "/corvus-wr-policy-" .. tostring(os.time()) .. ".json"
local f = assert(io.open(policy_path, "w"))
f:write("POLICY")
f:close()
local bad_path = policy_path .. ".bad"
f = assert(io.open(bad_path, "w"))
f:write("{")
f:close()

local function init_err(path)
  local ok, err = pcall(wr.init, path)
  return (not ok) and tostring(err) or nil
end

eq(init_err(policy_path):find("CORVUS_WR_SECRET must be set", 1, true) ~= nil, true, "no secret: the gateway does not start")
ENV.CORVUS_WR_SECRET = string.rep("s", 20)
eq(init_err(policy_path):find("at least 32 characters", 1, true) ~= nil, true, "short secret refused")
ENV.CORVUS_WR_SECRET = string.rep("s", 40)
ENV.CORVUS_WR_SECRET_PREV = string.rep("p", 40)
ENV.CORVUS_DEBUG_KEY = ""
ENV.CORVUS_REDIS_PASSWORD = ""
ENV.CORVUS_REDIS_SCRIPT = dir .. "/corvus-wr-missing.lua"
eq(init_err(policy_path):find("cannot read", 1, true) ~= nil, true, "missing queue script reported")
ENV.CORVUS_REDIS_SCRIPT = "gateway/redis/waitroom.lua"
eq(init_err(bad_path):find("invalid policy file", 1, true) ~= nil, true, "unparsable policy reported")
POLICY = { waitrooms = { ["Bad_Name"] = {} } }
eq(init_err(policy_path):find("invalid waiting room name", 1, true) ~= nil, true, "room names are checked")
POLICY = { waitrooms = { shop = { fail = "maybe" } } }
eq(init_err(policy_path):find("fail must be open|closed", 1, true) ~= nil, true, "fail policy is checked")

-- A malformed Redis port must stop start-up with a message naming the setting.
-- Use a valid policy here so a good port can be checked to start cleanly.
POLICY = { waitrooms = { shop = { capacity = 1 } } }
for _, bad in ipairs({ "abc", "6379x", "0x18EB", "6379.5", "1e3", "0", "65536", "70000", "" }) do
  ENV.CORVUS_REDIS_PORT = bad
  local err = init_err(policy_path)
  eq(err ~= nil and err:find("CORVUS_REDIS_PORT must be a port number", 1, true) ~= nil, true, "redis port refused: " .. bad)
  eq(err ~= nil and err:find(bad, 1, true) ~= nil, true, "redis port error names the value: " .. bad)
end
ENV.CORVUS_REDIS_PORT = "65535"
eq(init_err(policy_path), nil, "the highest port starts")
ENV.CORVUS_REDIS_PORT = "6379"
eq(init_err(policy_path), nil, "a valid redis port starts")

POLICY = {
  waitrooms = {
    shop = { capacity = 1, refresh = 15, max_new_per_ip = 3, shuffle_window = 0 },
    ["vip-room"] = { capacity = 1, fail = "closed", bind_ip = true, max_new_per_ip = 0 },
    off = { enabled = false },
  },
}
ENV.CORVUS_POLICY_FILE = policy_path
eq(init_err(nil), nil, "init with the policy file from the environment")
os.remove(policy_path)
os.remove(bad_path)

local now = 1800000000
T.set_time(now)
F.at(now)
local function at(t)
  T.set_time(t)
  F.at(t)
end
ngx.shared = { corvus_wr_state = dict(), corvus_wr_ip = dict() }

-- ---------------------------------------------------------------- access: unknown room
errors = 0
request({ room = "nope", uri = "/" })
wr.access()
eq(out.status, 500, "unknown room: 500")
eq(errors, 1, "unknown room logged")

-- ---------------------------------------------------------------- access: security exception
-- flag "w" of $corvus_exc (set by corvus/rules.lua in the rewrite phase): past the queue,
-- no cookie, no store; other flags or an empty value change nothing
request({ room = "shop", uri = "/hook", method = "POST", exc = "aw:62>waitroom;62>autoban" })
wr.access()
eq(tostring(out.status) .. ":" .. ngx.ctx.corvus_wr .. ":" .. redis.calls, "nil:exempt:0", "waitroom exception: exempt")
eq(next(out.headers), nil, "no queue cookie")
for _, exc in ipairs({ "", "c:61>challenge", "w" }) do
  request({ room = "shop", uri = "/cart", accept = "text/html", exc = exc })
  wr.access()
  eq(ngx.ctx.corvus_wr, "cookie-check", "no waitroom flag (" .. exc .. "): queued as usual")
end

-- ---------------------------------------------------------------- access: cookie check
request({ room = "shop", uri = "/cart", request_uri = "/cart?x=1", accept = "text/html" })
wr.access()
eq(out.status .. " " .. tostring(out.redirect), "302 /cart?x=1", "first visit (page): redirected to itself with a queue cookie")
eq(ngx.ctx.corvus_wr, "cookie-check", "first visit logged as cookie check")
eq(redis.calls, 0, "a first visit does not touch the store")
local q_a = set_cookies().corvus_q_shop
eq(q_a ~= nil and q_a:match("^v3%.%x+%.q%.shop%.") ~= nil, true, "queue cookie issued")
eq(ngx.ctx.corvus_cookies[1]:find("; Secure; SameSite=None", 1, true) ~= nil, true, "https: Secure, SameSite=None")

-- the cookie check sends the browser back to a path on this host only
for _, target in ipairs({ "//evil.example/x", "/\\evil.example/x" }) do
  request({ room = "shop", uri = "/evil.example/x", request_uri = target, accept = "text/html" })
  wr.access()
  eq(out.status .. " " .. tostring(out.redirect), "302 /", "first visit to " .. target .. ": redirected to /, not off the host")
end

request({ room = "shop", uri = "/api", method = "POST", scheme = "http" })
wr.access()
eq(out.status, 429, "first visit (API call): 429")
eq(
  out.body.status .. ":" .. out.body.retry_after .. ":" .. out.headers["Retry-After"],
  "retry:1:1",
  "API client told to retry in a second"
)
eq(ngx.ctx.corvus_cookies[1]:find("; SameSite=Lax", 1, true) ~= nil, true, "http: SameSite=Lax, not Secure")

-- ---------------------------------------------------------------- access: admit, fast path, refresh
request({ room = "shop", uri = "/", cookies = { corvus_q_shop = q_a } })
wr.access()
eq(out.status, nil, "visitor A with a queue cookie is let through")
eq(ngx.ctx.corvus_wr, "admit", "A admitted")
eq(redis.op, "enter", "admission asked the store")
eq(redis.keys[1], "corvus:wr:{shop}:active", "room keys share a hash tag")
eq(redis.host .. ":" .. redis.port .. ":" .. redis.auths, "redis:6379:0", "default store address, no AUTH without a password")
local a_a = set_cookies().corvus_a_shop
eq(a_a ~= nil, true, "admission cookie issued")
eq(set_cookies().corvus_q_shop, nil, "valid queue cookie not re-issued")

local calls = redis.calls
at(now + 5)
request({ room = "shop", uri = "/", cookies = { corvus_q_shop = q_a, corvus_a_shop = a_a } })
wr.access()
eq(ngx.ctx.corvus_wr .. ":" .. (redis.calls - calls), "pass:0", "fresh admission token: no store round trip")

at(now + 20)
request({ room = "shop", uri = "/", cookies = { corvus_q_shop = q_a, corvus_a_shop = a_a } })
wr.access()
eq(ngx.ctx.corvus_wr .. ":" .. redis.op, "refresh:heartbeat", "older token: heartbeat, token re-issued")
local a_a2 = set_cookies().corvus_a_shop
eq(a_a2 ~= nil and a_a2 ~= a_a, true, "new admission cookie")

-- a copied admission cookie in another browser does not verify: treated as a new visitor
request({ room = "shop", uri = "/", accept = "text/html", ua = "curl/8.5.0", cookies = { corvus_a_shop = a_a2 } })
wr.access()
eq(ngx.ctx.corvus_wr, "cookie-check", "copied cookie in another browser: new visitor")

-- ---------------------------------------------------------------- access: queue
request({ room = "shop", uri = "/", ip = "203.0.113.8", accept = "text/html" })
wr.access()
local q_b = set_cookies().corvus_q_shop
request({
  room = "shop",
  uri = "/p",
  request_uri = "/p?a=b c",
  ip = "203.0.113.8",
  accept = "text/html",
  cookies = { corvus_q_shop = q_b },
})
wr.access()
eq(ngx.ctx.corvus_wr, "queue", "B joins the line (capacity 1)")
eq(
  out.status .. " " .. out.redirect,
  "302 /__corvus/wait/shop?r=/p%3Fa%3Db%20c",
  "browser sent to the waiting page with the return path"
)
request({ room = "shop", uri = "/api", ip = "203.0.113.8", method = "POST", cookies = { corvus_q_shop = q_b } })
wr.access()
eq(ngx.ctx.corvus_wr, "wait", "B again: already in line, not counted twice")
eq(
  out.status .. ":" .. out.body.status .. ":" .. out.body.rank .. ":" .. out.headers["Retry-After"],
  "429:waiting:1:3",
  "API client: 429 with its place"
)

-- ---------------------------------------------------------------- access: per-IP limit on new entries
local function new_visitor(ip)
  request({ room = "shop", uri = "/", ip = ip, accept = "text/html" })
  wr.access()
  return set_cookies().corvus_q_shop
end
local c1, c2, c3, c4 =
  new_visitor("198.51.100.1"), new_visitor("198.51.100.1"), new_visitor("198.51.100.1"), new_visitor("198.51.100.1")
for _, c in ipairs({ c1, c2, c3 }) do
  request({ room = "shop", uri = "/", ip = "198.51.100.1", cookies = { corvus_q_shop = c } })
  wr.access()
end
eq(ngx.ctx.corvus_wr, "queue", "third entry from one address still joins the line")
request({ room = "shop", uri = "/", ip = "198.51.100.1", accept = "text/html", cookies = { corvus_q_shop = c4 } })
wr.access()
eq(ngx.ctx.corvus_wr .. ":" .. out.status, "ip-limit:429", "fourth new entry within a minute is refused")
eq(out.body:find("http-equiv=refresh", 1, true) ~= nil, true, "browsers get a page that retries by itself")
request({ room = "shop", uri = "/", ip = "198.51.100.1", cookies = { corvus_q_shop = c4 } })
wr.access()
eq(out.body.status .. ":" .. out.headers["Retry-After"], "rate_limited:60", "API clients get 429 JSON")
request({ room = "shop", uri = "/", ip = "198.51.100.1", cookies = { corvus_q_shop = c1 } })
wr.access()
eq(ngx.ctx.corvus_wr, "wait", "sessions already counted keep their place")

-- The store counts new entries per address across all gateways: on another gateway
-- (its own local counter is empty) the address is still at its limit.
eq(redis.keys[8], "corvus:wr:{shop}:ipnew:198.51.100.1", "the store counts the client's address")
ngx.shared.corvus_wr_ip = dict()
request({ room = "shop", uri = "/", ip = "198.51.100.1", cookies = { corvus_q_shop = c4 } })
wr.access()
eq(
  ngx.ctx.corvus_wr .. ":" .. out.status .. ":" .. redis.op,
  "ip-limit:429:enter",
  "another gateway: the store refuses the entry"
)
eq(F.zset("corvus:wr:{shop}:queue")[c4:match("^v3%.%x+%.q%.shop%.(%x+)%.")], nil, "the refused entry is not in the line")
request({ room = "shop", uri = "/", ip = "198.51.100.1", cookies = { corvus_q_shop = c1 } })
wr.access()
eq(ngx.ctx.corvus_wr, "wait", "a session already in line keeps its place on another gateway")

-- ---------------------------------------------------------------- status endpoint
local function status(o)
  o.uri = "/__corvus/wr/" .. (o.name or "shop") .. "/status"
  request(o)
  wr.endpoint()
  return out
end
request({ uri = "/__corvus/wr/nope/status" })
wr.endpoint()
eq(out.status .. ":" .. out.body.status, "404:unknown_room", "unknown room")
request({ uri = "/__corvus/wr/shop/status", host_room = "vip-room" })
wr.endpoint()
eq(out.status, 404, "a host only serves the room it is attached to")
eq(status({ name = "off" }).body.released, true, "disabled room: everyone may go in")

status({ ip = "203.0.113.30" })
eq(out.status .. ":" .. tostring(out.body.pending), "200:true", "no cookie: one is handed out, nothing stored")
eq(set_cookies().corvus_q_shop ~= nil, true, "status hands out the queue cookie")

at(now + 30)
status({ ip = "203.0.113.8", cookies = { corvus_q_shop = q_b } })
eq(
  out.body.status .. ":" .. out.body.rank .. ":" .. out.body.poll .. ":" .. out.body.capacity,
  "waiting:1:3:1",
  "B polls: first in line"
)
status({ cookies = { corvus_q_shop = q_a, corvus_a_shop = a_a2 } })
eq(out.body.status, "active", "A polls with its cookies: active")

-- more than 3 status calls a second from one session
for _ = 1, 3 do
  status({ ip = "203.0.113.8", cookies = { corvus_q_shop = q_b } })
end
eq(out.status .. ":" .. out.body.status, "429:rate_limited", "a session polling too fast is limited")

-- ---------------------------------------------------------------- leave
local function leave(o)
  o.uri, o.method = "/__corvus/wr/shop/leave", "POST"
  request(o)
  wr.endpoint()
  return out
end
at(now + 40)
eq(leave({ origin = "https://evil.example", cookies = { corvus_a_shop = a_a2 } }).status, 403, "leave from another site refused")
leave({ origin = "https://shop.example", cookies = { corvus_a_shop = a_a2, corvus_q_shop = q_a } })
eq(out.status .. ":" .. out.body.status .. ":" .. redis.op, "200:left:release", "A leaves")
eq(set_cookies().corvus_a_shop .. "|" .. set_cookies().corvus_q_shop, "|", "both cookies cleared")
eq(leave({ sfs = "same-origin" }).body.status, "left", "leave without cookies is fine")

at(now + 45)
status({ ip = "203.0.113.8", cookies = { corvus_q_shop = q_b } })
eq(out.body.status, "active", "B gets the freed slot on its next poll")
local a_b = set_cookies().corvus_a_shop
eq(a_b ~= nil, true, "B receives an admission cookie from the status call")

-- A left; its admission token is still valid but must not take a slot back past the
-- capacity (or past anyone waiting)
at(now + 46)
request({ room = "shop", uri = "/", accept = "text/html", cookies = { corvus_a_shop = a_a2 } })
wr.access()
eq(redis.op .. ":" .. ngx.ctx.corvus_wr, "enter:queue", "a released session replaying its token is queued, not let back in")
eq(F.zset("corvus:wr:{shop}:active")[a_a2:match("^v3%.%x+%.a%.shop%.(%x+)%.")], nil, "the released session holds no slot")

-- an admitted visitor whose session the store no longer knows re-enters
F.wipe()
at(now + 50)
status({ ip = "203.0.113.8", cookies = { corvus_a_shop = a_b } })
eq(out.body.status, "active", "store lost its state: admission token holder is let back in")

-- ---------------------------------------------------------------- store failures
-- NOSCRIPT: the script is sent once with EVAL
redis.noscript, redis.evals = true, 0
at(now + 70)
request({ room = "shop", uri = "/", ip = "203.0.113.8", cookies = { corvus_a_shop = a_b } })
wr.access()
eq(redis.evals .. ":" .. ngx.ctx.corvus_wr, "1:refresh", "NOSCRIPT falls back to EVAL")

-- out of memory is overload ("busy"), never fail-open
redis.reply_err = "OOM command not allowed when used memory > 'maxmemory'"
errors = 0
request({ room = "shop", uri = "/", ip = "203.0.113.9", accept = "text/html" })
wr.access()
local q_c = set_cookies().corvus_q_shop
request({ room = "shop", uri = "/", ip = "203.0.113.9", accept = "text/html", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(
  ngx.ctx.corvus_wr .. ":" .. out.status .. ":" .. out.headers["Retry-After"],
  "full:429:30",
  "store out of memory: queue full page"
)
eq(wr._breaker_state({ name = "shop" }), "closed", "OOM does not open the circuit breaker")
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(out.body.status, "full", "store out of memory: 429 JSON for API clients")
status({ ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
eq(out.status .. ":" .. out.body.status, "429:full", "status endpoint reports a full store as busy")
at(now + 90)
request({ room = "shop", uri = "/", ip = "203.0.113.8", cookies = { corvus_a_shop = a_b } })
wr.access()
eq(ngx.ctx.corvus_wr, "pass-stale", "an admitted visitor is never blocked by a full store")

-- an error reply from the store: fail policy applies, breaker stays closed
redis.reply_err = "ERR unknown command"
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(ngx.ctx.corvus_wr .. ":" .. tostring(out.status), "fail-open:nil", "fail-open room lets the visitor through")
eq(wr._breaker_state({ name = "shop" }), "closed", "an error reply does not open the breaker")
status({ ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
eq(out.status .. ":" .. tostring(out.body.degraded), "200:true", "status of a fail-open room: active (degraded)")

-- A store that was reached but did not answer in time is overloaded, not down: new
-- visitors are told the queue is busy, never let through, even in a fail-open room.
redis.reply_err = "timeout"
at(now + 100)
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(ngx.ctx.corvus_wr .. ":" .. tostring(out.status), "full:429", "slow store: the visitor is told the queue is busy")
local st, why = wr._breaker_state({ name = "shop" })
eq(st .. ":" .. tostring(why), "open:slow", "a timeout opens the breaker as slow")
calls = redis.connects
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(redis.connects - calls, 0, "breaker open: no connection attempt")
eq(ngx.ctx.corvus_wr .. ":" .. tostring(out.status), "full:429", "breaker open (slow): still busy, not fail-open")
status({ ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
eq(out.status .. ":" .. out.body.status, "429:full", "status while the store is slow: busy, not active")
request({ room = "shop", uri = "/", ip = "203.0.113.8", cookies = { corvus_a_shop = a_b } })
wr.access()
eq(ngx.ctx.corvus_wr, "pass-stale", "an admitted visitor is not blocked by a slow store")
-- the breaker belongs to the room: another room still uses the store
eq(wr._breaker_state({ name = "vip-room" }), "closed", "another room's breaker stays closed")

-- half-open: after the open time one request probes the store; the others still get
-- the breaker's answer until the probe succeeds
at(now + 104)
eq(wr._breaker_state({ name = "shop" }), "half-open", "after 3 s the breaker is half-open")
calls = redis.connects
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(redis.connects - calls, 1, "half-open: one request probes the store")
st, why = wr._breaker_state({ name = "shop" })
eq(st .. ":" .. tostring(why), "open:slow", "a failed probe opens the breaker again")
at(now + 108)
eq(wr._breaker_state({ name = "shop" }), "open", "the second open period is longer (6 s)")
at(now + 111)
redis.reply_err = nil
ngx.shared.corvus_wr_state:set("p:shop", true, 2) -- another request is probing
calls = redis.connects
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(
  redis.connects - calls .. ":" .. ngx.ctx.corvus_wr,
  "0:full",
  "while a probe is in flight the others are not sent to the store"
)
ngx.shared.corvus_wr_state:delete("p:shop")
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(redis.connects - calls, 1, "the next request probes")
eq(wr._breaker_state({ name = "shop" }), "closed", "a successful probe closes the breaker")

-- an unreachable store opens the breaker as down: the room's fail policy applies
redis.down = true
at(now + 120)
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
st, why = wr._breaker_state({ name = "shop" })
eq(st .. ":" .. tostring(why), "open:down", "a connection failure opens the breaker as down")
eq(ngx.ctx.corvus_wr, "fail-open", "store down: fail policy")
calls = redis.connects
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(redis.connects - calls .. ":" .. ngx.ctx.corvus_wr, "0:fail-open", "breaker open (down): no connection, fail policy")
errors = 0
request({ uri = "/__corvus/wr/shop/status", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.endpoint()
eq(
  out.status .. ":" .. out.body.status .. ":" .. tostring(out.body.degraded) .. ":" .. errors,
  "200:active:true:0",
  "status poll with the breaker open: degraded, no repeated ERR log"
)
redis.down = false
at(now + 124)
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(wr._breaker_state({ name = "shop" }), "closed", "the store is back: the probe closes the breaker")

-- Requests already sent when the breaker opens (here: another worker opened it while
-- this one waited for the store) neither lengthen nor close it.
local function opened_meanwhile()
  local d = ngx.shared.corvus_wr_state
  d:set("o:shop", "slow", 3)
  d:set("h:shop", "slow", 600)
  d:set("n:shop", 1, 600)
end
at(now + 130)
redis.on_eval, redis.reply_err = opened_meanwhile, "timeout"
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
redis.on_eval, redis.reply_err = nil, nil
at(now + 134)
eq(wr._breaker_state({ name = "shop" }), "half-open", "a failure sent before the breaker opened does not lengthen it")
ngx.shared.corvus_wr_state:delete("h:shop")
ngx.shared.corvus_wr_state:delete("n:shop")
at(now + 140)
redis.on_eval = opened_meanwhile
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
redis.on_eval = nil
at(now + 144)
eq(wr._breaker_state({ name = "shop" }), "half-open", "an answer sent before the breaker opened does not close it")
request({ room = "shop", uri = "/", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.access()
eq(wr._breaker_state({ name = "shop" }), "closed", "the probe closes it")
redis.reply_err = nil

-- ---------------------------------------------------------------- fail-closed room, network binding, AUTH
at(now + 200)
POLICY = nil
ENV.CORVUS_REDIS_PASSWORD, ENV.CORVUS_REDIS_HOST, ENV.CORVUS_REDIS_PORT = "pw", "127.0.0.1", "6390"
ENV.CORVUS_DEBUG_KEY = "debug-key-0123456789"
POLICY = {
  waitrooms = {
    shop = { capacity = 1, refresh = 15, max_new_per_ip = 3, shuffle_window = 0 },
    ["vip-room"] = { capacity = 1, fail = "closed", bind_ip = true, max_new_per_ip = 0 },
  },
}
f = assert(io.open(policy_path, "w"))
f:write("POLICY")
f:close()
eq(init_err(policy_path), nil, "re-init with a store password and the debug key")
os.remove(policy_path)

request({ room = "vip-room", uri = "/", ip = "2001:db8:1:2::9", accept = "text/html" })
wr.access()
local q_v = set_cookies().corvus_q_vip_room
eq(q_v ~= nil, true, "cookie name uses the room name with underscores")
request({ room = "vip-room", uri = "/", ip = "2001:db8:1:2::9", cookies = { corvus_q_vip_room = q_v } })
wr.access()
eq(ngx.ctx.corvus_wr, "admit", "network-bound room admits from the same network")
eq(redis.argv[12], "10000", "the line forms in random order for 10 s by default")
eq(redis.host .. ":" .. redis.port .. ":" .. redis.user, "127.0.0.1:6390:corvus", "configured store address, AUTH as corvus")
eq(redis.auths > 0, true, "AUTH sent on a fresh connection")
local a_v = set_cookies().corvus_a_vip_room
request({ room = "vip-room", uri = "/", ip = "2001:db8:1:ffff::1", cookies = { corvus_a_vip_room = a_v } })
wr.access()
eq(ngx.ctx.corvus_wr, "pass", "same /48: the token verifies")
request({
  room = "vip-room",
  uri = "/",
  ip = "2001:db8:2::1",
  accept = "text/html",
  cookies = { corvus_a_vip_room = a_v, corvus_q_vip_room = q_v },
})
wr.access()
eq(ngx.ctx.corvus_wr, "cookie-check", "another network: the copied cookies do not verify")
local auths = redis.auths
redis.reused = 2
request({ room = "vip-room", uri = "/", ip = "2001:db8:1:2::9", cookies = { corvus_q_vip_room = q_v } })
wr.access()
eq(redis.auths, auths, "a pooled connection is not authenticated again")
redis.reused = 0

-- A store too busy to answer AUTH on a new connection is overloaded, not down: the
-- queue is busy (429), not the fail policy.
redis.auth_err = "timeout"
at(now + 200)
request({ room = "vip-room", uri = "/", ip = "2001:db8:1:2::9", cookies = { corvus_q_vip_room = q_v } })
wr.access()
eq(ngx.ctx.corvus_wr .. ":" .. out.status, "full:429", "AUTH timeout: busy, not the fail policy")
local st2, why2 = wr._breaker_state({ name = "vip-room" })
eq(st2 .. ":" .. tostring(why2), "open:slow", "AUTH timeout opens the breaker as slow")
redis.auth_err = nil

redis.bad_auth = true
errors = 0
at(now + 210)
request({ room = "vip-room", uri = "/", ip = "2001:db8:1:2::9", accept = "text/html", cookies = { corvus_q_vip_room = q_v } })
wr.access()
eq(
  ngx.ctx.corvus_wr .. ":" .. out.status .. ":" .. out.headers["Retry-After"],
  "fail-closed:503:10",
  "fail-closed room: 503 page when the store is unavailable"
)
eq(errors > 0, true, "store failure logged")
at(now + 220)
request({ room = "vip-room", uri = "/", ip = "2001:db8:1:2::9", method = "POST", cookies = { corvus_q_vip_room = q_v } })
wr.access()
eq(out.status .. ":" .. out.body.status, "503:unavailable", "fail-closed room: 503 JSON for API clients")
at(now + 230)
request({ uri = "/__corvus/wr/vip-room/status", ip = "2001:db8:1:2::9", cookies = { corvus_q_vip_room = q_v } })
wr.endpoint()
eq(out.status .. ":" .. out.body.status, "503:unavailable", "status of a fail-closed room: 503")
at(now + 240)
request({
  uri = "/__corvus/wr/vip-room/leave",
  method = "POST",
  ip = "2001:db8:1:2::9",
  sfs = "same-origin",
  cookies = { corvus_q_vip_room = q_v },
})
wr.endpoint()
eq(out.status, 503, "leave while the store is unavailable: 503, cookies kept")
eq(set_cookies().corvus_q_vip_room, nil, "cookies not cleared when the release failed")
redis.bad_auth = false
redis.down = true
at(now + 250)
request({ uri = "/__corvus/wr/vip-room/reset", method = "POST", debug_key = "debug-key-0123456789" })
wr.endpoint()
eq(out.status, 503, "reset while the store is down: 503")
redis.down = false

-- ---------------------------------------------------------------- reset / stats (debug key)
at(now + 300)
request({ uri = "/__corvus/wr/shop/stats" })
wr.endpoint()
eq(out.status, 403, "stats without the debug key refused")
request({ uri = "/__corvus/wr/shop/stats", debug_key = "wrong" })
wr.endpoint()
eq(out.status, 403, "stats with a wrong key refused")
request({ uri = "/__corvus/wr/shop/reset", method = "POST", debug_key = "wrong" })
wr.endpoint()
eq(out.status, 403, "reset with a wrong key refused")
request({ uri = "/__corvus/wr/shop/stats", debug_key = "debug-key-0123456789" })
wr.endpoint()
eq(
  out.status .. ":" .. out.body.room .. ":" .. out.body.capacity .. ":" .. redis.op,
  "200:shop:1:stats",
  "stats with the debug key"
)
request({ uri = "/__corvus/wr/shop/reset", method = "POST", debug_key = "debug-key-0123456789" })
wr.endpoint()
eq(out.status .. ":" .. out.body.status .. ":" .. #redis.deleted, "200:reset:7", "reset wipes the seven keys of the room")
redis.reply_err = "ERR boom"
request({ uri = "/__corvus/wr/shop/stats", debug_key = "debug-key-0123456789" })
wr.endpoint()
eq(out.status, 503, "stats while the store fails: 503")
redis.reply_err = nil
request({ uri = "/__corvus/wr/shop/unknown" })
wr.endpoint()
eq(out.status .. ":" .. out.body.status, "404:not_found", "unknown action")
request({ uri = "/__corvus/wr/shop/status", method = "DELETE" })
wr.endpoint()
eq(out.status, 404, "wrong method")

-- A status poll with the breaker open on a fail-closed room stays 503 without logging;
-- a different error while the breaker is closed still logs one ERR line.
at(now + 400)
redis.down = true
request({ room = "vip-room", uri = "/", ip = "2001:db8:1:2::9", cookies = { corvus_q_vip_room = q_v } })
wr.access()
eq(wr._breaker_state({ name = "vip-room" }), "open", "vip-room breaker open")
errors = 0
request({ uri = "/__corvus/wr/vip-room/status", ip = "2001:db8:1:2::9", cookies = { corvus_q_vip_room = q_v } })
wr.endpoint()
eq(out.status .. ":" .. out.body.status .. ":" .. errors, "503:unavailable:0", "fail-closed status poll: 503 and no ERR log")
at(now + 500)
redis.down = false
redis.reply_err = "ERR broken connection"
errors = 0
request({ uri = "/__corvus/wr/shop/status", ip = "203.0.113.9", cookies = { corvus_q_shop = q_c } })
wr.endpoint()
eq(errors, 1, "a non-circuit-open status error still logs one ERR line")
redis.reply_err = nil

T.done("waitroom_access_test")
