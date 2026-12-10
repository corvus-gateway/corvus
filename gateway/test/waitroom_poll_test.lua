-- Suggested poll interval (corvus/waitroom.lua): a waiting visitor is told when to
-- check again. The value must stay between every cap in the comment above
-- poll_interval, or a visitor following the suggestion can lose their place.
-- Run with plain LuaJIT from the repository root (CI lua job):
--   luajit gateway/test/waitroom_poll_test.lua
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
package.loaded["resty.redis"] = {}
package.loaded["cjson.safe"] = {}
local eq = T.eq
local wr = require("corvus.waitroom")

local p = wr._poll_interval
local function room(o)
  local r = { poll_min = 3, poll_max = 30, grant_ttl = 30, queue_ttl = 300 }
  for k, v in pairs(o or {}) do
    r[k] = v
  end
  return r
end

-- Defaults: cap = min(30, floor(30/2)=15, floor(300/3)=100) = 15.
eq(p(room(), 0), 3, "poll_min near the front")
eq(p(room(), 1), 3, "existing Retry-After of 3 at rank 1")
eq(p(room(), 499), 3, "still poll_min before 500 places")
eq(p(room(), 500), 4, "one second per 500 places")
eq(p(room(), 1000), 5, "two steps")
eq(p(room(), 5000), 13, "ten steps")
eq(p(room(), 6500), 15, "defaults: capped at half of grant_ttl (15)")
eq(p(room(), 100000), 15, "defaults far back: capped at half of grant_ttl")

-- Each cap on its own, so changing one default cannot hide behind another.
eq(p(room({ poll_max = 7 }), 100000), 7, "poll_max cap")
eq(p(room({ grant_ttl = 20 }), 100000), 10, "half of grant_ttl")
eq(p(room({ queue_ttl = 60, grant_ttl = 100, poll_max = 100 }), 100000), 20, "a third of queue_ttl when the others are higher")
eq(p(room({ queue_ttl = 30, poll_max = 100, grant_ttl = 100 }), 100000), 10, "queue_ttl cap when the others are higher")

-- Rounding and the floor of one second.
eq(p(room({ poll_min = 0, poll_max = 100, grant_ttl = 100, queue_ttl = 100 }), 0), 1, "never below one second")
eq(p(room({ poll_min = 1, grant_ttl = 5 }), 100000), 2, "odd grant_ttl halves down")
eq(p(room({ grant_ttl = 1 }), 100000), 1, "never below one second when half of grant_ttl is 0")
eq(p(room(), nil), 3, "missing rank behaves as zero")

T.done("waitroom_poll_test")
