-- Corvus (Corvus) — virtual waiting room state machine.
-- Executed atomically inside Redis (EVALSHA), so slot accounting and queue order
-- are race-free across any number of gateway workers/nodes.
--
-- KEYS (all share the {room} hash tag → same cluster slot):
--   1 active  ZSET  member=sid  score=expires_at_ms   (admitted or granted sessions)
--   2 queue   ZSET  member=sid  score=ticket          (waiting line, lowest first)
--   3 seen    ZSET  member=sid  score=last_poll_ms    (abandonment detection)
--   4 seq     STRING ticket counter
--   5 rate    HASH  s=epoch_sec n=admitted_in_sec     (admission rate limit)
--   6 granted ZSET  member=sid  score=ticket          (promoted, turn not yet claimed)
--   7 meta    HASH  e=state_created_ms                (optional; see heartbeat)
--                   t=ms s=ticket k=salt              (line start; see join_score)
--   8 ipnew   STRING new entries of one client in the current minute (optional)
-- ARGV: op, sid, capacity, active_ttl_ms, grant_ttl_ms, queue_ttl_ms, admit_rate_per_sec(0=off),
--       promote_max, max_queue(0=off), token_iat_s, max_new_per_client(0=off), shuffle_window_ms
-- Returns: {code, rank, ticket, queue_len, active_count, new}
--   new: 1 when this call put the visitor into the line (a new ticket), else 0
--   code: 0=NOT_FOUND 1=ACTIVE 2=WAITING 3=RELEASED 4=FULL (queue at max_queue)
--         5=LIMITED (too many new entries from this client in the last minute)
-- Time comes from Redis TIME so all gateways share one clock. Only commands in the
-- gateway's Redis ACL (control/internal/live/acl.go) may be used here.

local K_ACTIVE, K_QUEUE, K_SEEN, K_SEQ, K_RATE, K_GRANTED = KEYS[1], KEYS[2], KEYS[3], KEYS[4], KEYS[5], KEYS[6]
local K_META, K_IPNEW = KEYS[7], KEYS[8]
local op, sid = ARGV[1], ARGV[2]
local cap = tonumber(ARGV[3])
local active_ttl = tonumber(ARGV[4])
local grant_ttl = tonumber(ARGV[5])
local queue_ttl = tonumber(ARGV[6])
local rate = tonumber(ARGV[7])
local promote_max = tonumber(ARGV[8])
local max_queue = tonumber(ARGV[9] or "0")
local token_iat = tonumber(ARGV[10] or "")
local max_new = tonumber(ARGV[11] or "0") or 0
local shuffle_ms = tonumber(ARGV[12] or "0") or 0

local NOT_FOUND, ACTIVE, WAITING, RELEASED, FULL, LIMITED = 0, 1, 2, 3, 4, 5

local t = redis.call("TIME")
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)

-- When this room's state was created. A store that lost its state (restart without
-- persistence, keys removed) starts a new epoch, so a session that the store no
-- longer knows can be told apart from one that was released or expired: only an
-- admission issued before the epoch can have been forgotten by the store.
local epoch
if K_META then
  epoch = tonumber(redis.call("HMGET", K_META, "e")[1])
  if not epoch then
    epoch = now
    redis.call("HSET", K_META, "e", now)
  end
end

-- Expired sessions free their slot (TTL/heartbeat based release; browser close is never trusted).
redis.call("ZREMRANGEBYSCORE", K_ACTIVE, "-inf", now)

-- Prune a bounded number of abandoned waiters anywhere in the line (not only at
-- the head), so stale entries cannot accumulate.
local stale = redis.call("ZRANGE", K_SEEN, "-inf", now - queue_ttl, "BYSCORE", "LIMIT", 0, 50)
for i = 1, #stale do
  redis.call("ZREM", K_QUEUE, stale[i])
  redis.call("ZREM", K_SEEN, stale[i])
  redis.call("ZREM", K_GRANTED, stale[i])
end

