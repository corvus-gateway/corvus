-- Request handling in corvus/rules.lua, end to end with the real challenge, login,
-- under-attack, IP list and client-key modules: loading rules.json (init), the rewrite
-- phase (bans, block / allow / log / challenge rules, exploit and body blocking, under
-- attack mode, login page), the challenge and login endpoints, the status-port handlers
-- for under-attack activations and sign-in sessions, and bad-behaviour counting.
-- Run with plain LuaJIT from the repository root (CI lua job):
--   luajit gateway/test/rules_request_test.lua
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
local eq = T.eq

-- ---------------------------------------------------------------- stand-ins

-- JSON: texts are tokens for prepared tables; encoding a table makes a new token
local JSON, json_n = {}, 0
package.loaded["cjson.safe"] = {
  decode = function(s) return JSON[s] end,
  encode = function(v)
    json_n = json_n + 1
    local tok = "json#" .. json_n
    JSON[tok] = v
    return tok
  end,
}

-- body inspection is tested in body_test.lua: here it answers what the test sets
local BODY = { sig = nil, text = nil }
local signatures
package.loaded["corvus.body"] = {
  UNINSPECTED = { encoded = true, unreadable = true },
  inspect = function(_, skip)
    BODY.inspected = true
    ngx.ctx.corvus_body_len = BODY.len
    BODY.skip = skip
    if skip and BODY.sig and skip[BODY.sig] then return nil end
    return BODY.sig
  end,
  text = function()
    ngx.ctx.corvus_body_len = BODY.len
    return BODY.text
  end,
  set_signatures = function(l) signatures = l end,
}
local recorded = 0
package.loaded["corvus.accesslog"] = { record = function() recorded = recorded + 1 end }

