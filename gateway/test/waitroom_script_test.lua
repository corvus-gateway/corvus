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

local CAP, ACTIVE_TTL, GRANT_TTL, QUEUE_TTL = 1, 120000, 30000, 120000

-- o: iat (admission token issue time, s), ip (client counter key), max_new (new entries
-- per client per minute), shuffle (ms), cap
local function run(op, sid, o)
  o = o or {}
  local keys = { "active", "queue", "seen", "seq", "rate", "granted", "meta" }
  if o.ip then keys[8] = "ipnew:" .. o.ip end
  local r = F.eval(chunk, keys, {
    op,
    sid,
    tostring(o.cap or CAP),
    tostring(ACTIVE_TTL),
    tostring(GRANT_TTL),
    tostring(QUEUE_TTL),
    "0",
    "200",
    "0",
    o.iat and tostring(o.iat) or "",
    tostring(o.max_new or 0),
    tostring(o.shuffle or 0),
  })
  return { code = r[1], rank = r[2], ticket = r[3], waiting = r[4], active = r[5], new = r[6] }
end

local ACTIVE, WAITING, NOT_FOUND, LIMITED = 1, 2, 0, 5

local function wipe()
  for k in pairs(db) do
    db[k] = nil
  end
end

-- ---------------------------------------------------------------- basics
at(0)
eq(run("enter", "a").code, ACTIVE, "first visitor gets in")
eq(run("enter", "b").code, WAITING, "second visitor waits (capacity 1)")
eq(run("enter", "c").rank, 2, "third visitor is second in line")
eq(run("poll", "b").rank, 1, "poll keeps the place")

-- ---------------------------------------------------------------- claimed turn
at(5)
run("release", "a") -- frees the slot, b is promoted
eq(zset("granted").b ~= nil, true, "promoted visitor has a pending turn")
at(10)
eq(run("poll", "b").code, ACTIVE, "promoted visitor claims within turn validity")
eq(zset("granted").b, nil, "claimed turn is no longer pending")
eq(zset("seen").b, nil, "claimed visitor is no longer tracked as waiting")

-- ---------------------------------------------------------------- lapsed turn
at(12)
run("release", "b") -- c is promoted (turn until t=42)
at(13)
eq(run("enter", "d").code, WAITING, "d queues while c's turn is pending")
at(44) -- c's turn lapsed; c last checked in at t=0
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
run("release", "c") -- e promoted, never comes back
at(60 + 200)
run("stats", "")
eq(zset("granted").e, nil, "an abandoned pending turn is cleaned up")
eq(run("poll", "e").code, NOT_FOUND, "an abandoned visitor is not restored")

-- ---------------------------------------------------------------- abandonment counts from the lapse
for k in pairs(db) do
  db[k] = nil
end
at(1000)
run("enter", "p") -- p inside
eq(run("enter", "q").code, WAITING, "q waits")
eq(run("enter", "r").code, WAITING, "r waits behind q")
at(1100) -- q last checked in at t=1000 (within queue_ttl)
run("poll", "r") -- r keeps polling
run("release", "p") -- q promoted at t=1100, turn lapses at t=1130
at(1131)
eq(run("poll", "r").code, ACTIVE, "the lapsed slot goes to r")
at(1200) -- 200 s after q's last poll, 70 s after the lapse
local qb = run("poll", "q")
eq(qb.code .. ":" .. qb.rank, WAITING .. ":1", "q is restored at the front (window counts from the lapse)")

-- ---------------------------------------------------------------- store lost its state
wipe()
at(2000)
eq(run("enter", "w").code, ACTIVE, "w inside (admission token issued at t=2000)")
eq(run("enter", "x").code, WAITING, "x waits")
wipe() -- Valkey restarted: everything is gone
at(2001)
eq(run("enter", "x").code, ACTIVE, "after the restart x comes back first and gets the slot")
eq(run("heartbeat", "w", { iat = 2000 }).code, NOT_FOUND, "w is not let back in over the capacity")
eq(zset("active").w, nil, "w holds no slot")
run("release", "x")
eq(run("heartbeat", "w", { iat = 2000 }).code, ACTIVE, "with a free slot, w (token older than the store) is let back in")
eq(zset("active").w ~= nil, true, "w holds a slot again")
eq(run("heartbeat", "v").code, NOT_FOUND, "a heartbeat without the token's issue time restores nothing")