local rate_sec = math.floor(now / 1000)
local rate_used = 0
if rate > 0 then
  local r = redis.call("HMGET", K_RATE, "s", "n")
  if tonumber(r[1]) == rate_sec then rate_used = tonumber(r[2]) or 0 end
end
local admitted_now = 0

-- How many more sessions may be admitted right now (capacity and rate limit).
local function budget()
  local free = cap - redis.call("ZCARD", K_ACTIVE)
  if rate > 0 then
    local left = rate - rate_used - admitted_now
    if left < free then free = left end
  end
  return free
end

local function admit(member, ttl)
  redis.call("ZADD", K_ACTIVE, now + ttl, member)
  admitted_now = admitted_now + 1
end

-- Move the head of the FIFO queue into free slots. Waiters that stopped polling
-- (seen older than queue_ttl) are dropped instead of being granted a slot.
-- A promoted waiter gets a short grant_ttl; it is extended to active_ttl when claimed.
-- Until then it stays in `granted` (with its ticket) and `seen`, so a turn that lapses
-- before the visitor checks in again is not lost: see restore_lapsed().
local function promote()
  local scanned = 0
  while scanned < promote_max and budget() > 0 do
    local head = redis.call("ZPOPMIN", K_QUEUE)
    if #head == 0 then break end
    scanned = scanned + 1
    local m, ticket = head[1], head[2]
    local seen = tonumber(redis.call("ZSCORE", K_SEEN, m))
    if seen and (now - seen) <= queue_ttl then
      admit(m, grant_ttl)
      redis.call("ZADD", K_GRANTED, ticket, m)
      -- the abandonment time for a lapsed turn counts from when the turn lapses
      redis.call("ZADD", K_SEEN, now + grant_ttl, m)
    else
      redis.call("ZREM", K_SEEN, m)
    end
  end
end

-- The visitor claims its slot (or is inside anyway): forget the pending turn.
local function claimed(member)
  redis.call("ZREM", K_GRANTED, member)
  redis.call("ZREM", K_SEEN, member)
end

-- A promoted visitor whose turn lapsed (slot expired before it checked in) and who is
-- back within queue_ttl goes back into the line with its original ticket, i.e. ahead
-- of everyone who came later, instead of rejoining at the back.
local function restore_lapsed(member)
  local ticket = redis.call("ZSCORE", K_GRANTED, member)
  if not ticket or redis.call("ZSCORE", K_ACTIVE, member) then return end
  redis.call("ZREM", K_GRANTED, member)
  local seen = tonumber(redis.call("ZSCORE", K_SEEN, member))
  if seen and (now - seen) <= queue_ttl then
    redis.call("ZADD", K_QUEUE, ticket, member)
    redis.call("ZADD", K_SEEN, now, member)
  else
    redis.call("ZREM", K_SEEN, member)
  end
end

local function finish(code, member, new)
  if rate > 0 and admitted_now > 0 then
    redis.call("HSET", K_RATE, "s", rate_sec, "n", rate_used + admitted_now)
    redis.call("PEXPIRE", K_RATE, 5000)
  end
  local rank, ticket = 0, 0
  if code == WAITING then
    rank = redis.call("ZRANK", K_QUEUE, member) + 1
    ticket = math.floor(tonumber(redis.call("ZSCORE", K_QUEUE, member)))
  end
  -- A room nobody uses any more (removed while the store was unreachable) does not
  -- keep its keys forever.
  local idle = math.max(86400000, 2 * (active_ttl + grant_ttl + queue_ttl))
  for _, k in ipairs({ K_ACTIVE, K_QUEUE, K_SEEN, K_SEQ, K_GRANTED, K_META }) do
    redis.call("PEXPIRE", k, idle)
  end
  return { code, rank, ticket, redis.call("ZCARD", K_QUEUE), redis.call("ZCARD", K_ACTIVE), new and 1 or 0 }
end

if op == "stats" then
  promote()
  return finish(NOT_FOUND, sid)
end