-- regular expressions: plain substrings; "(" does not compile
ngx.re = {
  find = function(s, p, opt)
    if p == "(" then return nil, nil, "missing closing parenthesis" end
    if opt == "joi" then
      s, p = s:lower(), p:lower()
    end
    local a, b = s:find(p, 1, true)
    return a, b
  end,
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
    if self.full then return nil, "no memory" end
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
  function d:get_keys()
    local out = {}
    for k in pairs(self.data) do
      if self:get(k) ~= nil then out[#out + 1] = k end
    end
    return out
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

local SECRET = string.rep("s", 40)
local STATUS_KEY = "k3y-0123456789abcdef"
local ENV = { CORVUS_WR_SECRET = SECRET, CORVUS_STATUS_KEY = STATUS_KEY }
local real_getenv = os.getenv
os.getenv = function(k)
  if k:sub(1, 7) == "CORVUS_" then return ENV[k] end
  return real_getenv(k)
end

local warned, errors = 0, 0
ngx.HTTP_OK, ngx.HTTP_POST = 200, 8
ngx.log = function(level)
  if level == ngx.WARN then
    warned = warned + 1
  else
    errors = errors + 1
  end
end
ngx.http_time = function(t) return "time:" .. t end
ngx.escape_uri = function(s)
  return (s:gsub("[^%w/._~-]", function(c) return ("%%%02X"):format(c:byte()) end))
end
local clock_frac = 0.25
ngx.now = function() return ngx.time() + clock_frac end
ngx.location = {}

local function v4(s)
  local a, b, c, d = s:match("^(%d+)%.(%d+)%.(%d+)%.(%d+)$")
  return string.char(tonumber(a), tonumber(b), tonumber(c), tonumber(d))
end

-- One request. o: method, uri, request_uri, ip, bin (binary address; from ip when IPv4),
-- host, scheme, args, headers (name → value, as $http_ variables), cookies, post, query,
-- body (raw request body), vars (other variables), fetch (Sec-Fetch-Mode, default
-- "navigate"; false: none).
local out
local function request(o)
  out = { headers = {}, body = nil, exit = nil, redirect = nil, req_set = {}, req_cleared = {}, said = nil }
  local ip = o.ip or "203.0.113.7"
  ngx.ctx = {}
  ngx.status = nil
  ngx.header = out.headers
  ngx.var = {
    remote_addr = ip,
    realip_remote_addr = o.peer or ip,
    binary_remote_addr = o.bin or (ip:match("^%d+%.%d+%.%d+%.%d+$") and v4(ip)) or nil,
    host = o.host or "app.example",
    http_host = o.host or "app.example",
    scheme = o.scheme or "https",
    uri = o.uri or "/",
    request_uri = o.request_uri or o.uri or "/",
    args = o.args,
    request_id = "rid-1",
    corvus_rule = "",
    corvus_exploit = o.exploit or "",
    corvus_host = "app.example",
    status = o.status,
    -- a page load unless the test says otherwise (fetch = "cors" | false: no header)
    http_sec_fetch_mode = o.fetch == nil and "navigate" or o.fetch or nil,
  }
  for k, v in pairs(o.headers or {}) do
    ngx.var["http_" .. k] = v
  end
  for k, v in pairs(o.cookies or {}) do
    ngx.var["cookie_" .. k] = v
  end
  for k, v in pairs(o.vars or {}) do
    ngx.var[k] = v
  end
  -- like nginx, variable names are looked up in lower case ($http_X_Api_Key)
  setmetatable(ngx.var, {
    __index = function(t, k)
      local l = type(k) == "string" and k:lower()
      if l and l ~= k then return rawget(t, l) end
    end,
  })
  ngx.req = {
    get_method = function() return o.method or "GET" end,
    http_version = function() return o.http_version or 1.1 end,
    read_body = function() end,
    get_post_args = function() return o.post end,
    get_uri_args = function() return o.query or {} end,
    get_body_data = function() return o.body end,
    get_headers = function() return { cookie = o.headers and o.headers.cookie } end,
    set_header = function(k, v) out.req_set[k] = v end,
    clear_header = function(k) out.req_cleared[k] = true end,
  }
  ngx.print = function(b) out.body = b end
  ngx.say = function(...) out.said = table.concat({ ... }) end
  ngx.exit = function(s) out.exit = s end
  ngx.redirect = function(to, s)
    out.redirect, out.exit = to, s
  end
  return out
end

local rules = require("corvus.rules")
local challenge = require("corvus.challenge")
local login = require("corvus.login")

-- ---------------------------------------------------------------- configuration files

local dir = os.getenv("TMPDIR") or "/tmp"
local base = dir .. "/corvus-rules-test-" .. tostring(os.time()) .. "-"
local files = {}
local function write(name, data)
  local p = base .. name
  local f = assert(io.open(p, "wb"))
  f:write(data)
  f:close()
  files[#files + 1] = p
  return p
end

local function u32(n)
  return string.char(n % 256, math.floor(n / 256) % 256, math.floor(n / 65536) % 256, math.floor(n / 16777216) % 256)
end
-- country database (see control/internal/geoip): IPv4 0.0.0.0 → ZZ, 203.0.113.0 → KR,
-- 203.0.114.0 → ZZ; IPv6 :: → ZZ, 2001:db8:: → DE
local geo = "CVGEO1\0\0"
  .. u32(3)
  .. u32(2)
  .. u32(0)
  .. u32(0xCB007100)
  .. u32(0xCB007200)
  .. "ZZ"
  .. "KR"
  .. "ZZ"
  .. string.rep("\0", 16)
  .. "\32\1\13\184"
  .. string.rep("\0", 12)
  .. "ZZ"
  .. "DE"
local v6_de = "\32\1\13\184\0\1" .. string.rep("\0", 9) .. "\5"

local GOLDEN = "gateway/test/testdata/iplist.bin" -- contains 198.51.100.0/24 (iplist_test.lua)
local GOLDEN_SHA = "648182455c7c6f448cef8cff038c87abec0f082058bbb2d612551360677d18d9"

local function cond(f, op, v, extra)
  local c = { f = f, op = op, v = v }
  for k, x in pairs(extra or {}) do
    c[k] = x
  end
  return c
end

local CFG = {
  rules = {
    -- 1: block /admin unless the client is in 203.0.113.0/24 or in the IP list
    {
      id = 1,
      action = "block",
      groups = {
        {
          cond("http.path", "starts_with", { "/admin" }),
          cond(
            "ip.src",
            "not_in",
            { "cb007100/24", "20010db8000100000000000000000000/48", "nonsense" },
            { l = { { p = GOLDEN, h = GOLDEN_SHA } } }
          ),
        },
      },
    },
    -- 2: drop the connection for listed bots
    { id = 2, action = "block", status = 444, groups = { { cond("http.user_agent_list", "in", { "BadBot", "" }) } } },
    -- 3: API key: allow, and skip the login page
    { id = 3, action = "allow", skip_auth = true, groups = { { cond("http.header", "eq", { "sesame" }, { n = "X-Api-Key" }) } } },
    -- 4: log requests from KR or DE
    { id = 4, action = "log", groups = { { cond("ip.country", "in", { "KR", "DE" }) } } },
    -- 5: cookie challenge for /shop
    {
      id = 5,
      action = "challenge",
      challenge = { mode = "cookie" },
      groups = { { cond("http.path", "starts_with", { "/shop" }) } },
    },
    -- 6: allow OPTIONS (the login page still applies)
    { id = 6, action = "allow", groups = { { cond("http.method", "eq", { "OPTIONS" }) } } },
    -- 7: proof-of-work challenge for /pow
    {
      id = 7,
      action = "challenge",
      challenge = { mode = "js", difficulty = 12 },
      groups = { { cond("http.path", "eq", { "/pow" }) } },
    },
    -- 8: an invalid regex never matches; second group: body text
    {
      id = 8,
      action = "block",
      groups = { { cond("http.path", "matches", { "(" }) }, { cond("http.body", "contains", { "evil" }) } },
    },
    -- 9: API paths: no challenge, no SQL-injection pattern, no react2shell body signature
    {
      id = 9,
      action = "skip",
      skip = { "challenge", "exploits:sqli", "body:react2shell", "unknown", "nope:x" },
      groups = { { cond("http.path", "starts_with", { "/api/" }) }, { cond("http.path", "eq", { "/pow" }) } },
    },
    -- 10: uploads: no body inspection
    { id = 10, action = "skip", skip = { "body" }, groups = { { cond("http.path", "eq", { "/upload" }) } } },
    -- 11: everything below /open: no attack-pattern blocking at all
    { id = 11, action = "skip", skip = { "exploits" }, groups = { { cond("http.path", "starts_with", { "/open" }) } } },
  },
  hosts = {
    ["1"] = { rules = { 1, 2, 3, 4, 5, 6, 7, 8 }, cf = true, exploits = true, body = "block", body_max = 4096 },
    ["2"] = { rules = {} },
    ["3"] = { rules = {}, under_attack = { on = true, mode = "cookie" } },
    ["4"] = { rules = {}, under_attack = { on = false, mode = "cookie" } },
    ["5"] = { rules = { 3, 6 }, login = { mode = "pin", hours = 24 } },
    ["6"] = { rules = {}, login = { mode = "users", pass_user = true, exclude = { "/public/" } } },
    ["7"] = { rules = {}, body = "log" },
    ["8"] = { rules = { 3 }, exploits = true, under_attack = { on = true, mode = "cookie" } },
    r9 = { rules = { 5 } },
    ["10"] = {
      rules = { 9, 10, 11, 2, 7 },
      exploits = true,
      body = "block",
      body_max = 4096,
      under_attack = { on = true, mode = "cookie" },
    },
    -- under attack with a parent-domain pass cookie (11, 12), and without (13)
    ["11"] = { rules = {}, under_attack = { on = true, mode = "cookie", cookie_domain = "Example.TEST" } },
    ["12"] = { rules = { 5 }, under_attack = { on = true, mode = "cookie", cookie_domain = "example.test" } },
    ["13"] = { rules = {}, under_attack = { on = true, mode = "cookie" } },
  },
  body_signatures = { { "x", "y", "jo" } },
}
CFG.geo = write("geo.bin", geo)
CFG.block_page = write("block.html", "<p>{{STATUS}}|{{RID}}|{{HOST}}|{{IP}}|{{TIME}}|{{NOPE}}</p>")
CFG.error_page = write("error.html", "<p>error {{STATUS}} {{HOST}}</p>")
CFG.challenge_page = write("challenge.html", "{{MODE}}|{{BITS}}|{{TOKEN}}|{{RETURN}}")
CFG.login_page =
  write("login.html", "{{MODE}}|{{STATE}}|{{ERROR}}|{{CSRF}}|{{RETURN}}|{{USER}}|{{STEP}}|{{QR}}|{{KEY}}|{{RETRY}}")
JSON.RULES = CFG
local rules_path = write("rules.json", "RULES")

-- ---------------------------------------------------------------- init

rules.init(base .. "missing.json") -- no file: nothing configured
request({ uri = "/admin" })
rules.rewrite(1)
eq(out.exit, nil, "no rules file: requests pass")

local bad_path = write("bad.json", "NOT-JSON")
errors = 0
rules.init(bad_path)
eq(errors, 1, "unparsable rules file is logged")

JSON.BADLIST = {
  rules = {
    { id = 1, action = "block", groups = { { cond("ip.src", "in", {}, { l = { { p = base .. "nolist.bin", h = "00" } } }) } } },
  },
}
local badlist_path = write("badlist.json", "BADLIST")
local ok, err = pcall(rules.init, badlist_path)
eq(ok, false, "an unusable IP list file rejects the configuration")
eq(tostring(err):find("IP list file", 1, true) ~= nil, true, "the error names the IP list file")

errors, warned = 0, 0
rules.init(rules_path)
eq(errors, 1, "invalid regex reported once at load")
eq(warned, 0, "signing secret present: no temporary key")
eq(signatures == CFG.body_signatures, true, "body signatures handed to the body module")

local now = 1800000000
T.set_time(now)
local bans, bb, bb_q, ua, signin = dict(), dict(), dict(), dict(), dict()
ngx.shared = { corvus_bans = bans, corvus_bb = bb, corvus_bb_q = bb_q, corvus_ua = ua, corvus_signin = signin }

-- ---------------------------------------------------------------- rewrite: hosts without work

request({ uri = "/admin" })
rules.rewrite(99)
eq(out.exit, nil, "unknown host: nothing to do")
request({ uri = "/admin", headers = { x_corvus_user = "admin" } })
rules.rewrite(2)
eq(out.exit, nil, "idle host: passes")
eq(out.req_cleared["X-Corvus-User"], true, "a client-sent X-Corvus-User never reaches the backend")

-- ---------------------------------------------------------------- rewrite: block rules

request({ uri = "/admin/users", ip = "192.0.2.10" })
rules.rewrite(1)
eq(ngx.status .. ":" .. out.exit, "403:200", "block rule: block page with status 403")
eq(out.body, "<p>403|rid-1|app.example|192.0.2.10|time:" .. now .. "|</p>", "block page placeholders (unknown ones empty)")
eq(ngx.var.corvus_rule, "1:block", "rule recorded for the log")
eq(out.headers["Cache-Control"], "no-store", "block page is never cached")

request({ uri = "/admin/users", ip = "192.0.2.10", host = "a<b>&\"'.example" })
rules.rewrite(1)
eq(out.body:find("a&lt;b&gt;&amp;&quot;&#39;.example", 1, true) ~= nil, true, "placeholder values are HTML-escaped")

request({ uri = "/admin/users", ip = "203.0.113.50" })
rules.rewrite(1)
eq(out.exit, nil, "client inside the allowed IPv4 network passes")
eq(ngx.var.corvus_rule, "4:log", "log rule recorded (country from the database)")
eq(ngx.var.corvus_cc, "KR", "country stored for the access log")
request({ uri = "/admin/users", ip = "198.51.100.77" })
rules.rewrite(1)
eq(out.exit, nil, "client in the referenced IP list passes")
eq(ngx.var.corvus_rule, "", "no country match: nothing logged")
request({ uri = "/admin", ip = "2001:db8:1::5", bin = v6_de })
rules.rewrite(1)
eq(out.exit, nil, "client inside the allowed IPv6 network passes")
eq(ngx.var.corvus_cc, "DE", "IPv6 country lookup")
request({ uri = "/admin", ip = "2001:db8:2::5", bin = "\32\1\13\184\0\2" .. string.rep("\0", 9) .. "\5" })
rules.rewrite(1)
eq(ngx.status, 403, "IPv6 client outside the network is blocked")
request({ uri = "/admin", ip = "weird", bin = "xx" })
rules.rewrite(1)
eq(ngx.status, 403, "an address of unknown family is not in any network")

request({ uri = "/", headers = { user_agent = "Mozilla BADBOT/2.0" } })
rules.rewrite(1)
eq(out.exit, 444, "status 444: connection closed without a page")
eq(out.body, nil, "444 sends no body")
request({ uri = "/" })
rules.rewrite(1)
eq(out.exit, nil, "no User-Agent: never in a User-Agent list")

-- Cloudflare's country header counts only when real-IP processing replaced the peer address
request({ uri = "/", ip = "192.0.2.10", peer = "173.245.48.1", headers = { cf_ipcountry = "DE" } })
rules.rewrite(1)
eq(ngx.var.corvus_rule, "4:log", "CF-IPCountry trusted behind Cloudflare")
request({ uri = "/", ip = "192.0.2.10", headers = { cf_ipcountry = "DE" } })
rules.rewrite(1)
eq(ngx.var.corvus_rule, "", "CF-IPCountry from a direct client ignored")
request({ uri = "/", ip = "192.0.2.10", peer = "173.245.48.1", headers = { cf_ipcountry = "de" } })
rules.rewrite(1)
eq(ngx.var.corvus_rule, "", "malformed CF-IPCountry ignored")

-- ---------------------------------------------------------------- rewrite: allow rules

request({ uri = "/admin", ip = "192.0.2.10", headers = { x_api_key = "sesame" }, exploit = "sqli" })
BODY.sig = "sqli"
rules.rewrite(1)
eq(ngx.status .. ":" .. ngx.var.corvus_rule, "403:1:block", "an allow rule further down does not undo an earlier block rule")
request({ uri = "/api", ip = "192.0.2.10", headers = { x_api_key = "sesame" }, exploit = "sqli" })
rules.rewrite(1)
eq(out.exit, nil, "allow rule: passes, attack-pattern and body blocking skipped")
eq(
  ngx.var.corvus_rule .. ":" .. ngx.var.corvus_skip .. ":" .. ngx.var.corvus_auth,
  "3:allow:1:off",
  "allow with skip_auth turns Basic auth off"
)
BODY.sig = nil

-- ---------------------------------------------------------------- rewrite: exploit and body blocking

request({ uri = "/search", exploit = "sqli" })
rules.rewrite(1)
eq(ngx.status, 403, "attack pattern in the request: blocked")
request({ uri = "/search" })
BODY.sig = "log4shell"
rules.rewrite(1)
eq(ngx.status .. ":" .. ngx.var.corvus_body, "403:log4shell:block", "body signature on a blocking host")
BODY.sig = "skip:too_large"
request({ uri = "/upload" })
rules.rewrite(1)
eq(tostring(out.exit) .. ":" .. ngx.var.corvus_body, "nil:skip:too_large", "body above the limit passes, logged as skipped")
BODY.sig = "encoded"
request({ uri = "/upload" })
rules.rewrite(1)
eq(ngx.status, 403, "blocking host refuses a body it cannot inspect")
request({ uri = "/upload" })
rules.rewrite(7)
eq(tostring(out.exit) .. ":" .. ngx.var.corvus_body, "nil:skip:encoded", "log-only host records it as not inspected")
BODY.sig = "log4shell"
request({ uri = "/upload" })
rules.rewrite(7)
eq(tostring(out.exit) .. ":" .. ngx.var.corvus_body, "nil:log4shell:log", "log-only host records a detection")
BODY.sig = nil
BODY.text = "an evil payload"
request({ uri = "/comment", method = "POST" })
rules.rewrite(1)
eq(ngx.var.corvus_rule .. ":" .. ngx.status, "8:block:403", "http.body condition (second group of the rule)")
BODY.text = nil

-- ---------------------------------------------------------------- rewrite: bans

bans:set("192.0.2.66", "0")
bans:set("2001:0db8:00aa:00bb", "bb")
request({ uri = "/", ip = "192.0.2.66" })
rules.rewrite(2)
eq(ngx.status .. ":" .. ngx.var.corvus_ban, "403:1", "banned address blocked even on a host without rules")
request({ uri = "/.well-known/acme-challenge/tok", ip = "192.0.2.66" })
rules.rewrite(2)
eq(out.exit, nil, "certificate validation is never blocked by a ban")
request({ uri = "/", ip = "2001:db8:aa:bb::99" })
rules.rewrite(2)
eq(ngx.status, 403, "IPv6 client banned by its /64")
request({ uri = "/", ip = "2001:db8:aa:cc::99" })
rules.rewrite(2)
eq(out.exit, nil, "another /64 is not banned")
request({ uri = "/.well-known/acme-challenge/tok", ip = "192.0.2.10", exploit = "sqli" })
rules.rewrite(1)
eq(out.exit, nil, "certificate validation skips rules and attack patterns")

-- ---------------------------------------------------------------- challenge rule and verify endpoint

request({ uri = "/shop/cart", request_uri = "/shop/cart?id=1" })
rules.rewrite(1)
eq(ngx.status .. ":" .. ngx.var.corvus_rule, "403:5:challenge", "challenge rule: challenge page with status 403")
eq(out.headers["X-Corvus-Challenge"] .. ":" .. out.headers["X-Robots-Tag"], "cookie:noindex", "challenge response headers")
eq(ngx.ctx.corvus_no_bb, true, "a challenge is not bad behaviour")
local mode, bits, token, ret = out.body:match("^(%l+)|(%d+)|([^|]+)|(.*)$")
eq(mode .. ":" .. bits .. ":" .. ret, "cookie:0:/shop/cart?id=1", "challenge page values (return to the original URL)")
request({ uri = "/shop/cart", method = "POST" })
rules.rewrite(1)
eq(out.body:match("|([^|]*)$"), "/", "a POST returns to the site root after the challenge")

request({ uri = challenge.VERIFY_PATH, method = "GET" })
rules.challenge_verify(1)
eq(out.exit .. ":" .. out.headers["Allow"], "405:POST", "verify: POST only")
request({ uri = challenge.VERIFY_PATH, method = "POST", post = { t = { token }, r = { "/shop/cart?id=1", "x" } } })
rules.challenge_verify(1)
eq(out.exit .. ":" .. out.redirect, "303:/shop/cart?id=1", "solved: back to the page")
eq(ngx.var.corvus_rule, "5:challenge_pass", "pass recorded")
local pass = out.headers["Set-Cookie"]:match("^__corvus_ch=([^;]+); Path=/; Max%-Age=86400; HttpOnly; SameSite=Lax; Secure$")
eq(pass ~= nil, true, "pass cookie set (Secure on https)")

request({ uri = "/shop/cart", cookies = { __corvus_ch = pass } })
rules.rewrite(1)
eq(out.exit, nil, "request with the pass goes through")
request({ uri = "/shop/cart", cookies = { __corvus_ch = pass }, ip = "192.0.2.10" })
rules.rewrite(1)
eq(ngx.status, 403, "the pass is bound to the client address")
request({ uri = "/pow", cookies = { __corvus_ch = pass } })
rules.rewrite(1)
eq(ngx.var.corvus_rule, "7:challenge", "a cookie-check pass does not satisfy a proof-of-work rule")
local pow_token = out.body:match("^js|12|([^|]+)|")

request({ uri = challenge.VERIFY_PATH, method = "POST", post = { t = pow_token, c = "x", r = "//evil.example" } })
rules.challenge_verify(1)
eq(ngx.status .. ":" .. ngx.var.corvus_rule, "403:7:challenge_fail", "wrong proof of work: a fresh challenge")
eq(out.body:match("|([^|]*)$"), "/", "an off-site return target becomes the site root")
local nonce = pow_token:match("%.(%x+)%.[%w_-]+$")
local counter = 0
while not challenge.pow_ok(nonce, tostring(counter), 12) do
  counter = counter + 1
end
request({ uri = challenge.VERIFY_PATH, method = "POST", scheme = "http", post = { t = pow_token, c = tostring(counter) } })
rules.challenge_verify(1)
eq(out.exit .. ":" .. out.redirect .. ":" .. ngx.var.corvus_rule, "303:/:7:challenge_pass", "solved proof of work")
eq(out.headers["Set-Cookie"]:find("Secure", 1, true), nil, "http: pass cookie without Secure")

request({ uri = challenge.VERIFY_PATH, method = "POST", post = "not a table" })
rules.challenge_verify(1)
eq(ngx.status .. ":" .. out.body:sub(1, 6), "403:<p>403", "no token: block page")
request({ uri = challenge.VERIFY_PATH, method = "POST", post = { t = token } })
rules.challenge_verify(2)
eq(ngx.status .. ":" .. ngx.var.corvus_rule, "403:", "a token of another host's rule is refused")
request({ uri = challenge.VERIFY_PATH, method = "POST", post = { t = token } })
rules.challenge_verify(99)
eq(ngx.status, 403, "unknown host: refused")
request({ uri = challenge.VERIFY_PATH, method = "POST", post = { t = token } })
rules.challenge_verify("r9")
eq(out.exit, 303, "redirection hosts verify their own challenge rules")

-- ---------------------------------------------------------------- under attack mode

request({ uri = "/" })
rules.rewrite(3)
eq(ngx.status .. ":" .. ngx.var.corvus_rule, "403:ua:challenge", "under attack (always on): every visitor is challenged")
local ua_token = out.body:match("^cookie|0|([^|]+)|")
request({ uri = "/__corvus/wr/shop/status" })
rules.rewrite(3)
eq(out.exit, nil, "the gateway's own endpoints are exempt")
request({ uri = challenge.VERIFY_PATH, method = "POST", post = { t = ua_token, r = "/x" } })
rules.challenge_verify(3)
eq(out.exit .. ":" .. ngx.var.corvus_rule, "303:ua:challenge_pass", "under-attack challenge solved")
local ua_pass = out.headers["Set-Cookie"]:match("^__corvus_ch=([^;]+)")
request({ uri = "/", cookies = { __corvus_ch = ua_pass } })
rules.rewrite(3)
eq(out.exit, nil, "visitor with a pass goes through")
request({ uri = challenge.VERIFY_PATH, method = "POST", post = { t = (ua_token:gsub("%.[%w_-]+$", ".AAAA")) } })
rules.challenge_verify(3)
eq(ngx.status .. ":" .. ngx.var.corvus_rule, "403:ua:challenge_fail", "forged under-attack token: a fresh challenge")

-- clients without a pass are marked for the log ("c"), also when an earlier check refuses
-- them: their blocked requests must not keep an automatic activation on
request({ uri = "/" })
rules.rewrite(3)
eq(ngx.var.corvus_ban, "c", "challenged client marked as unverified")
request({ uri = "/search", exploit = "sqli" })
rules.rewrite(8)
eq(ngx.status .. ":" .. ngx.var.corvus_ban .. ":" .. ngx.var.corvus_rule, "403:c:", "attack pattern refused before the challenge: still marked")
request({ uri = "/", cookies = { __corvus_ch = ua_pass } })
rules.rewrite(3)
eq(tostring(ngx.var.corvus_ban), "nil", "client with a pass not marked")
request({ uri = "/api", headers = { x_api_key = "sesame" } })
rules.rewrite(8)
eq(tostring(out.exit) .. ":" .. ngx.var.corvus_ban, "nil:", "allowed request is not challenged and not marked")

request({ uri = "/" })
rules.rewrite(4)
eq(out.exit, nil, "automatic mode: off until corvus-control activates it")

-- activations and exempt networks pushed by corvus-control
local pushes, last_push = 0, nil
local function push(fn, cfg, key, same)
  if not same then
    pushes = pushes + 1
    last_push = "push#" .. pushes
    JSON[last_push] = cfg
  end
  request({
    method = "PUT",
    body = (same or cfg ~= nil) and last_push or nil,
    headers = { x_corvus_status_key = key or STATUS_KEY },
  })
  fn()
  return out.said
end
eq(
  push(rules.set_under_attack, { hosts = { ["4"] = now + 600, ["9"] = now - 1 }, exempt = { "c6336400/24" } }),
  "1",
  "one activation stored"
)
eq(ua:get("h:4"), now + 600, "activation end stored")
request({ uri = "/" })
rules.rewrite(4)
eq(ngx.var.corvus_rule, "ua:challenge", "activated host challenges")
request({ uri = "/", ip = "198.51.100.20" })
rules.rewrite(4)
eq(out.exit, nil, "exempt network is not challenged")
T.set_time(now + 601)
request({ uri = "/" })
rules.rewrite(4)
eq(out.exit, nil, "the activation ends on its own")
T.set_time(now)
eq(push(rules.set_under_attack, { hosts = { ["4"] = now + 600 } }), "1", "activation again")
eq(push(rules.set_under_attack, { hosts = {} }), "0", "empty push")
eq(ua:get("h:4"), nil, "activations not pushed again are removed")
eq(ua:get("exempt") ~= nil, true, "exempt networks kept when the push has none")
eq(push(rules.set_under_attack, { nope = 1 }), "bad request", "push without hosts")
eq(ngx.status, 400, "bad request status")
eq(push(rules.set_under_attack, nil), "bad request", "push without a body")
ngx.shared.corvus_ua = nil
eq(push(rules.set_under_attack, { hosts = {} }), "no under-attack store", "missing shared dict")
eq(ngx.status, 503, "missing store status")
request({ uri = "/" })
rules.rewrite(3)
eq(ngx.var.corvus_rule, "ua:challenge", "always-on mode works without the shared dict")
ngx.shared.corvus_ua = ua

-- ---------------------------------------------------------------- login page: sessions

request({ uri = "/app", headers = { accept = "text/html,*/*" }, request_uri = "/app?x=1" })
rules.rewrite(5)
eq(out.exit .. ":" .. out.redirect, "302:/__corvus/login?r=/app%3Fx%3D1", "no session (browser): to the login page")
eq(
  ngx.var.corvus_rule .. ":" .. tostring(ngx.ctx.corvus_no_bb),
  "login:required:true",
  "login required recorded, not bad behaviour"
)
request({ uri = "/api/items", method = "POST" })
rules.rewrite(5)
eq(ngx.status .. ":" .. out.body, '401:{"error":"login_required","message":"Sign in first"}', "no session (API client): 401 JSON")
request({ uri = "/__corvus/login" })
rules.rewrite(5)
eq(out.exit, nil, "the login page itself needs no session")
request({ uri = "/public/logo.png", request_uri = "/public/logo.png" })
rules.rewrite(6)
eq(out.exit, nil, "excluded path needs no session")
request({ uri = "/public/../app", request_uri = "/public/%2e%2e/app", headers = { accept = "text/html" } })
rules.rewrite(6)
eq(out.exit, 302, "an excluded prefix hiding dot segments still needs a session")

request({ uri = "/api", headers = { x_api_key = "sesame" } })
rules.rewrite(5)
eq(out.exit, nil, "allow rule with skip_auth also skips the login page")
request({ uri = "/api", method = "OPTIONS" })
rules.rewrite(5)
eq(ngx.status, 401, "allow rule without skip_auth: the login page still applies")

local pin_session = login.make_session(5, 0, 3, 24, "app.example", now)
request({ uri = "/app", cookies = { __corvus_login = pin_session } })
rules.rewrite(5)
eq(ngx.status, 401, "no state pushed yet: no session is valid (fail closed)")

eq(
  push(rules.set_signin_sessions, {
    users = { ["7"] = 2, ["8"] = 1 },
    names = { ["7"] = "alice", ["8"] = "Bad Name" },
    hosts = { ["5"] = 3 },
    access = { ["6"] = { 7, 8 } },
  }),
  "2",
  "sign-in state pushed (two users)"
)
local v1 = signin:get("v")
push(rules.set_signin_sessions, nil, nil, true)
eq(signin:get("v"), v1, "an unchanged push does not bump the version")
eq(push(rules.set_signin_sessions, { users = {} }), "bad request", "unusable sign-in state refused")
eq(push(rules.set_signin_sessions, nil), "bad request", "push without a body refused")
eq(push(rules.set_signin_sessions, { users = {}, hosts = {} }, "wrong"), "forbidden", "status key required")
ngx.shared.corvus_signin = nil
eq(push(rules.set_signin_sessions, { users = {}, hosts = {} }), "no sign-in store", "missing shared dict")
ngx.shared.corvus_signin = signin

request({
  uri = "/app",
  cookies = { __corvus_login = pin_session },
  headers = { cookie = "a=1; __corvus_login=" .. pin_session .. "; b=2" },
})
rules.rewrite(5)
eq(out.exit, nil, "valid PIN session goes through")
eq(out.req_set["Cookie"], "a=1; b=2", "the session cookie is not passed to the backend")
request({ uri = "/app", cookies = { __corvus_login = pin_session }, headers = { cookie = "__corvus_login=" .. pin_session } })
rules.rewrite(5)
eq(out.req_cleared["Cookie"], true, "no other cookie: the Cookie header is removed")
request({ uri = "/app", cookies = { __corvus_login = "s1.garbage" } })
rules.rewrite(5)
eq(ngx.status, 401, "forged session refused")

local alice = login.make_session(6, 7, 2, 24, "app.example", now)
request({ uri = "/app", cookies = { __corvus_login = alice } })
rules.rewrite(6)
eq(out.req_set["X-Corvus-User"] .. ":" .. ngx.var.corvus_user, "alice:alice", "pass user: the user name is sent to the backend")
local odd = login.make_session(6, 8, 1, 24, "app.example", now)
request({ uri = "/app", cookies = { __corvus_login = odd } })
rules.rewrite(6)
eq(tostring(out.exit) .. ":" .. tostring(out.req_set["X-Corvus-User"]), "nil:nil", "a name unfit for a header is not sent")

-- a new PIN (version bump) ends the existing sessions
eq(
  push(
    rules.set_signin_sessions,
    { users = { ["7"] = 2 }, names = { ["7"] = "alice" }, hosts = { ["5"] = 4 }, access = { ["6"] = { 7 } } }
  ),
  "1",
  "state with a new PIN version"
)
request({ uri = "/app", cookies = { __corvus_login = pin_session } })
rules.rewrite(5)
eq(ngx.status, 401, "session of the old PIN version refused")
signin.full = true
eq(push(rules.set_signin_sessions, { users = {}, hosts = {} }):sub(1, 14), "sign-in store:", "a full shared dict is reported")
eq(ngx.status, 507, "full store status")
signin.full = false

-- ---------------------------------------------------------------- login page: form

request({ uri = "/__corvus/login" })
rules.login_page(2)
eq(out.exit, 404, "hosts without a login page have no login endpoint")
request({ uri = "/__corvus/login", method = "DELETE" })
rules.login_page(5)
eq(out.exit .. ":" .. out.headers["Allow"], "405:GET, POST", "other methods refused")

request({ uri = "/__corvus/login", query = { r = { "/app", "/x" } } })
rules.login_page(5)
local function view()
  return { (out.body or ""):match("^([^|]*)|([^|]*)|([^|]*)|([^|]*)|([^|]*)|([^|]*)|([^|]*)|([^|]*)|([^|]*)|([^|]*)$") }
end
local v = view()
eq(ngx.status .. ":" .. v[1] .. ":" .. v[2] .. ":" .. v[5], "200:pin:signin:/app", "GET: the sign-in form")
eq(out.headers["X-Frame-Options"] .. ":" .. out.headers["Referrer-Policy"], "DENY:same-origin", "login page headers")
local nonce_cookie = out.headers["Set-Cookie"][1]
local form_nonce = nonce_cookie:match("^__corvus_lt=(%x+); Path=/__corvus/; Max%-Age=600; HttpOnly; SameSite=Strict; Secure$")
eq(form_nonce ~= nil and #form_nonce, 32, "form nonce cookie issued")
local csrf = v[4]
request({ uri = "/__corvus/login", query = { r = "/__corvus/logout" }, cookies = { __corvus_lt = form_nonce } })
rules.login_page(5)
eq(out.headers["Set-Cookie"], nil, "an existing form nonce is reused")
eq(view()[5], "/", "never returns to the gateway's own endpoints")

local capture
ngx.location.capture = function(uri, opts)
  capture.uri, capture.req = uri, JSON[opts.body]
  if capture.status then return { status = capture.status, body = "" } end
  JSON.ANSWER = capture.answer
  return { status = 200, body = "ANSWER" }
end
local function post(host_id, args, answer, o)
  capture = { answer = answer, status = o and o.status }
  args.csrf = args.csrf or csrf
  request({
    uri = "/__corvus/login",
    method = "POST",
    post = args,
    scheme = o and o.scheme,
    headers = o and o.headers,
    cookies = { __corvus_lt = o and o.nonce or form_nonce },
  })
  rules.login_page(host_id)
  return view()
end

v = post(5, { secret = "1234", csrf = "k1.bad" }, nil)
eq(ngx.status .. ":" .. v[3], "403:expired", "form token that does not verify: a fresh form")
eq(capture.uri, nil, "corvus-control is not asked for an unverified form")
T.set_time(now + 601)
v = post(5, { secret = "1234" }, nil)
eq(v[3], "expired", "form older than 10 minutes: a fresh form")
T.set_time(now)

post(
  5,
  { secret = { "1234", "x" }, r = "/app", username = "ignored" },
  { result = "ok", event = "login_succeeded", user_id = 0, version = 4, hours = 2 }
)
eq(out.exit .. ":" .. out.redirect .. ":" .. ngx.var.corvus_rule, "303:/app:login:succeeded", "right PIN: back to the page")
eq(
  capture.uri
    .. ":"
    .. capture.req.secret
    .. ":"
    .. capture.req.username
    .. ":"
    .. capture.req.client
    .. ":"
    .. capture.req.host_id,
  "/__corvus/signin-check:1234::203.0.113.7:5",
  "what corvus-control is asked (no user name on a PIN host)"
)
local sess = out.headers["Set-Cookie"]:match("^__corvus_login=([^;]+); Path=/; Max%-Age=7200; HttpOnly; SameSite=Lax; Secure$")
eq(sess ~= nil, true, "session cookie for the answered lifetime")
request({ uri = "/app", cookies = { __corvus_login = sess } })
rules.rewrite(5)
eq(out.exit, nil, "the new session is valid")
request({ uri = "/__corvus/login", cookies = { __corvus_login = sess, __corvus_lt = form_nonce } })
rules.login_page(5)
eq(view()[2], "signedin", "GET with a valid session: signed-in view")
eq(out.headers["Referrer-Policy"], "same-origin", "login page: same-origin, so its own form POSTs carry the real Origin")

-- Origin: a sign-in sent from another site, even a sibling subdomain SameSite does not
-- separate, is refused before the form is checked; the scheme may differ (TLS ended in front).
-- Sec-Fetch-Site decides when a browser sends it.
local OK = { result = "ok", user_id = 0, version = 4 }
local function refused(h, what)
  post(5, { secret = "1234" }, OK, { headers = h })
  eq(ngx.status .. ":" .. tostring(capture.uri) .. ":" .. tostring(out.headers["Set-Cookie"]), "403:nil:nil", what)
end
local function allowed(h, what)
  post(5, { secret = "1234" }, OK, { headers = h })
  eq(out.exit .. ":" .. tostring(capture.uri), "303:/__corvus/signin-check", what)
end
for _, o in ipairs({
  "https://evil.example",
  "https://sub.app.example",
  "null",
  "https://app.example.evil",
  "https://app.example@evil.example",
}) do
  refused({ origin = o }, "sign-in from " .. o .. " refused")
end
refused(
  { sec_fetch_site = "same-site", origin = "https://sub.app.example" },
  "sibling subdomain (Sec-Fetch-Site: same-site) refused"
)
refused({ sec_fetch_site = "cross-site" }, "Sec-Fetch-Site: cross-site refused")
refused({ sec_fetch_site = "same-site", origin = "https://app.example" }, "Sec-Fetch-Site decides over a matching Origin")
allowed({ sec_fetch_site = "same-origin", origin = "null" }, "own page in a browser that still sends Origin: null")
allowed({ sec_fetch_site = "none" }, "typed or bookmarked (Sec-Fetch-Site: none)")
allowed({ origin = "http://APP.example" }, "same host behind a TLS-ending tunnel (http Origin, any case)")
allowed({ origin = "https://app.example:8443" }, "same host on another port (cookies ignore ports)")
allowed({ origin = "http://app.example." }, "trailing-dot host name ($host drops the dot)")

v = post(5, { secret = "0000" }, { result = "fail", event = "login_failed" })
eq(ngx.status .. ":" .. v[3] .. ":" .. ngx.var.corvus_rule, "401:fail:login:failed", "wrong PIN")
v = post(5, { secret = "0000" }, { result = "limited", event = "login_limited", retry_after = 0.2 })
eq(ngx.status .. ":" .. v[3] .. ":" .. v[10] .. ":" .. out.headers["Retry-After"], "429:limited:1:1", "too many attempts")
v = post(5, { secret = "0000" }, { result = "unavailable" })
eq(ngx.status .. ":" .. v[2] .. ":" .. v[3], "503:unavailable:unavailable", "sign-in switched off")
errors = 0
v = post(5, { secret = "1234" }, nil, { status = 502 })
eq(ngx.status .. ":" .. v[3] .. ":" .. errors, "503:unavailable:1", "corvus-control not answering: nobody new signs in")
v = post(5, { secret = "1234" }, { result = "ok", user_id = 7, version = 2 })
eq(ngx.status .. ":" .. v[3], "503:unavailable", "a user sign-in answered for a PIN host is refused")
post(5, { secret = "1234" }, { result = "ok", user_id = 0 })
eq(ngx.status, 503, "an answer without a version is refused")
post(5, { secret = "1234" }, { result = "ok", user_id = 0, version = 4, hours = 99999 }, { scheme = "http" })
eq(
  out.headers["Set-Cookie"]:match("Max%-Age=(%d+)") .. ":" .. tostring(out.headers["Set-Cookie"]:find("Secure", 1, true)),
  "86400:nil",
  "out-of-range lifetime falls back to the host's; no Secure on http"
)

-- users host: two-step verification
v = post(
  6,
  { username = "alice", secret = "pw", r = "/app", csrf = login.make_form(6, "app.example", form_nonce, now) },
  { result = "totp", event = "login_totp", step = "step-1" }
)
eq(
  ngx.status .. ":" .. v[1] .. ":" .. v[2] .. ":" .. v[7] .. ":" .. capture.req.username,
  "200:users:totp:step-1:alice",
  "password accepted: code step"
)
v = post(6, {
  username = "alice",
  step = "step-1",
  code = "12 34 56",
  secret = "ignored",
  csrf = login.make_form(6, "app.example", form_nonce, now),
}, { result = "totp", event = "login_failed", step = "step-1" })
eq(
  ngx.status .. ":" .. v[3] .. ":" .. capture.req.code .. ":" .. capture.req.secret,
  "401:code:123456:",
  "wrong code: asked again (spaces removed, password not resent)"
)
v = post(
  6,
  { username = "alice", secret = "pw", csrf = login.make_form(6, "app.example", form_nonce, now) },
  { result = "enroll", event = "login_enroll", step = "step-2", qr_png = "data:image/png;base64,AAAA", key = "JBSWY3DP" }
)
eq(
  v[2] .. ":" .. v[8] .. ":" .. v[9] .. ":" .. ngx.var.corvus_rule,
  "enroll:data:image/png;base64,AAAA:JBSWY3DP:login:enroll",
  "first sign-in: enrolment with QR code and key"
)
v = post(
  6,
  { username = "alice", secret = "pw", csrf = login.make_form(6, "app.example", form_nonce, now) },
  { result = "enroll", step = "bad step!", qr_png = "javascript:alert(1)" }
)
eq(ngx.status .. ":" .. v[3], "401:fail", "an answer with an unusable step is treated as a failure")
post(
  6,
  { username = string.rep("u", 200), secret = "pw", csrf = login.make_form(6, "app.example", form_nonce, now) },
  { result = "ok", event = "login_succeeded", user_id = 7, version = 2 }
)
eq(out.exit .. ":" .. capture.req.username, "303:", "over-long form fields are dropped")

-- ---------------------------------------------------------------- logout

request({ uri = "/__corvus/logout" })
rules.logout(5)
eq(out.exit, 405, "logout: POST only")
request({ uri = "/__corvus/logout", method = "POST", post = { csrf = csrf }, cookies = { __corvus_lt = form_nonce } })
rules.logout(5)
eq(out.exit .. ":" .. out.redirect, "303:/__corvus/login", "logout from the login page (form token)")
eq(out.headers["Set-Cookie"], "__corvus_login=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure", "session cookie cleared")
request({ uri = "/__corvus/logout", method = "POST", headers = { origin = "https://app.example" } })
rules.logout(5)
eq(out.exit, 303, "logout from a page of the same site (Origin)")
request({ uri = "/__corvus/logout", method = "POST", post = "x", headers = { origin = "https://evil.example" } })
rules.logout(5)
eq(ngx.status .. ":" .. tostring(out.headers["Set-Cookie"]), "403:nil", "logout from another site refused")
request({
  uri = "/__corvus/logout",
  method = "POST",
  post = { csrf = csrf },
  cookies = { __corvus_lt = form_nonce },
  headers = { origin = "https://sub.app.example", sec_fetch_site = "same-site" },
})
rules.logout(5)
eq(
  ngx.status .. ":" .. tostring(out.headers["Set-Cookie"]),
  "403:nil",
  "logout with a valid form but from a sibling subdomain refused"
)
request({
  uri = "/__corvus/logout",
  method = "POST",
  post = { csrf = csrf },
  cookies = { __corvus_lt = form_nonce },
  headers = { origin = "https://app.example", sec_fetch_site = "same-origin" },
})
rules.logout(5)
eq(out.exit, 303, "sign-out from the login page in a browser")
request({ uri = "/__corvus/logout", method = "POST", scheme = "http", headers = { origin = "https://app.example" } })
rules.logout(5)
eq(out.exit, 303, "sign-out button on an app page behind a TLS-ending tunnel")
request({ uri = "/__corvus/logout", method = "POST", headers = { origin = "null", sec_fetch_site = "same-origin" } })
rules.logout(5)
eq(out.exit, 303, "sign-out button on an app page with no-referrer (Origin null, same-origin)")
request({ uri = "/__corvus/logout", method = "POST" })
rules.logout(5)
eq(ngx.status, 403, "sign-out with neither a form token nor a browser origin refused")

-- ---------------------------------------------------------------- upstream error page

request({ uri = "/" })
rules.upstream_error(502)
eq(ngx.status .. ":" .. out.body, "502:<p>error 502 app.example</p>", "error page for upstream failures")

-- ---------------------------------------------------------------- bad behaviour

local function respond(status, o)
  o = o or {}
  o.status = tostring(status)
  o.uri = o.uri or "/missing"
  o.ip = o.ip or "192.0.2.200"
  request(o)
  for k, x in pairs(o.ctx or {}) do
    ngx.ctx[k] = x
  end
  rules.log(1, o.room)
end
recorded = 0
respond(404)
eq(recorded, 1, "every request is handed to the access log")
eq(bb:get("192.0.2.200|1"), nil, "no settings pushed: nothing counted")

JSON.BANS = {
  ips = {},
  removed = {},
  bb = { enabled = true, codes = { 404, "403", "x" }, threshold = 3, window = 60, duration = 900, exempt = { "c6336400/24" } },
}
request({ method = "PUT", body = "BANS", headers = { x_corvus_status_key = STATUS_KEY } })
rules.set_bans()
T.set_time(now + 2) -- each worker looks for new settings at most once a second
respond(200)
eq(bb:get("192.0.2.200|1"), nil, "other status codes are not counted")
respond(404, { ip = "198.51.100.9" })
eq(bb:get("198.51.100.9|1"), nil, "exempt networks are not counted")
respond(404, { uri = "/__corvus/wr/shop/status" })
respond(404, { uri = "/.well-known/acme-challenge/x" })
respond(404, { ctx = { corvus_no_bb = true } })
respond(404, { vars = { corvus_skip = "1" } })
respond(404, { vars = { corvus_ban = "1" } })
respond(404, { room = true, ctx = { corvus_wr = "queue" } })
eq(ngx.var.corvus_wr, "queue", "the access queue decision is copied for the log")
eq(bb:get("192.0.2.200|1"), nil, "gateway endpoints, challenges, allowed, banned and queued requests are not counted")
-- #168: the queue's per-IP limit on new entries hits everyone behind a shared address
for _, held in ipairs({ "cookie-check", "full", "ip-limit" }) do
  respond(404, { room = true, ctx = { corvus_wr = held } })
  eq(bb:get("192.0.2.200|1"), nil, "access queue answer '" .. held .. "' is not bad behaviour")
end

respond(404)
respond(403, { room = true, ctx = { corvus_wr = "pass" } })
eq(
  bb:get("192.0.2.200|1") .. ":" .. bb:get("192.0.2.200|1|404") .. ":" .. bb:get("192.0.2.200|1|403"),
  "2:1:1",
  "counted per client and status"
)
eq(bans:get("192.0.2.200"), nil, "below the threshold: no ban")
warned = 0
respond(404)
eq(bans:get("192.0.2.200"), "bb", "threshold reached: banned at once")
eq(warned, 1, "ban logged")
local rec = JSON[bb_q:get("p:192.0.2.200")]
eq(
  rec.ip .. ":" .. rec.host .. ":" .. rec.counts["404"] .. ":" .. rec.counts["403"] .. ":" .. rec.window,
  "192.0.2.200:app.example:2:1:60",
  "pending record for corvus-control"
)
eq(bb:get("192.0.2.200|1"), nil, "counters reset after the ban")
respond(404)
eq(bb:get("192.0.2.200|1"), nil, "a banned client is not counted again")
for i = 1, 3 do
  respond(404, { ip = "2001:db8:5:6::" .. i, bin = "\32\1\13\184\0\5\0\6" .. string.rep("\0", 7) .. string.char(i) })
end
eq(bans:get("2001:0db8:0005:0006"), "bb", "IPv6 clients are counted and banned by their /64")

-- #902: hosts and path prefixes left out of the count (bad_behaviour_exclude), matched
-- against the host the request names ($host), not the proxy host's first domain
JSON.BANS = {
  ips = {},
  removed = {},
  bb = {
    enabled = true,
    codes = { 401, 404 },
    threshold = 3,
    window = 60,
    duration = 900,
    exclude = {
      "app.example/api/",
      "app.example/auth",
      "Whole.Example",
      "both.example/x/",
      "both.example",
      "*.wild.example/v1/",
      7,
      "",
    },
  },
}
request({ method = "PUT", body = "BANS", headers = { x_corvus_status_key = STATUS_KEY } })
rules.set_bans()
T.set_time(now + 3)
for _ = 1, 5 do
  respond(401, { ip = "192.0.2.210", uri = "/api/states" })
  respond(401, { ip = "192.0.2.210", uri = "/authorize" })
  respond(404, { ip = "192.0.2.210", uri = "/anything", host = "whole.example" })
  respond(404, { ip = "192.0.2.210", uri = "/anything", host = "WHOLE.example" })
  respond(404, { ip = "192.0.2.210", uri = "/y", host = "both.example" })
  respond(404, { ip = "192.0.2.210", uri = "/v1/x", host = "a.wild.example" })
  respond(404, { ip = "192.0.2.210", uri = "/v1/x", host = "b.a.wild.example" })
end
eq(bb:get("192.0.2.210|1"), nil, "excluded hosts and path prefixes are not counted, host in any case")
eq(bans:get("192.0.2.210"), nil, "excluded responses do not ban")
respond(401, { ip = "192.0.2.210", uri = "/ap" })
respond(401, { ip = "192.0.2.210", uri = "/other/api/" })
eq(bb:get("192.0.2.210|1"), 2, "other paths on the host still count")
respond(404, { ip = "192.0.2.211", uri = "/v1/x", host = "wild.example" })
respond(404, { ip = "192.0.2.211", uri = "/v2/", host = "a.wild.example" })
eq(bb:get("192.0.2.211|1"), 2, "a wildcard covers subdomains only, with its paths")
-- another domain of the same proxy host ($corvus_host app.example) is not excluded
respond(404, { ip = "192.0.2.210", uri = "/api/", host = "alias.example" })
eq(bans:get("192.0.2.210"), "bb", "the same path on another domain of the host still counts")

-- settings switched off
JSON.BANS = { ips = {}, removed = {}, bb = { enabled = false } }
request({ method = "PUT", body = "BANS", headers = { x_corvus_status_key = STATUS_KEY } })
rules.set_bans()
T.set_time(now + 5)
respond(404, { ip = "192.0.2.201" })
eq(bb:get("192.0.2.201|1"), nil, "bad behaviour switched off: nothing counted")
ngx.shared.corvus_bb_q = nil
T.set_time(now + 7)
respond(404, { ip = "192.0.2.201" })
eq(recorded > 10, true, "without the shared dict requests are still logged")
ngx.shared.corvus_bb_q = bb_q

-- ---------------------------------------------------------------- per-client budgets

-- Challenge pages and body reading happen before nginx's rate limiting: each client has a
-- budget for them (corvus/limiter.lua), shared by all hosts.
local limiter = require("corvus.limiter")
local lim = dict()
ngx.shared.corvus_lim = lim
local CH, BD = limiter.CHALLENGE, limiter.BODY
limiter.CHALLENGE = { name = "ch", rate = 1, burst = 2 }
limiter.BODY = { name = "bd", rate = 1, burst = 10 }
T.set_time(now + 100)
for i = 1, 2 do
  request({ uri = "/", ip = "192.0.2.150" })
  rules.rewrite(3)
  eq(ngx.var.corvus_rule, "ua:challenge", "challenge page " .. i .. " within the budget")
end
request({ uri = "/", ip = "192.0.2.150" })
rules.rewrite(3)
eq(ngx.status .. ":" .. out.body, '429:{"error":"rate_limited","message":"Too many requests"}', "over the challenge budget: short 429")
eq(tostring(ngx.ctx.corvus_no_bb), "nil", "the 429 counts as bad behaviour")
request({ uri = "/", ip = "192.0.2.151" })
rules.rewrite(3)
eq(ngx.status .. ":" .. ngx.var.corvus_rule, "403:ua:challenge", "another client has its own budget")
T.set_time(now + 101)
request({ uri = "/", ip = "192.0.2.150" })
rules.rewrite(3)
eq(ngx.var.corvus_rule, "ua:challenge", "the budget refills")

request({ uri = "/upload", method = "POST", ip = "192.0.2.152", headers = { content_length = "8192" } })
rules.rewrite(7)
eq(out.exit, nil, "body within the budget is inspected")
request({ uri = "/upload", method = "POST", ip = "192.0.2.152", headers = { content_length = "8192" } })
rules.rewrite(7)
eq(ngx.status, 429, "over the body budget: refused before the body is read")
request({ uri = "/comment", method = "POST", ip = "192.0.2.152", headers = { content_length = "4096" } })
rules.rewrite(1)
eq(ngx.status .. ":" .. ngx.var.corvus_rule, "429:", "a rule's body condition does not read the body over the budget")
request({ uri = "/upload", method = "POST", ip = "192.0.2.152", headers = { content_length = "20000000" } })
rules.rewrite(7)
eq(out.exit, nil, "a body above the host's limit is not read: no cost")
request({ uri = "/upload", method = "POST", ip = "198.51.100.20", headers = { content_length = "8192" } })
rules.rewrite(7)
request({ uri = "/upload", method = "POST", ip = "198.51.100.20", headers = { content_length = "8192" } })
rules.rewrite(7)
eq(out.exit, nil, "exempt networks have no budget")
-- no announced length (HTTP/2 GET, chunked): one unit to start, then the size read
for i = 1, 30 do
  request({ uri = "/page", ip = "192.0.2.153", http_version = 2 })
  rules.rewrite(7)
  if out.exit ~= nil then
    eq(ngx.status, nil, "HTTP/2 request " .. i .. " without a body")
    break
  end
end
eq(out.exit, nil, "HTTP/2 requests without a body cost almost nothing")
T.set_time(now + 200)
BODY.len = 12000
request({ uri = "/upload", method = "POST", ip = "192.0.2.154", http_version = 2 })
rules.rewrite(7)
eq(out.exit, nil, "HTTP/2 body without Content-Length: read")
request({ uri = "/upload", method = "POST", ip = "192.0.2.154", http_version = 2 })
rules.rewrite(7)
eq(ngx.status, 429, "charged with the size read: the budget is spent")
BODY.len = nil
limiter.CHALLENGE, limiter.BODY = CH, BD

-- unsolved challenges count as bad behaviour: every fifth one as one response
JSON.BANS = { ips = {}, removed = {}, bb = { enabled = true, codes = { 403 }, threshold = 2, window = 60, duration = 900 } }
request({ method = "PUT", body = "BANS", headers = { x_corvus_status_key = STATUS_KEY } })
rules.set_bans()
T.set_time(now + 110)
local function challenged(ip)
  request({ uri = "/", ip = ip, status = "403" })
  rules.rewrite(3)
  ngx.var.status = tostring(ngx.status)
  rules.log(3)
  return out
end
for _ = 1, 4 do
  challenged("192.0.2.160")
end
eq(bb:get("192.0.2.160|3"), nil, "a few unsolved challenges are not counted")
local tok = challenged("192.0.2.160").body:match("^cookie|0|([^|]+)|")
eq(bb:get("192.0.2.160|3"), 1, "the fifth unsolved challenge counts once")
for _ = 1, 4 do
  challenged("192.0.2.160")
end
eq(bans:get("192.0.2.160"), nil, "not banned yet")
challenged("192.0.2.160")
eq(bans:get("192.0.2.160"), "bb", "a client leaving challenges unsolved is banned")
for _ = 1, 4 do
  challenged("192.0.2.161")
end
tok = out.body:match("^cookie|0|([^|]+)|")
request({ uri = challenge.VERIFY_PATH, method = "POST", ip = "192.0.2.161", post = { t = tok } })
rules.challenge_verify(3)
eq(out.exit, 303, "challenge solved")
challenged("192.0.2.161")
eq(bb:get("192.0.2.161|3"), nil, "solving a challenge resets the count")
-- JSON challenge answers (CORS preflights and fetches a browser sends without the pass
-- cookie) are not counted: the browser cannot solve them
for _ = 1, 12 do
  request({ uri = "/api", method = "OPTIONS", ip = "192.0.2.162", status = "403" })
  rules.rewrite(3)
  ngx.var.status = tostring(ngx.status)
  rules.log(3)
  request({ uri = "/api", fetch = "cors", ip = "192.0.2.162", status = "403" })
  rules.rewrite(3)
  ngx.var.status = tostring(ngx.status)
  rules.log(3)
end
eq(tostring(out.headers["Content-Type"]) .. ":" .. tostring(bb:get("192.0.2.162|3")) .. ":" .. tostring(bans:get("192.0.2.162")), "application/json:nil:nil", "JSON challenge answers do not count as bad behaviour")

-- ---------------------------------------------------------------- skip rules

local function host10(o)
  o.ip = o.ip or "192.0.2.170"
  request(o)
  rules.rewrite(10)
  return out
end
host10({ uri = "/" })
eq(ngx.status .. ":" .. ngx.var.corvus_rule .. ":" .. ngx.var.corvus_ban, "403:ua:challenge:c", "skip host: other paths are challenged")
host10({ uri = "/api/orders" })
eq(tostring(out.exit) .. ":" .. ngx.var.corvus_rule .. ":" .. ngx.var.corvus_ban, "nil:9:skip:", "skip challenge: no under-attack challenge, not marked")
host10({ uri = "/pow" })
eq(tostring(out.exit) .. ":" .. ngx.var.corvus_rule, "nil:9:skip", "skip challenge also covers later challenge rules")
host10({ uri = "/api/search", exploit = "sqli" })
eq(tostring(out.exit) .. ":" .. tostring(ngx.var.corvus_xskip), "nil:1", "skipped attack-pattern category: passes, not logged as a detection")
host10({ uri = "/api/search", exploit = "xss" })
eq(ngx.status .. ":" .. tostring(ngx.var.corvus_xskip), "403:nil", "other categories are still blocked")
host10({ uri = "/open/x", exploit = "traversal", ip = "203.0.113.7", cookies = { __corvus_ch = ua_pass } })
eq(tostring(out.exit) .. ":" .. tostring(ngx.var.corvus_xskip), "nil:1", "skip of all attack patterns")
host10({ uri = "/api/x", headers = { user_agent = "BadBot" } })
eq(out.exit, 444, "block rules after a skip rule still apply")
BODY.sig, BODY.inspected = "react2shell", false
host10({ uri = "/api/action", method = "POST" })
eq(tostring(out.exit) .. ":" .. tostring(BODY.inspected) .. ":" .. tostring(BODY.skip and BODY.skip.react2shell), "nil:true:true", "skipped body signature: inspected without it")
BODY.sig = "log4shell"
host10({ uri = "/api/action", method = "POST" })
eq(ngx.status .. ":" .. ngx.var.corvus_body, "403:log4shell:block", "other body signatures still block")
BODY.inspected = false
host10({ uri = "/upload", method = "POST", ip = "203.0.113.7", cookies = { __corvus_ch = ua_pass } })
eq(tostring(out.exit) .. ":" .. ngx.var.corvus_rule .. ":" .. tostring(BODY.inspected), "nil:10:skip:false", "skip body: no inspection")
host10({ uri = "/upload", method = "POST" })
eq(ngx.status .. ":" .. ngx.var.corvus_ban, "403:c", "skip body alone does not skip the under-attack challenge")
BODY.sig, BODY.skip = nil, nil

-- challenges for requests that are not page loads: JSON instead of the page
host10({ uri = "/", fetch = "cors", ip = "192.0.2.171" })
eq(ngx.status .. ":" .. out.body, '403:{"error":"challenge_required","message":"Open this page in a browser to continue"}', "fetch request: JSON challenge answer")
eq(out.headers["Content-Type"] .. ":" .. out.headers["X-Corvus-Challenge"], "application/json:cookie", "JSON answer headers")
host10({ uri = "/", fetch = false, ip = "192.0.2.171" })
eq(out.headers["Content-Type"], "application/json", "no Sec-Fetch-Mode, no Accept: JSON")
host10({ uri = "/", fetch = false, ip = "192.0.2.171", headers = { accept = "text/html,*/*" } })
eq(out.headers["Content-Type"], "text/html; charset=utf-8", "older browser page load: the page")
host10({ uri = "/", method = "OPTIONS", ip = "192.0.2.171" })
eq(out.headers["Content-Type"], "application/json", "CORS preflight: JSON")

-- parent-domain pass cookie: solved on one host, accepted by the others with the setting
request({ uri = "/", host = "a.example.test", ip = "192.0.2.180" })
rules.rewrite(11)
local d_tok = out.body:match("^cookie|0|([^|]+)|")
request({ uri = challenge.VERIFY_PATH, method = "POST", host = "a.example.test", ip = "192.0.2.180", post = { t = d_tok } })
rules.challenge_verify(11)
eq(out.exit, 303, "parent-domain host: challenge solved")
local d_cookie = out.headers["Set-Cookie"]
eq(d_cookie:match("^__corvus_chd=") ~= nil and d_cookie:find("; Domain=example.test; ", 1, true) ~= nil, true, "pass set for the parent domain")
local d_pass = d_cookie:match("^__corvus_chd=([^;]+)")
request({ uri = "/", host = "b.example.test", ip = "192.0.2.180", cookies = { __corvus_chd = d_pass } })
rules.rewrite(12)
eq(tostring(out.exit) .. ":" .. tostring(ngx.var.corvus_ban), "nil:nil", "another host with the setting accepts the pass")
request({ uri = "/shop", host = "b.example.test", ip = "192.0.2.180", cookies = { __corvus_chd = d_pass } })
rules.rewrite(12)
eq(out.exit, nil, "the parent-domain pass satisfies a cookie challenge rule too")
request({ uri = "/", host = "c.example.test", ip = "192.0.2.180", cookies = { __corvus_chd = d_pass } })
rules.rewrite(13)
eq(ngx.var.corvus_rule, "ua:challenge", "a host without the setting ignores the parent-domain cookie")
request({ uri = "/", host = "b.example.test", ip = "192.0.2.181", cookies = { __corvus_chd = d_pass } })
rules.rewrite(12)
eq(ngx.var.corvus_rule, "ua:challenge", "the parent-domain pass stays bound to the client")
request({ uri = "/", host = "a.example.test", ip = "192.0.2.180", cookies = { __corvus_ch = d_pass } })
rules.rewrite(13)
eq(ngx.var.corvus_rule, "ua:challenge", "a parent-domain pass is not a host pass")
-- challenge rules of a host with the setting still set the host cookie
request({ uri = "/shop", host = "b.example.test", ip = "192.0.2.182" })
rules.rewrite(12)
eq(ngx.var.corvus_rule, "5:challenge", "rule challenge on a parent-domain host")
request({ uri = challenge.VERIFY_PATH, method = "POST", host = "b.example.test", ip = "192.0.2.182", post = { t = out.body:match("^cookie|0|([^|]+)|") } })
rules.challenge_verify(12)
eq(out.headers["Set-Cookie"]:match("^__corvus_ch=") ~= nil and not out.headers["Set-Cookie"]:find("Domain=", 1, true), true, "rule passes stay host cookies")

for _, p in ipairs(files) do
  os.remove(p)
end
T.done("rules_request_test")
