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
-- first); corvus/rules.lua decides how a condition treats several values. Request bodies
-- are also read the way PHP selects and splits them (media_type, boundary, multipart),
-- which is more lenient than RFC 7578.
--
-- The normalised path is the decoded path ($uri) as servers that treat ";" as a
-- parameter separator (Tomcat, Jetty, Spring) or "\" as a separator (Windows, IIS)
-- see it: ";params" removed from every segment, "\" read as "/", repeated slashes
-- merged and "." / ".." segments resolved again. "/public/..;/admin/" becomes "/admin/".

local find, sub, gsub, lower, gmatch, char = string.find, string.sub, string.gsub, string.lower, string.gmatch, string.char
local tonumber, concat, next, pairs, ipairs = tonumber, table.concat, next, pairs, ipairs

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

-- merge: the values of map b that map a does not have yet appended to a (either may be
-- nil or EMPTY); used to combine two readings of the same body.
function _M.merge(a, b)
  if not b or next(b) == nil then return a end
  if not a or next(a) == nil then return b end
  for k, l in pairs(b) do
    local t = a[k]
    if not t then
      a[k] = l
    else
      local seen = {}
      for _, x in ipairs(t) do
        seen[x] = true
      end
      for _, v in ipairs(l) do
        if not seen[v] then
          seen[v] = true
          t[#t + 1] = v
        end
      end
    end
  end
  return a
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

-- media_type: the request body type as PHP selects its body parser: the Content-Type in
-- lower case, up to the first ";", "," or space. "application/x-www-form-urlencoded,x"
-- is still a form for PHP.
function _M.media_type(ctype)
  if not ctype then return "" end
  local e = find(ctype, "[;, ]")
  if e then ctype = sub(ctype, 1, e - 1) end
  return lower(ctype)
end

-- boundary: the multipart boundary as PHP finds it: after the first "boundary" in the
-- Content-Type (any case when there is no lower-case one) and the next "=", quoted, or up
-- to "," or ";". nil when PHP finds none.
function _M.boundary(ctype)
  if not ctype then return nil end
  local b = find(ctype, "boundary", 1, true) or find(lower(ctype), "boundary", 1, true)
  if not b then return nil end
  local e = find(ctype, "=", b + 8, true)
  if not e then return nil end
  local v = sub(ctype, e + 1)
  if sub(v, 1, 1) == '"' then
    local q = find(v, '"', 2, true)
    if not q then return nil end
    v = sub(v, 2, q - 1)
  else
    local x = find(v, "[,;]")
    if x then v = sub(v, 1, x - 1) end
  end
  if v == "" then return nil end
  return v
end

-- getword: PHP's php_ap_getword: s up to the first stop character outside quotes ('"' or
-- "'", where a backslash escapes the quote), and the position after it.
local function getword(s, pos, stop)
  local i, n = pos, #s
  while i <= n do
    local c = sub(s, i, i)
    if c == stop then return sub(s, pos, i - 1), i + 1 end
    if c == '"' or c == "'" then
      i = i + 1
      while i <= n and sub(s, i, i) ~= c do
        if sub(s, i, i) == "\\" and sub(s, i + 1, i + 1) == c then i = i + 1 end
        i = i + 1
      end
    end
    i = i + 1
  end
  return sub(s, pos), n + 1
end