if op == "release" then
  redis.call("ZREM", K_ACTIVE, sid)
  redis.call("ZREM", K_QUEUE, sid)
  redis.call("ZREM", K_SEEN, sid)
  redis.call("ZREM", K_GRANTED, sid)
  promote()
  return finish(RELEASED, sid)
end

if op == "heartbeat" then
  -- Hot path for admitted users: extend only, no queue work.
  if redis.call("ZSCORE", K_ACTIVE, sid) then
    redis.call("ZADD", K_ACTIVE, "XX", now + active_ttl, sid)
    return finish(ACTIVE, sid)
  end
  -- The gateway only sends a heartbeat for a valid, signed admission token that has not
  -- expired. A missing entry means the session was released (/leave), expired, or the
  -- store lost its state. Only the last is restored, and only into a free slot:
  -- the token must predate this room's state (epoch), so a released session cannot
  -- come back on its old token, and restored sessions never exceed the capacity.
  -- A restore does not use the admission rate (the visitor was already inside).
  if epoch and token_iat and token_iat * 1000 < epoch and cap - redis.call("ZCARD", K_ACTIVE) > 0 then
    redis.call("ZADD", K_ACTIVE, now + active_ttl, sid)
    claimed(sid)
    return finish(ACTIVE, sid)
  end
  return finish(NOT_FOUND, sid)
end

if op ~= "enter" and op ~= "poll" then return redis.error_reply("Corvus unknown op") end

restore_lapsed(sid)
promote()

-- Already admitted/granted (also covers multiple tabs sharing one session): claim and extend.
if redis.call("ZSCORE", K_ACTIVE, sid) then
  redis.call("ZADD", K_ACTIVE, "XX", now + active_ttl, sid)
  claimed(sid)
  return finish(ACTIVE, sid)
end

-- Already waiting (refresh / reconnect): keep the original ticket and rank.
if redis.call("ZSCORE", K_QUEUE, sid) then
  redis.call("ZADD", K_SEEN, now, sid)
  return finish(WAITING, sid)
end

if op == "poll" then return finish(NOT_FOUND, sid) end

-- New arrival. Count it against its client's new entries for this minute, across all
-- gateways (the gateway passes the counter key of the client's address).
if K_IPNEW and max_new > 0 then
  local n = redis.call("INCR", K_IPNEW)
  if n == 1 then redis.call("PEXPIRE", K_IPNEW, 60000) end
  if n > max_new then return finish(LIMITED, sid) end
end

local qlen = redis.call("ZCARD", K_QUEUE)

-- Admit directly only when nobody is waiting (no queue jumping).
if qlen == 0 and budget() > 0 then
  admit(sid, active_ttl)
  return finish(ACTIVE, sid)
end

if max_queue > 0 and qlen >= max_queue then return finish(FULL, sid) end

local seq = redis.call("INCR", K_SEQ)

-- Place in line. Visitors who arrive within shuffle_ms of the moment the line forms
-- (for example a sale opening at a set time) are put in a random order among
-- themselves, so a script firing at exactly that moment gains nothing over people
-- who arrive a second later. Their scores lie in [s, s+1), before every later ticket.
-- The order comes from a hash of the sid and a salt fixed when the line formed (the
-- microseconds of Redis TIME), which a visitor cannot predict or choose.
local score = seq
if K_META and shuffle_ms > 0 then
  if qlen == 0 then redis.call("HSET", K_META, "t", now, "s", seq, "k", t[1] .. "." .. t[2] .. "." .. sid) end
  local w = redis.call("HMGET", K_META, "t", "s", "k")
  local wt, ws = tonumber(w[1]), tonumber(w[2])
  if wt and ws and w[3] and now - wt <= shuffle_ms then
    local frac = tonumber(string.sub(redis.sha1hex(w[3] .. "|" .. sid), 1, 8), 16)
    score = string.format("%d.%010d", ws, frac)
  end
end
redis.call("ZADD", K_QUEUE, score, sid)
redis.call("ZADD", K_SEEN, now, sid)
return finish(WAITING, sid, true)