-- ---------------------------------------------------------------- released sessions stay released
-- A session that left (or expired) must not come back on its still-valid admission
-- token: that would take a slot without the capacity check and past everyone waiting.
wipe()
at(2500)
run("stats", "") -- the room's state exists from t=2500
at(2510)
eq(run("enter", "r1").code, ACTIVE, "r1 inside (token issued at t=2510)")
run("release", "r1")
eq(run("enter", "r2").code, ACTIVE, "r2 gets the freed slot")
eq(run("enter", "r3").code, WAITING, "r3 waits")
local hb = run("heartbeat", "r1", { iat = 2510 })
eq(hb.code, NOT_FOUND, "a released session is not let back in on its old token")
eq(hb.active, 1, "active stays at capacity")
eq(zset("active").r1, nil, "r1 holds no slot")
-- many admitted-then-released sessions replaying their tokens never exceed the capacity
wipe()
at(2600)
run("stats", "")
at(2601)
for i = 1, 20 do
  local sid = "m" .. i
  run("enter", sid)
  run("release", sid)
end
for i = 1, 20 do
  run("heartbeat", "m" .. i, { iat = 2601 })
end
eq(run("stats", "").active, 0, "no replayed session holds a slot")

-- ---------------------------------------------------------------- new entries per client, across gateways
wipe()
at(2700)
eq(run("enter", "i1", { ip = "198.51.100.1", max_new = 2 }).code, ACTIVE, "first new entry of the client")
eq(run("enter", "i2", { ip = "198.51.100.1", max_new = 2 }).code, WAITING, "second new entry")
eq(run("enter", "i3", { ip = "198.51.100.1", max_new = 2 }).code, LIMITED, "third new entry in the minute: limited")
eq(zset("queue").i3, nil, "a limited entry is not in the line")
eq(run("enter", "i2", { ip = "198.51.100.1", max_new = 2 }).code, WAITING, "a client already in line is not counted again")
eq(run("enter", "j1", { ip = "198.51.100.2", max_new = 2 }).code, WAITING, "another client is not affected")
eq(run("enter", "i4", { ip = "198.51.100.1", max_new = 0 }).code, WAITING, "0 turns the limit off")

-- ---------------------------------------------------------------- random order when the line forms
-- Visitors who arrive within the shuffle window after the line forms are put in a
-- random order among themselves, all ahead of anyone who comes later.
wipe()
at(2800)
eq(run("enter", "s0", { shuffle = 10000 }).code, ACTIVE, "s0 inside")
local arrived = {}
for i = 1, 12 do
  at(2800 + i * 0.5)
  local r = run("enter", "s" .. i, { shuffle = 10000 })
  eq(r.code, WAITING, "s" .. i .. " waits")
  eq(r.ticket % 1, 0, "the ticket reported is a whole number")
  arrived[#arrived + 1] = "s" .. i
end
local in_order = true
for i, sid in ipairs(arrived) do
  if run("poll", sid).rank ~= i then in_order = false end
end
eq(in_order, false, "early arrivals are not served in arrival order")
at(2800 + 20)
local late = run("enter", "late", { shuffle = 10000 })
eq(late.rank, 13, "a visitor after the window is behind all early arrivals")
at(2800 + 21)
eq(run("enter", "later", { shuffle = 10000 }).rank, 14, "after the window the line is first come, first served")
local ranks = {}
for _, sid in ipairs(arrived) do
  ranks[run("poll", sid).rank] = true
end
local all = true
for i = 1, 12 do
  all = all and ranks[i] == true
end
eq(all, true, "the early arrivals hold places 1-12")
-- without a shuffle window the line is plain arrival order
wipe()
at(2900)
run("enter", "f0")
for i = 1, 5 do
  at(2900 + i * 0.5)
  run("enter", "f" .. i)
end
local fifo = true
for i = 1, 5 do
  if run("poll", "f" .. i).rank ~= i then fifo = false end
end
eq(fifo, true, "shuffle window 0: arrival order")

-- ---------------------------------------------------------------- new places in line
-- Only the call that puts a visitor into the line reports it as new, so statistics count
-- each place in line once, not every reload or retried request of a waiting visitor.
wipe()
at(3000)
eq(run("enter", "n1").new, 0, "admitted directly: not a place in line")
eq(run("enter", "n2").new, 1, "joins the line: new")
eq(run("enter", "n2").new, 0, "reload while waiting: not new")
eq(run("poll", "n2").new, 0, "status check: not new")
eq(run("poll", "n3").new, 0, "unknown visitor polling: not new")
eq(run("enter", "n3").new, 1, "next visitor joins: new")

T.done("waitroom_script_test")