-- getword_conf: PHP's php_ap_getword_conf: a parameter value, quoted ('"' or "'") or up
-- to white space; a backslash escapes the quote and itself.
local function getword_conf(s)
  s = gsub(s, "^%s+", "")
  local q = sub(s, 1, 1)
  local body, stop
  if q == '"' or q == "'" then
    body, stop = sub(s, 2), q
  else
    body = s
  end
  local out, i, n = {}, 1, #body
  while i <= n do
    local c = sub(body, i, i)
    if stop and c == stop then break end
    if not stop and find(c, "%s") then break end
    local d = sub(body, i + 1, i + 1)
    if c == "\\" and (d == "\\" or (stop and d == stop)) then
      c = d
      i = i + 1
    end
    out[#out + 1] = c
    i = i + 1
  end
  return concat(out)
end

-- short_key: a header or parameter name, trimmed and in lower case; nil when it is too
-- long to be one of the names looked for (keeps the trimming linear).
local function short_key(k)
  if #k > 64 then return nil end
  return lower((gsub(k, "^%s*(.-)%s*$", "%1")))
end

-- disposition: the field name and whether the part is a file, from the header section of
-- a multipart part, read as PHP's rfc1867 parser does: a line that starts with white
-- space or has no ":" continues the previous header; the first Content-Disposition
-- counts; of repeated name parameters the last counts; any filename parameter makes the
-- part a file.
local function disposition(head)
  local cd, cur
  for line in gmatch(head .. "\n", "([^\n]*)\n") do
    line = gsub(line, "\r$", "")
    local colon = not find(line, "^%s") and find(line, ":", 1, true)
    if colon then
      if cur and not cd then cd = concat(cur) end
      cur = nil
      if short_key(sub(line, 1, colon - 1)) == "content-disposition" then cur = { (gsub(sub(line, colon + 1), "^%s+", "")) } end
    elseif cur then
      cur[#cur + 1] = line
    end
  end
  if cur and not cd then cd = concat(cur) end
  if not cd then return nil end
  local name, file
  local pos, n = 1, #cd
  while pos <= n do
    local pair
    pair, pos = getword(cd, pos, ";")
    local _, ws = find(cd, "^%s*", pos)
    pos = ws + 1
    if find(pair, "=", 1, true) then
      local key, kp = getword(pair, 1, "=")
      key = short_key(key)
      if key == "name" then
        name = getword_conf(sub(pair, kp))
      elseif key == "filename" then
        file = true
      end
    end
  end
  return name, file
end

-- multipart: adds the fields of a multipart/form-data body to map m (created when nil) as
-- PHP reads them (corvus/body.lua parses the body per RFC 7578 as well; PHP is more
-- lenient): every line that starts with "--" .. boundary is a delimiter, whatever follows
-- it on the line (the close delimiter included: PHP reads parts after it too); a part's
-- headers end at the first empty line and its value at the line break before the next
-- delimiter. File parts are not arguments. Returns m.
function _M.multipart(s, boundary, m)
  if not s or not boundary then return m end
  local delim = "--" .. boundary
  local pos
  if sub(s, 1, #delim) == delim then
    pos = 1
  else
    pos = find(s, "\n" .. delim, 1, true)
    if not pos then return m end
    pos = pos + 1
  end
  while pos do
    -- pos: start of a delimiter line; the part starts on the next line
    local nl = find(s, "\n", pos, true)
    if not nl then break end
    local start = nl + 1
    local nxt = find(s, "\n" .. delim, nl, true)
    local part = sub(s, start, nxt and nxt - 1 or #s)
    -- the header section ends at the first empty line (a part may start with it)
    local hs, he = find("\n" .. part, "\n\r?\n")
    if hs then
      local head, value = sub(part, 1, hs - 1), sub(part, he)
      if sub(value, -1) == "\r" then value = sub(value, 1, -2) end
      local name, file = disposition(head)
      if name and not file then m = _M.add(m, name, value) end
    end
    pos = nxt and nxt + 1
  end
  return m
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

-- raw_path_hides: whether a raw request path (the path of $request_uri, without the
-- query) hides separators or dot segments behind percent-encoding or backslashes, so a
-- backend that decodes "%2F" or "\\" itself reads another path than nginx's normalised
-- one ("/api%2F..%2Fadmin"). Dot segments carrying a ";" path parameter count too: nginx
-- keeps "..;" as a name, while Java servers strip the parameter and treat it as "..".
-- Other ";" parameters (";jsessionid=") do not. Used where a path prefix lets a request
-- skip a check (login page excluded paths, exploit exemptions, security exceptions).
function _M.raw_path_hides(path)
  local l = lower(path)
  return find(l, "%2f", 1, true) ~= nil
    or find(l, "%5c", 1, true) ~= nil
    or find(l, "%2e", 1, true) ~= nil
    or find(path, "\\", 1, true) ~= nil
    or find(path, "/../", 1, true) ~= nil
    or find(path, "/./", 1, true) ~= nil
    or find(l, "/%.%.?;") ~= nil
    or find(l, "/%.%.?%%3b") ~= nil
end

return _M
