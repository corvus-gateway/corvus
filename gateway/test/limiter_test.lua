-- Per-client budgets (corvus/limiter.lua): token buckets in a shared dict.
-- Run with plain LuaJIT from the repository root:
--   luajit gateway/test/limiter_test.lua
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
local eq = T.eq

local limiter = require("corvus.limiter")

local function dict()
  local d = { data = {}, ttl = {} }
  function d:get(k) return self.data[k] end
  function d:set(k, v, ttl)
    self.data[k], self.ttl[k] = v, ttl
    return true
  end
  return d
end

local d = dict()
local kind = { name = "t", rate = 2, burst = 4 }
local now = 1000
local n = 0
while limiter.take(d, kind, "192.0.2.1", 1, now) do
  n = n + 1
  if n > 100 then break end
end
eq(n, 4, "a full bucket allows the burst at once")
eq(limiter.take(d, kind, "192.0.2.2", 1, now), true, "another client has its own bucket")
eq(limiter.take(d, kind, "192.0.2.1", 1, now + 0.4), false, "less than one token refilled")
eq(limiter.take(d, kind, "192.0.2.1", 1, now + 0.5), true, "refilled at the rate")
eq(limiter.take(d, kind, "192.0.2.1", 1, now + 0.5), false, "and spent again")
eq(limiter.take(d, kind, "192.0.2.1", 4, now + 10), true, "a full bucket again after a pause")
eq(limiter.take(d, kind, "192.0.2.1", 5, now + 20), false, "a cost above the burst never fits")
eq(d.ttl["t|192.0.2.1"] <= 3, true, "entries expire once the bucket is full again")
eq(limiter.take(d, kind, "192.0.2.3", 0, now), true, "nothing to spend: allowed")
eq(limiter.take(nil, kind, "192.0.2.3", 9, now), true, "without the shared dict nothing is limited")

-- body cost in KiB
local function req(headers, version)
  ngx.var = headers
  ngx.req = { http_version = function() return version or 1.1 end }
end
local function check_cost(max, want_cost, want_has, msg)
  local cost, has = limiter.body_cost(max)
  eq(cost, want_cost, msg .. " (cost)")
  eq(has, want_has, msg .. " (has_body)")
end
req({ http_content_length = "1" })
check_cost(1048576, 1, true, "a small body costs one unit")
req({ http_content_length = "524288" })
check_cost(1048576, 512, true, "announced length")
req({ http_content_length = "2000000" })
check_cost(1048576, 0, true, "bodies above the limit are not read: no cost")
req({ http_content_length = "0" })
check_cost(1048576, 0, false, "empty body")
req({})
check_cost(1048576, 0, false, "HTTP/1 without a body")
req({ http_transfer_encoding = "chunked" })
check_cost(1048576, nil, true, "chunked: not known before reading")
req({}, 2)
check_cost(1048576, nil, true, "HTTP/2 without Content-Length (every GET): not known before reading")
req({ http_content_length = "2048" }, 2)
check_cost(1048576, 2, true, "HTTP/2 with Content-Length")

-- charge: a cost known afterwards, spent even beyond the bucket
local c = dict()
limiter.charge(c, kind, "192.0.2.9", 6, now)
eq(limiter.take(c, kind, "192.0.2.9", 1, now), false, "in debt after a large charge")
eq(limiter.take(c, kind, "192.0.2.9", 1, now + 1.5), true, "the debt is paid off at the rate")
eq(limiter.room(c, kind, "192.0.2.9", now + 2.5), true, "room for one more unit")
limiter.charge(c, kind, "192.0.2.9", 3, now + 2.5)
eq(limiter.room(c, kind, "192.0.2.9", now + 2.5), false, "no room left")
eq(limiter.room(c, kind, "192.0.2.10", now), true, "an unknown client has room")
eq(limiter.room(nil, kind, "192.0.2.9", now), true, "without the shared dict: room")
limiter.charge(c, kind, "192.0.2.9", 0, now + 1.5)
limiter.charge(nil, kind, "192.0.2.9", 5, now)

-- refusal
local out = {}
ngx.header = {}
ngx.HTTP_OK = 200
ngx.print = function(b) out.body = b end
ngx.exit = function(s) out.exit = s end
limiter.refuse()
eq(ngx.status .. ":" .. ngx.header["Retry-After"] .. ":" .. out.exit, "429:1:200", "429 with Retry-After")
eq(out.body, '{"error":"rate_limited","message":"Too many requests"}', "short JSON body")

T.done("limiter_test")
