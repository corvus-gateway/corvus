-- Unit tests for the access-queue state machine (gateway/redis/waitroom.lua), run
-- against a small in-memory stand-in for the Redis/Valkey commands it uses.
-- Run with plain LuaJIT from the repository root (CI lua job):
--   luajit gateway/test/waitroom_script_test.lua
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
local eq = T.eq

local chunk = assert(loadfile("gateway/redis/waitroom.lua"))

local F = require("fakevalkey")
local db, zset, at = F.db, F.zset, F.at

local KEYS = { "active", "queue", "seen", "seq", "rate", "granted" }
local CAP, ACTIVE_TTL, GRANT_TTL, QUEUE_TTL = 1, 120000, 30000, 120000

local function run(op, sid)
  local r = F.eval(chunk, KEYS, { op, sid, CAP, ACTIVE_TTL, GRANT_TTL, QUEUE_TTL, 0, 200, 0 })
  return { code = r[1], rank = r[2], ticket = r[3], waiting = r[4], active = r[5], new = r[6] }
end

local ACTIVE, WAITING, NOT_FOUND = 1, 2, 0

-- ---------------------------------------------------------------- basics
at(0)
eq(run("enter", "a").code, ACTIVE, "first visitor gets in")
eq(run("enter", "b").code, WAITING, "second visitor waits (capacity 1)")
eq(run("enter", "c").rank, 2, "third visitor is second in line")
eq(run("poll", "b").rank, 1, "poll keeps the place")

-- ---------------------------------------------------------------- claimed turn
at(5)
run("release", "a")                       -- frees the slot, b is promoted
eq(zset("granted").b ~= nil, true, "promoted visitor has a pending turn")
at(10)
eq(run("poll", "b").code, ACTIVE, "promoted visitor claims within turn validity")
eq(zset("granted").b, nil, "claimed turn is no longer pending")
eq(zset("seen").b, nil, "claimed visitor is no longer tracked as waiting")

-- ---------------------------------------------------------------- lapsed turn
at(12)
run("release", "b")                       -- c is promoted (turn until t=42)
at(13)
eq(run("enter", "d").code, WAITING, "d queues while c's turn is pending")
at(44)                                    -- c's turn lapsed; c last checked in at t=0
eq(run("enter", "e").code, WAITING, "e queues (the free slot went to d, next in line)")
local back = run("poll", "c")
eq(back.code, WAITING, "lapsed visitor is not let in over the visitor who got the slot")
eq(back.rank, 1, "lapsed visitor is back at the front, not at the back")
eq(run("poll", "e").rank, 2, "e stays behind the lapsed visitor")
eq(run("poll", "d").code, ACTIVE, "d claims its turn")

-- ---------------------------------------------------------------- next slot goes to the lapsed visitor
at(50)
run("release", "d")
eq(run("poll", "c").code, ACTIVE, "the next free slot goes to the lapsed visitor")
eq(run("poll", "e").rank, 1, "e is next")

-- ---------------------------------------------------------------- abandoned turn
at(60)
run("release", "c")                       -- e promoted, never comes back
at(60 + 200)
run("stats", "")
eq(zset("granted").e, nil, "an abandoned pending turn is cleaned up")
eq(run("poll", "e").code, NOT_FOUND, "an abandoned visitor is not restored")

-- ---------------------------------------------------------------- abandonment counts from the lapse
for k in pairs(db) do db[k] = nil end
at(1000)
run("enter", "p")                         -- p inside
eq(run("enter", "q").code, WAITING, "q waits")
eq(run("enter", "r").code, WAITING, "r waits behind q")
at(1100)                                  -- q last checked in at t=1000 (within queue_ttl)
run("poll", "r")                          -- r keeps polling
run("release", "p")                       -- q promoted at t=1100, turn lapses at t=1130
at(1131)
eq(run("poll", "r").code, ACTIVE, "the lapsed slot goes to r")
at(1200)                                  -- 200 s after q's last poll, 70 s after the lapse
local qb = run("poll", "q")
eq(qb.code .. ":" .. qb.rank, WAITING .. ":1", "q is restored at the front (window counts from the lapse)")

-- ---------------------------------------------------------------- store lost its state
for k in pairs(db) do db[k] = nil end
at(2000)
eq(run("enter", "w").code, ACTIVE, "w inside")
eq(run("enter", "x").code, WAITING, "x waits")
for k in pairs(db) do db[k] = nil end    -- Valkey restarted: everything is gone
eq(run("enter", "x").code, ACTIVE, "after the restart x comes back first and gets the slot")
eq(run("heartbeat", "w").code, ACTIVE, "w (valid admission token) is let back in, not queued")
eq(zset("active").w ~= nil, true, "w holds a slot again")

-- ---------------------------------------------------------------- new places in line
-- Only the call that puts a visitor into the line reports it as new, so statistics count
-- each place in line once, not every reload or retried request of a waiting visitor.
for k in pairs(db) do db[k] = nil end
at(3000)
eq(run("enter", "n1").new, 0, "admitted directly: not a place in line")
eq(run("enter", "n2").new, 1, "joins the line: new")
eq(run("enter", "n2").new, 0, "reload while waiting: not new")
eq(run("poll", "n2").new, 0, "status check: not new")
eq(run("poll", "n3").new, 0, "unknown visitor polling: not new")
eq(run("enter", "n3").new, 1, "next visitor joins: new")

T.done("waitroom_script_test")
