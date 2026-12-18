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
req({ http_content_length = "1" })
eq(limiter.body_cost(1048576), 1, "a small body costs one unit")
req({ http_content_length = "524288" })
eq(limiter.body_cost(1048576), 512, "announced length")
req({ http_content_length = "2000000" })
eq(limiter.body_cost(1048576), 0, "bodies above the limit are not read: no cost")
req({ http_content_length = "0" })
eq(limiter.body_cost(1048576), 0, "empty body")
req({})
eq(limiter.body_cost(1048576), 0, "HTTP/1 without a body")
req({ http_transfer_encoding = "chunked" })
eq(limiter.body_cost(1048576), 1024, "chunked: the limit")
req({}, 2)
eq(limiter.body_cost(1048576), 1024, "HTTP/2 without Content-Length: the limit")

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
