-- Request normalisation for security-rule conditions (corvus/rules.lua): decoded and
-- PHP-style normalised query and form arguments, and a normalised path. Pure Lua (no
-- OpenResty APIs), so it is unit-tested with plain LuaJIT (gateway/test/args_test.lua).
--
-- Arguments are read the way PHP fills $_GET / $_POST, since that is where most virtual
-- patches apply:
--   * pairs are separated by "&" only; a pair without "=" has the empty value
--   * names and values are percent-decoded once ("+" is a space); invalid escapes stay
--   * names: leading spaces removed, "." and " " become "_", "a[x]" is argument "a" and
--     "a[x" (no closing bracket) is "a_x"; a NUL byte ends the name
--   * names are compared in lower case (rules never miss an upper-case variant)
-- Every occurrence of a name is kept (PHP keeps the last one, other frameworks the
-- first): a condition holds when any value satisfies it.
--
-- The normalised path is the decoded path ($uri) as servers that treat ";" as a
-- parameter separator (Tomcat, Jetty, Spring) or "\" as a separator (Windows, IIS)
-- see it: ";params" removed from every segment, "\" read as "/", repeated slashes
-- merged and "." / ".." segments resolved again. "/public/..;/admin/" becomes "/admin/".

local find, sub, gsub, lower, gmatch, char = string.find, string.sub, string.gsub, string.lower, string.gmatch, string.char
local tonumber, concat = tonumber, table.concat

local _M = {}

local EMPTY = setmetatable({}, { __newindex = function() error("read-only", 2) end })
_M.EMPTY = EMPTY

local function hexbyte(h) return char(tonumber(h, 16)) end

-- decode: one round of URL decoding as PHP's urldecode ("+" → space, %XX → byte;
-- a "%" not followed by two hex digits is kept).
function _M.decode(s)
  if find(s, "+", 1, true) then s = gsub(s, "+", " ") end
  if find(s, "%", 1, true) then s = gsub(s, "%%(%x%x)", hexbyte) end
  return s
end

-- name: the argument name PHP registers for a decoded name, in lower case ("" when PHP
-- ignores the argument).
function _M.name(n)
  local z = find(n, "\0", 1, true)
  if z then n = sub(n, 1, z - 1) end
  local s = find(n, "[^ ]")
  if not s then return "" end
  if s > 1 then n = sub(n, s) end
  local rest
  local b = find(n, "[", 1, true)
  if b then
    -- "a[...]": the array "a"; a "[" without a closing bracket becomes "_" and the
    -- rest of the name is kept as it is
    if not find(n, "]", b + 1, true) then rest = sub(n, b + 1) end
    n = sub(n, 1, b - 1)
  end
  if find(n, "[ .]") then n = gsub(n, "[ .]", "_") end
  if rest then n = n .. "_" .. rest end
  return lower(n)
end

-- add: appends value v of argument (decoded) name k to map m (created when nil).
function _M.add(m, k, v)
  k = _M.name(k)
  if k == "" then return m end
  m = m or {}
  local l = m[k]
  if not l then
    l = {}
    m[k] = l
  end
  l[#l + 1] = v
  return m
end

-- parse: map of normalised name → list of decoded values for a query string or an
-- application/x-www-form-urlencoded body (EMPTY when there is none). max limits the
-- number of pairs read; the second result is true when the limit was reached.
function _M.parse(s, max)
  if not s or s == "" then return EMPTY, false end
  local m, n = nil, 0
  for pair in gmatch(s, "[^&]+") do
    n = n + 1
    if max and n > max then return m or EMPTY, true end
    local e = find(pair, "=", 1, true)
    local k, v
    if e then
      k, v = sub(pair, 1, e - 1), sub(pair, e + 1)
    else
      k, v = pair, ""
    end
    m = _M.add(m, _M.decode(k), _M.decode(v))
  end
  return m or EMPTY, false
end

-- decoded_query: the whole query string decoded once (names are not rewritten).
function _M.decoded_query(s)
  if not s then return "" end
  return _M.decode(s)
end

-- path: the normalised form of a decoded path (see the top of this file).
function _M.path(p)
  if not p or p == "" then return p end
  -- nginx already resolved dot segments and merged slashes: most paths are unchanged
  if not find(p, "[;\\]") and not find(p, "//", 1, true) and not find(p, "/%.") then return p end
  if find(p, "\\", 1, true) then p = gsub(p, "\\", "/") end
  if find(p, ";", 1, true) then p = gsub(p, ";[^/]*", "") end
  local out, n = {}, 0
  for seg in gmatch(p, "[^/]+") do
    if seg == ".." then
      if n > 0 then
        out[n] = nil
        n = n - 1
      end
    elseif seg ~= "." then
      n = n + 1
      out[n] = seg
    end
  end
  if n == 0 then return "/" end
  local r = "/" .. concat(out, "/", 1, n)
  -- a trailing "/" (or a final "." / ".." segment) names a directory
  if sub(p, -1) == "/" or find(p, "/%.%.?$") then r = r .. "/" end
  return r
end

return _M
