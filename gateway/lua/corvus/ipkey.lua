-- Corvus — client keys derived from the client address.
-- An IPv6 host can use any address of its /64 (privacy addresses), so per-client limits
-- and automatic bans key IPv6 clients by their /64 and IPv4 clients by their address.

local byte, sub, find, match, format = string.byte, string.sub, string.find, string.match, string.format

local _M = {}

local ZERO10 = string.rep("\0", 10)

-- IPv4 address of an IPv4-mapped IPv6 address in binary form (16 bytes, ::ffff:a.b.c.d),
-- as 4 bytes; nil for any other address.
local function mapped_v4(bin)
  if #bin == 16 and byte(bin, 11) == 255 and byte(bin, 12) == 255 and sub(bin, 1, 10) == ZERO10 then return sub(bin, 13, 16) end
  return nil
end

-- First n groups of an IPv6 address, each in full four-digit lower-case form and joined
-- by ":" ("2001:db8::1", 4 → "2001:0db8:0000:0000"). nil if ip is not a plain IPv6
-- address (embedded IPv4 forms such as ::ffff:192.0.2.1 and zone IDs such as %eth0
-- are not handled).
function _M.v6_prefix(ip, n)
  local head, tail = ip:match("^([%x:]*)::([%x:]*)$")
  local groups = {}
  local function add(part)
    if part == "" then return true end
    for g in (part .. ":"):gmatch("([^:]*):") do
      if not g:match("^%x%x?%x?%x?$") then return false end
      groups[#groups + 1] = ("0000" .. g):sub(-4):lower()
    end
    return true
  end
  if head then
    local before
    if not add(head) then return nil end
    before, groups = groups, {}
    if not add(tail) then return nil end
    local after = groups
    if #before + #after > 7 then return nil end
    groups = before
    for _ = 1, 8 - #before - #after do
      groups[#groups + 1] = "0000"
    end
    for _, g in ipairs(after) do
      groups[#groups + 1] = g
    end
  elseif not add(ip) or #groups ~= 8 then
    return nil
  end
  return table.concat(groups, ":", 1, n)
end

-- IPv4-mapped IPv6 addresses (::ffff:a.b.c.d) are IPv4 clients. A trusted proxy that
-- accepts IPv4 on an IPv6 socket reports them in that form (X-Forwarded-For, PROXY
-- protocol), and nginx keeps it. corvus-control stores and pushes bans, IP lists, exempt
-- networks and the country database in IPv4 form, so every lookup uses the IPv4 form too.

-- unmap returns the IPv4 address of an IPv4-mapped IPv6 address in text form
-- ("::ffff:192.0.2.1", "::ffff:c000:201", "0:0:0:0:0:ffff:192.0.2.1" → "192.0.2.1"),
-- any other address unchanged.
function _M.unmap(ip)
  if not ip or not find(ip, ":", 1, true) then return ip end
  -- every spelling of a mapped address starts with "::" or a zero first group: other
  -- IPv6 addresses (most clients) skip the parsing below
  local first = byte(ip, 1)
  if first ~= 58 and first ~= 48 then return ip end -- ":" or "0"
  local head, dotted = match(ip, "^(.*:)(%d+%.%d+%.%d+%.%d+)$")
  if head then
    if _M.v6_prefix(head .. "0:0", 6) == "0000:0000:0000:0000:0000:ffff" then
      local a, b, c, d = match(dotted, "^(%d+)%.(%d+)%.(%d+)%.(%d+)$")
      a, b, c, d = tonumber(a), tonumber(b), tonumber(c), tonumber(d)
      if a < 256 and b < 256 and c < 256 and d < 256 then return format("%d.%d.%d.%d", a, b, c, d) end
    end
    return ip
  end
  local full = _M.v6_prefix(ip, 8)
  if full and sub(full, 1, 29) == "0000:0000:0000:0000:0000:ffff" then
    local hi, lo = tonumber(sub(full, 31, 34), 16), tonumber(sub(full, 36, 39), 16)
    return format("%d.%d.%d.%d", math.floor(hi / 256), hi % 256, math.floor(lo / 256), lo % 256)
  end
  return ip
end

-- unmap_bin: the binary form of unmap (16-byte IPv4-mapped address → 4 bytes).
function _M.unmap_bin(bin) return bin and mapped_v4(bin) or bin end

-- remote returns the client address of the current request in text and binary form
-- ($remote_addr, $binary_remote_addr), IPv4-mapped addresses as IPv4. Use it wherever
-- the client address is matched against bans, networks, lists or countries.
function _M.remote()
  local bin = ngx.var.binary_remote_addr
  local v4 = bin and mapped_v4(bin)
  if v4 then
    local a, b, c, d = byte(v4, 1, 4)
    return a .. "." .. b .. "." .. c .. "." .. d, v4
  end
  return ngx.var.remote_addr, bin
end

-- Client key: the IPv4 address, or the IPv6 /64 ("2001:0db8:0001:0002"). IPv4-mapped
-- addresses are keyed by their IPv4 address. An address the parser cannot read is
-- returned unchanged, so that client is keyed by its full address (zone IDs like %eth0).
function _M.client(ip)
  ip = ip or ""
  if find(ip, ":", 1, true) then
    ip = _M.unmap(ip)
    if find(ip, ":", 1, true) then return _M.v6_prefix(ip, 4) or ip end
  end
  return ip
end

return _M
