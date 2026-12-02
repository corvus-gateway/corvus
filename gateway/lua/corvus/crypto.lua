-- Corvus token primitives shared by the access queue (corvus/waitroom.lua), the
-- security-rule challenge (corvus/challenge.lua) and the login page (corvus/login.lua):
-- HMAC-SHA256 on top of resty.sha256 (FFI to OpenSSL, bundled with OpenResty),
-- constant-time comparison, base64url, and the derived signing keys of the challenge
-- and the login page.

local rsha256 = require("resty.sha256")
local bit = require("bit")

local byte, char, format, rep = string.byte, string.char, string.format, string.rep

local _M = {}

function _M.sha256_bin(s)
  local h = rsha256:new()
  h:update(s)
  return h:final()
end
local sha256_bin = _M.sha256_bin

-- Lower-case hex of a binary string (table lookup: about 5x faster than gsub + format,
-- and it runs on every request for User-Agent-bound challenge passes).
local HEX = {}
for i = 0, 255 do
  HEX[i] = format("%02x", i)
end
local concat = table.concat

function _M.to_hex(s)
  local t = {}
  for i = 1, #s do
    t[i] = HEX[byte(s, i)]
  end
  return concat(t)
end

-- HMAC-SHA256 (RFC 2104); the padded key blocks are precomputed per key, so each MAC
-- costs two SHA-256 passes. kid: short public key id (first 8 hex digits of the hash
-- of the padded key) carried in tokens so a rotated-out key is still recognised.
function _M.hmac_key(secret)
  if #secret > 64 then secret = sha256_bin(secret) end
  secret = secret .. rep("\0", 64 - #secret)
  local ipad, opad = {}, {}
  for i = 1, 64 do
    local b = byte(secret, i)
    ipad[i] = char(bit.bxor(b, 0x36))
    opad[i] = char(bit.bxor(b, 0x5c))
  end
  return { ipad = table.concat(ipad), opad = table.concat(opad), kid = _M.to_hex(sha256_bin(secret)):sub(1, 8) }
end

function _M.hmac(key, msg) return sha256_bin(key.opad .. sha256_bin(key.ipad .. msg)) end

-- Constant-time string comparison (length is not secret: MACs have a fixed size).
function _M.const_eq(a, b)
  if type(a) ~= "string" or type(b) ~= "string" or #a ~= #b then return false end
  local r = 0
  for i = 1, #a do
    r = bit.bor(r, bit.bxor(byte(a, i), byte(b, i)))
  end
  return r == 0
end

function _M.b64url(s) return (ngx.encode_base64(s):gsub("[+/=]", { ["+"] = "-", ["/"] = "_", ["="] = "" })) end

-- Token MAC: base64url HMAC over the payload | the values the token is bound to.
function _M.mac(key, payload, bindv) return _M.b64url(_M.hmac(key, payload .. "|" .. bindv)) end

-- ------------------------------------------------------------------ derived keys

-- Shortest secret accepted as a signing secret.
local MIN_SECRET = 32

-- A separate key per label from the same secret: a token of one kind can never be
-- presented as another.
local function derive(secret, label) return _M.hmac_key(_M.hmac(_M.hmac_key(secret), label)) end

-- Signing keys derived from the current secret and, during rotation, the previous one.
-- Returns the key that signs new tokens and the kid → key table used to verify, or nil
-- when the current secret is missing or too short.
function _M.keyring(label, cur, prev)
  if type(cur) ~= "string" or #cur < MIN_SECRET then return nil end
  local current = derive(cur, label)
  local keys = { [current.kid] = current }
  if type(prev) == "string" and #prev >= MIN_SECRET then
    local k = derive(prev, label)
    keys[k.kid] = k
  end
  return current, keys
end

-- n random bytes as hex: from the strong generator, or the ordinary one when that has
-- none to give.
function _M.random_hex(n)
  local rrandom = require("resty.random")
  return _M.to_hex(rrandom.bytes(n, true) or rrandom.bytes(n))
end

-- A random secret for a module that runs without a configured one: its tokens then
-- end with the next restart.
function _M.temp_secret() return _M.random_hex(32) end

return _M
