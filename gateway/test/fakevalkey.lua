-- Test helper (not a test itself): a small in-memory stand-in for the Redis/Valkey
-- commands gateway/redis/waitroom.lua uses, and a runner for that script. Shared by
-- waitroom_script_test.lua (the script on its own) and waitroom_access_test.lua (the
-- gateway module driving the script through a stand-in for resty.redis).
local M = {}

local db, clock_ms = {}, 0

local function zset(k)
  db[k] = db[k] or { z = {} }
  return db[k].z
end

local function sorted(k)
  local out = {}
  for m, s in pairs(zset(k)) do
    out[#out + 1] = { m, s }
  end
  table.sort(out, function(a, b)
    if a[2] ~= b[2] then return a[2] < b[2] end
    return a[1] < b[1]
  end)
  return out
end

local function num(v)
  if v == "-inf" then return -math.huge end
  if v == "+inf" then return math.huge end
  return tonumber(v)
end

local cmd = {}
function cmd.TIME() return { tostring(math.floor(clock_ms / 1000)), tostring((clock_ms % 1000) * 1000) } end
function cmd.ZADD(k, ...)
  local a = { ... }
  local xx = a[1] == "XX"
  if xx then table.remove(a, 1) end
  local z = zset(k)
  for i = 1, #a, 2 do
    local s, m = tonumber(a[i]), a[i + 1]
    if not xx or z[m] then z[m] = s end
  end
  return 1
end
function cmd.ZREM(k, m)
  local z = zset(k)
  local had = z[m] ~= nil
  z[m] = nil
  return had and 1 or 0
end
function cmd.ZSCORE(k, m)
  local s = zset(k)[m]
  if s == nil then return false end
  return tostring(s)
end
function cmd.ZCARD(k)
  local n = 0
  for _ in pairs(zset(k)) do
    n = n + 1
  end
  return n
end
function cmd.ZRANK(k, m)
  for i, e in ipairs(sorted(k)) do
    if e[1] == m then return i - 1 end
  end
  return false
end
function cmd.ZPOPMIN(k)
  local s = sorted(k)
  if #s == 0 then return {} end
  zset(k)[s[1][1]] = nil
  return { s[1][1], tostring(s[1][2]) }
end
function cmd.ZREMRANGEBYSCORE(k, lo, hi)
  for _, e in ipairs(sorted(k)) do
    if e[2] >= num(lo) and e[2] <= num(hi) then zset(k)[e[1]] = nil end
  end
  return 0
end
-- only the form the script uses: ZRANGE key min max BYSCORE LIMIT offset count
function cmd.ZRANGE(k, lo, hi, by, _, off, cnt)
  assert(by == "BYSCORE", "ZRANGE stub supports BYSCORE only")
  local out = {}
  for _, e in ipairs(sorted(k)) do
    if e[2] >= num(lo) and e[2] <= num(hi) then out[#out + 1] = e[1] end
  end
  local res = {}
  for i = (off or 0) + 1, math.min(#out, (off or 0) + (cnt or #out)) do
    res[#res + 1] = out[i]
  end
  return res
end
function cmd.INCR(k)
  db[k] = db[k] or { v = 0 }
  db[k].v = db[k].v + 1
  return db[k].v
end
function cmd.HMGET(k, ...)
  local h, out = (db[k] or {}).h or {}, {}
  for i, f in ipairs({ ... }) do
    out[i] = h[f] or false
  end
  return out
end
function cmd.HSET(k, ...)
  db[k] = db[k] or { h = {} }
  local a = { ... }
  for i = 1, #a, 2 do
    db[k].h[a[i]] = tostring(a[i + 1])
  end
  return 1
end
function cmd.PEXPIRE() return 1 end

-- Stand-in for redis.sha1hex: not SHA-1, but a deterministic 40-digit hex digest that
-- changes with every byte of the input, which is all the script relies on.
local function sha1hex(str)
  local out = {}
  for round = 1, 5 do
    local h = 2166136261 + round
    for i = 1, #str do
      h = (bit.bxor(h, str:byte(i)) * 16777619) % 4294967296
    end
    out[round] = ("%08x"):format(h)
  end
  return table.concat(out)
end

local fake = {
  call = function(name, ...) return assert(cmd[name:upper()], name)(...) end,
  error_reply = function(e) return { err = e } end,
  sha1hex = sha1hex,
}

M.db = db
M.zset = zset
function M.at(sec) clock_ms = sec * 1000 end
function M.wipe()
  for k in pairs(db) do
    db[k] = nil
  end
end

-- Runs a loaded script chunk like EVAL: KEYS and ARGV as globals, redis.call available.
function M.eval(chunk, keys, argv)
  local env = setmetatable({ KEYS = keys, ARGV = argv, redis = fake }, { __index = _G })
  return setfenv(chunk, env)()
end

return M
