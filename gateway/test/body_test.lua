-- Unit tests for corvus/body.lua (normalisation, multipart and charset handling, limits).
-- Run with plain LuaJIT from the repository root (CI lua job):
--   luajit gateway/test/body_test.lua
-- cjson and ngx.re are OpenResty modules: a small JSON decoder stands in for cjson, and
-- signatures are matched as plain substrings.
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
local eq = T.eq

-- ---------------------------------------------------------------- stand-ins
local function json_decode(s, max_depth)
  local pos, depth = 1, 0
  local function ws() pos = s:find("[^ \t\r\n]", pos) or #s + 1 end
  local value
  local function str()
    local out = {}
    pos = pos + 1
    while true do
      local c = s:sub(pos, pos)
      if c == "" then error("unterminated string") end
      if c == '"' then
        pos = pos + 1
        break
      end
      if c == "\\" then
        local e = s:sub(pos + 1, pos + 1)
        if e == "u" then
          local n = tonumber(s:sub(pos + 2, pos + 5), 16)
          pos = pos + 6
          -- as cjson: a surrogate must be a high one followed by a low one
          if n >= 0xD800 and n <= 0xDFFF then
            local lo = s:sub(pos, pos + 1) == "\\u" and tonumber(s:sub(pos + 2, pos + 5), 16)
            if n >= 0xDC00 or not lo or lo < 0xDC00 or lo > 0xDFFF then error("invalid unicode escape code") end
            pos = pos + 6
          end
          out[#out + 1] = n < 128 and string.char(n) or "?"
        else
          out[#out + 1] = ({ n = "\n", r = "\r", t = "\t", b = "\b", f = "\f" })[e] or e
          pos = pos + 2
        end
      else
        out[#out + 1] = c
        pos = pos + 1
      end
    end
    return table.concat(out)
  end
  value = function()
    ws()
    local c = s:sub(pos, pos)
    if c == "{" or c == "[" then
      depth = depth + 1
      if depth > max_depth then error("Found too many nested data structures") end
      local t, close = {}, c == "{" and "}" or "]"
      pos = pos + 1
      ws()
      if s:sub(pos, pos) == close then
        pos = pos + 1
        depth = depth - 1
        return t
      end
      while true do
        ws()
        if c == "{" then
          local k = str()
          ws()
          if s:sub(pos, pos) ~= ":" then error("expected colon") end
          pos = pos + 1
          t[k] = value()
        else
          t[#t + 1] = value()
        end
        ws()
        local d = s:sub(pos, pos)
        pos = pos + 1
        if d == close then break end
        if d ~= "," then error("expected comma") end
      end
      depth = depth - 1
      return t
    elseif c == '"' then
      return str()
    elseif s:sub(pos, pos + 3) == "true" then
      pos = pos + 4
      return true
    elseif s:sub(pos, pos + 4) == "false" then
      pos = pos + 5
      return false
    elseif s:sub(pos, pos + 3) == "null" then
      pos = pos + 4
      return false
    end
    local a, b = s:find("^-?%d+%.?%d*[eE]?[-+]?%d*", pos)
    if not a then error("unexpected character") end
    pos = b + 1
    return tonumber(s:sub(a, b))
  end
  local v = value()
  ws()
  if pos <= #s then error("trailing data") end
  return v
end

package.loaded["cjson.safe"] = {
  new = function()
    local depth = 1000
    return {
      decode_max_depth = function(d) depth = d end,
      decode = function(s)
        local ok, v = pcall(json_decode, s, depth)
        if ok then return v end
        return nil, tostring(v)
      end,
    }
  end,
}

ngx.re = {
  find = function(s, p)
    if p == "LIMIT" and s ~= "" then return nil, nil, "pcre_exec() failed: -8" end
    if p == "BAD(" then return nil, nil, "pcre_compile() failed: missing )" end
    if p == "BOOM(" then error("boom") end
    return (s:find(p, 1, true))
  end,
}
ngx.unescape_uri = function(s)
  return (s:gsub("%%(%x%x)", function(h) return string.char(tonumber(h, 16)) end))
end
local REQ = { body = "", version = 1.1 }
ngx.req = {
  http_version = function() return REQ.version end,
  read_body = function() end,
  get_body_data = function() return REQ.body end,
  get_body_file = function() return nil end,
}

local body = require("corvus.body")
local norm, params = body._normalise, body._parse_params
body.set_signatures({ { id = "marker", pattern = "EVIL" } })

local function inspect(b, ct, skip)
  ngx.ctx = {}
  REQ.body = b
  ngx.var = { http_content_length = tostring(#b), content_length = tostring(#b), content_type = ct }
  return body.inspect(1048576, skip)
end

local function lines(text)
  local t = {}
  for l in (text .. "\n"):gmatch("(.-)\n") do
    t[l] = true
  end
  return t
end

-- ---------------------------------------------------------------- basics
eq(inspect('{"a":"EVIL"}', "application/json"), "marker", "json value")
eq(inspect('{"a":"fine"}', "application/json"), nil, "clean json")
eq(inspect("a=EV%49L", "application/x-www-form-urlencoded"), "marker", "form value decoded")
eq(inspect("", "multipart/form-data"), nil, "empty body with a multipart type is fine")

-- ---------------------------------------------------------------- item limit
local N = body.MAX_ITEMS
local pad = {}
for i = 1, N + 10 do
  pad[i] = '"x"'
end
local big = "[" .. table.concat(pad, ",") .. ',"EVIL"]'
eq(inspect(big, "application/json"), "items-overflow", "array padded past the item limit")
local _, meta = norm(big, "application/json")
eq(meta.truncated, true, "padded array marked truncated")
local formpad = string.rep("a=b&", N + 10) .. "z=EVIL"
eq(inspect(formpad, "application/x-www-form-urlencoded"), "items-overflow", "form padded past the item limit")
local deep = string.rep("[", 70) .. string.rep("]", 70)
_, meta = norm(deep, "application/json")
eq(meta.truncated, true, "JSON nested deeper than the decoder accepts")
_, meta = norm('{"a":"[draft] title"}', "application/json")
eq(meta.truncated, nil, "bracketed text is not nested JSON")

-- ---------------------------------------------------------------- JSON inside string values
-- nest(n, inner): a JSON document with inner as a string value n levels of JSON-in-string
-- down (nest(1, inner) is {"k1":"<inner>"})
local function nest(n, inner)
  local s = inner
  for i = n, 1, -1 do
    s = '{"k' .. i .. '":' .. string.format("%q", s) .. "}"
  end
  return s
end
local LIMIT = body.MAX_JSON_IN_STRING
local function form_value(v)
  return "v=" .. (v:gsub("[%%&+=]", function(c) return string.format("%%%02X", c:byte()) end))
end
local URLENC = "application/x-www-form-urlencoded"
eq(LIMIT >= 5, true, "at least five levels of JSON in strings are walked")
-- benign documents with JSON in strings three or more levels down are walked completely
for n = 3, LIMIT do
  local doc = nest(n, '{"d":"plain","e":[1,2,"x"],"f":{"g":"h"}}')
  eq(inspect(doc, "application/json"), nil, n .. " levels of JSON in strings: inspected")
  _, meta = norm(doc, "application/json")
  eq(meta.truncated, nil, n .. " levels of JSON in strings: not truncated")
  local items = lines((norm(doc, "application/json")))
  eq(items["plain"], true, n .. " levels: deepest value is an item")
  eq(items["g"], true, n .. " levels: deepest nested key is an item")
  -- a form value is itself level 1
  if n < LIMIT then eq(inspect(form_value(doc), URLENC), nil, n .. " levels in a form value") end
end
-- a signature at the deepest level walked is still found (in a value and in a key)
eq(inspect(nest(LIMIT, '{"d":"EVIL"}'), "application/json"), "marker", "signature at the deepest level walked")
eq(inspect(nest(LIMIT, '{"EVIL":1}'), "application/json"), "marker", "signature key at the deepest level walked")
eq(inspect(nest(LIMIT, '{"d":"x","d":"EVIL"}'), "application/json"), "marker", "hidden repeated key at the deepest level")
-- the string values of the deepest level walked are read as text, not walked: a non-empty
-- object or array there is a level left unread
for _, inner in ipairs({ '{"d":1}', "[1]", '["x"]' }) do
  _, meta = norm(nest(LIMIT + 1, inner), "application/json")
  eq(meta.truncated, true, "non-empty " .. inner .. " past the limit")
  eq(inspect(nest(LIMIT + 1, inner), "application/json"), "items-overflow", inner .. " past the limit: items-overflow")
  eq(inspect(nest(LIMIT + 3, inner), "application/json"), "items-overflow", inner .. " far past the limit")
end
-- "[]", "{}" and text that only looks like JSON hold nothing left unread
for _, inner in ipairs({ "[]", "{}", " [ ] ", "[draft] title", "{x}" }) do
  _, meta = norm(nest(LIMIT + 1, inner), "application/json")
  eq(meta.truncated, nil, "'" .. inner .. "' past the limit")
end
-- the same limit for a form value (level 1) and a text body
_, meta = norm(form_value(nest(LIMIT - 1, '{"d":"x"}')), URLENC)
eq(meta.truncated, nil, "form value: JSON at the deepest level walked")
_, meta = norm(form_value(nest(LIMIT, '{"d":1}')), URLENC)
eq(meta.truncated, true, "form value: JSON past the limit")
-- the item limit still applies inside nested JSON
local padded = {}
for i = 1, N + 10 do
  padded[i] = '"x"'
end
_, meta = norm(nest(2, "[" .. table.concat(padded, ",") .. "]"), "application/json")
eq(meta.truncated, true, "item limit inside JSON in a string")
-- the work limit: bytes decoded as JSON in string values, per body
local saved_limits = { body._limits.json_factor, body._limits.json_base }
body._limits.json_factor, body._limits.json_base = 0, 64
local doc3 = nest(3, '{"d":"x"}')
_, meta = norm(doc3, "application/json")
eq(meta.truncated, true, "work limit reached: truncated")
eq(inspect(doc3, "application/json"), "items-overflow", "work limit reached: items-overflow")
eq(inspect(nest(3, '{"d":"EVIL"}'), "application/json"), "marker", "work limit reached: a signature in the text still matches")
_, meta = norm('{"a":"{}","b":"plain"}', "application/json")
eq(meta.truncated, nil, "within the work limit")
-- every level counts: level 1 is '{"k2":"<inner>"}', level 2 the inner document
local inner2 = '{"d":"x"}'
local used2 = #('{"k2":' .. string.format("%q", inner2) .. "}") + #inner2
body._limits.json_factor, body._limits.json_base = 0, used2
_, meta = norm(nest(2, inner2), "application/json")
eq(meta.truncated, nil, "work limit: exactly the bytes of both levels")
body._limits.json_base = used2 - 1
_, meta = norm(nest(2, inner2), "application/json")
eq(meta.truncated, true, "work limit: one byte short at the second level")
-- and it scales with the body
body._limits.json_factor, body._limits.json_base = 1, 0
_, meta = norm(nest(2, inner2), "application/json")
eq(meta.truncated, nil, "work limit: the body's own size")
body._limits.json_factor, body._limits.json_base = saved_limits[1], saved_limits[2]
-- the default work limit is not reached by a wide benign document with deep JSON in strings
local wide = {}
for i = 1, 2000 do
  wide[i] = '"v' .. i .. '":' .. string.format("%q", nest(LIMIT - 1, '{"d":"x' .. i .. '"}'))
end
local widedoc = "{" .. table.concat(wide, ",") .. "}"
_, meta = norm(widedoc, "application/json")
eq(meta.truncated, nil, "wide document with deep JSON in strings: within the default work limit")
-- each level costs at most the text of the level above: up to four levels that are each
-- nearly as large as the body stay within the default work limit, five such levels of a
-- large body do not (the upgrade notes and proxy-hosts.md say so)
do
  local large = '{"img":"' .. string.rep("A", 100 * 1024) .. '"}'
  for n = 1, 4 do
    _, meta = norm(nest(n, large), "application/json")
    eq(meta.truncated, nil, n .. " levels of a large value: within the default work limit")
  end
  _, meta = norm(nest(5, large), "application/json")
  eq(meta.truncated, true, "five levels of a large value: the default work limit is reached")
  _, meta = norm(nest(LIMIT, '{"img":"' .. string.rep("A", 8 * 1024) .. '"}'), "application/json")
  eq(meta.truncated, nil, LIMIT .. " levels of a small value: within the default work limit")
end
for k, v in pairs(body.UNINSPECTED) do
  eq(v, true, "uninspected id " .. k)
end

-- ---------------------------------------------------------------- charset / NUL
eq(inspect('{"a":"b"}', "application/json; charset=utf-16"), "unsupported-charset", "utf-16 json")
eq(inspect('{"a":"b"}', 'application/json; charset="UTF-8"'), nil, "quoted utf-8")
eq(inspect("a=b", "application/x-www-form-urlencoded; charset=ISO-8859-1"), nil, "latin-1 form")
eq(inspect("a=b", "application/x-www-form-urlencoded; charset=utf-7"), "unsupported-charset", "utf-7 form")
-- ASCII-compatible legacy charsets are read as bytes
for _, cs in ipairs({ "EUC-KR", "cp949", "Shift_JIS", "GBK", "gb18030", "Big5", "latin1", "cp1252", "windows-1251", "koi8-r" }) do
  eq(inspect("a=%B0%A1&b=EVI", "application/x-www-form-urlencoded; charset=" .. cs), nil, cs .. " form")
  eq(inspect('{"a":"\176\161"}', "application/json; charset=" .. cs), nil, cs .. " json")
end
eq(inspect("a=EVIL", "application/x-www-form-urlencoded; charset=euc-kr"), "marker", "euc-kr form is inspected")
eq(inspect('{"a":"EVIL"}', "application/json; charset=euc-kr"), "marker", "euc-kr json is inspected")
-- charsets that are not ASCII-compatible
for _, cs in ipairs({
  "UTF-16",
  "utf-16le",
  "UTF-16BE",
  "utf16",
  "utf-32",
  "UTF-32LE",
  "ucs-2",
  "UCS-4",
  "utf-7",
  "ISO-10646-UCS-2",
  "unicode",
  "ebcdic-cp-us",
  "IBM037",
  "cp037",
  "ibm01140",
  "cp1140",
  "IBM1047",
  "cp500",
  "csIBM037",
}) do
  eq(inspect('{"a":"b"}', "application/json; charset=" .. cs), "unsupported-charset", cs .. " json")
end
eq(inspect("a=b", "application/x-www-form-urlencoded; charset=utf-16"), "unsupported-charset", "utf-16 form")
for _, cs in ipairs({ "ibm437", "cp850", "cp1250", "ibm866" }) do -- ASCII-compatible code pages
  eq(inspect('{"a":"b"}', "application/json; charset=" .. cs), nil, cs .. " json")
end
eq(inspect('{\0"\0a\0"\0:\0"\0b\0"\0}\0', "application/json"), "unsupported-charset", "NUL bytes in json")
eq(inspect("\255\254{", "application/json"), "unsupported-charset", "UTF-16 byte order mark")
eq(inspect('{"a":"EVIL"}', "application/json; charset=utf-16"), "marker", "a signature match wins")
eq(inspect("x\0y", "application/octet-stream"), nil, "NUL bytes in other types are fine")

-- ---------------------------------------------------------------- content type parameters
local mt, ps = params('multipart/form-data; boundary="a;b\\"c"; x=1')
eq(mt, "multipart/form-data", "media type")
eq(ps[1][1] .. "=" .. ps[1][2], 'boundary=a;b"c', "quoted boundary with ; and quoted pair")
eq(ps[2][2], "1", "token parameter")
eq(params('text/plain; a="unterminated'), nil, "unterminated quoted string")
eq(params("text/plain; a=b c"), nil, "junk after a value")
eq(inspect('{"a":"EVIL"}', "application/json; x=multipart/form-data"), "marker", "media type is not matched as a substring")

-- ---------------------------------------------------------------- multipart
local function mp(b, parts, close)
  local out = {}
  for _, p in ipairs(parts) do
    out[#out + 1] = "--" .. b .. "\r\n" .. p .. "\r\n"
  end
  if close ~= false then out[#out + 1] = "--" .. b .. "--\r\n" end
  return table.concat(out)
end
local field = 'Content-Disposition: form-data; name="f"\r\n\r\nEVIL'
local MP = "multipart/form-data; boundary="

eq(inspect(mp("XX", { field }), MP .. "XX"), "marker", "plain multipart")
eq(inspect(mp("XX", { field }), MP .. '"XX"'), "marker", "quoted boundary")
-- only the parameter named "boundary" counts
eq(inspect(mp("REAL", { field }), MP .. 'REAL; xboundary="FAKE"'), "marker", "xboundary is another parameter")
eq(inspect(mp("REAL", { field }), MP .. 'REAL; boundary="FAKE"'), "multipart-anomaly", "repeated boundary")
eq(inspect(mp("XX", { field }), "multipart/form-data"), "multipart-anomaly", "missing boundary")
eq(inspect(mp("XX", { field }), MP .. "YY"), "multipart-anomaly", "boundary never appears")
eq(inspect("--XX--\r\n", MP .. "XX"), nil, "empty form (close delimiter only)")
eq(inspect("--XX--", MP .. "XX"), nil, "empty form without a line break")
local _, m0 = norm("--XX--\r\n", MP .. "XX")
eq(m0.anomaly, nil, "empty form is not an anomaly")
eq(inspect("EVIL", MP .. "XX"), "multipart-anomaly", "no delimiter")
eq(inspect(mp("XX", { field }, false), MP .. "XX"), "multipart-anomaly", "no close delimiter")
eq(
  inspect(mp("XX", { 'Content-Disposition: form-data; name="f"\r\nEVIL' }), MP .. "XX"),
  "multipart-anomaly",
  "part without a header section"
)
-- a delimiter must start a line
local inline = "--XX\r\n" .. 'Content-Disposition: form-data; name="f"\r\n\r\nkeep --XX\r\nEVIL\r\n--XX--\r\n'
local text = norm(inline, MP .. "XX")
eq(lines(text)["keep --XX  EVIL"], true, "delimiter inside a value is content")
-- the boundary followed by other text is not a delimiter
text = norm('--XX\r\nContent-Disposition: form-data; name="f"\r\n\r\na\r\n--XXY\r\nb\r\n--XX--', MP .. "XX")
eq(lines(text)["a  --XXY  b"], true, "longer boundary-like line is content")
-- preamble before the first delimiter is skipped
eq(
  inspect("EVIL preamble\r\n" .. mp("XX", { 'Content-Disposition: form-data; name="f"\r\n\r\nok' }), MP .. "XX"),
  nil,
  "preamble ignored"
)
-- header section ends at the first empty line, LF or CRLF
text = norm('--XX\r\nContent-Disposition: form-data; name="f"\n\nv1\r\n\r\nv2\r\n--XX--\r\n', MP .. "XX")
eq(lines(text)["v1    v2"], true, "LF empty line ends the headers")
text = norm("--XX\r\n\r\nraw\r\n--XX--\r\n", MP .. "XX")
eq(lines(text)["raw"], true, "part without headers")
-- name and filename, quoted or not
text = norm(mp("XX", { "Content-Disposition: form-data; name=__proto__\r\n\r\nv" }), MP .. "XX")
eq(lines(text)["__proto__"], true, "unquoted name")
eq(lines(text)["v"], true, "value of an unquoted name")
text = norm(mp("XX", { "Content-Disposition: form-data; name=f; filename=a.txt\r\n\r\nEVIL" }), MP .. "XX")
eq(lines(text)["a.txt"], true, "unquoted filename")
eq(lines(text)["EVIL"], nil, "file contents are skipped")
text = norm(mp("XX", { 'Content-Disposition: form-data; xfilename="n"; name="f"\r\n\r\nEVIL' }), MP .. "XX")
eq(lines(text)["EVIL"], true, "xfilename is not a filename")
-- browsers do not escape backslashes in file names
text = norm(mp("XX", { 'Content-Disposition: form-data; name="f"; filename="C:\\Users\\me\\a.txt"\r\n\r\nEVIL' }), MP .. "XX")
eq(lines(text)["C:\\Users\\me\\a.txt"], true, "Windows path kept as sent")
eq(
  inspect(mp("XX", { 'Content-Disposition: form-data; name="f"; filename="dir\\"\r\n\r\nv' }), MP .. "XX"),
  nil,
  "filename ending with a backslash"
)
text = norm(mp("XX", { 'Content-Disposition: form-data; name="f"; filename="dir\\"\r\n\r\nv' }), MP .. "XX")
eq(lines(text)["dir\\"], true, "trailing backslash kept")
text = norm(mp("XX", { "Content-Disposition: form-data; name=f; filename= my file.txt \r\n\r\nEVIL" }), MP .. "XX")
eq(lines(text)["my file.txt"], true, "unquoted filename with a space")
eq(lines(text)["EVIL"], nil, "file contents of an unquoted filename are skipped")
local _, cdp = params('form-data; name="a\\"; filename=x y', true)
eq(cdp[1][2] .. "|" .. cdp[2][2], "a\\|x y", "disposition parameters")
eq(
  inspect(mp("XX", { 'Content-Disposition: form-data; name="a"; name="b"\r\n\r\nv' }), MP .. "XX"),
  "multipart-anomaly",
  "repeated name"
)
eq(
  inspect(
    mp("XX", { 'Content-Disposition: form-data; name="a"\r\nContent-Disposition: form-data; name="b"\r\n\r\nv' }),
    MP .. "XX"
  ),
  "multipart-anomaly",
  "repeated Content-Disposition"
)
eq(
  inspect(mp("XX", { 'Content-Disposition: form-data; name="f"\r\n\r\n{"k":"EVIL"}' }), MP .. "XX"),
  "marker",
  "JSON field value decoded"
)

-- ---------------------------------------------------------------- read errors
ngx.ctx = {}
ngx.var = { http_content_length = "10", content_length = "2000000", content_type = "application/json" }
local sig, too_large = body.inspect(1048576)
eq(tostring(sig) .. ":" .. tostring(too_large), "nil:true", "body announced above the limit: not read, too large")
eq(body.state(1048576), "too_large", "state of a body announced above the limit")
ngx.ctx = {}
ngx.var = { http_content_length = "10", content_length = "10", content_type = "application/json" }
local saved = ngx.req.get_body_data
ngx.req.get_body_data = function() return nil end
ngx.req.get_body_file = function() return "/nonexistent/corvus-body" end
eq(body.inspect(1048576), "unreadable", "unreadable body")
ngx.req.get_body_data = saved
ngx.ctx = {}
ngx.var = { http_content_length = "10", content_length = "10", content_type = "application/json", http_content_encoding = "gzip" }
eq(body.inspect(1048576), "encoded", "compressed body")
ngx.ctx = {}
do
  local got, _, dropped = body.inspect(1048576, { encoded = true })
  eq(
    tostring(got) .. ":" .. tostring(dropped),
    "nil:encoded",
    "a compressed body can be skipped (body:encoded), reported as left out"
  )
end
ngx.ctx = {}
ngx.req.get_body_data = function() return nil end
ngx.req.get_body_file = function() return "/nonexistent/corvus-body" end
ngx.var = { http_content_length = "10", content_length = "10", content_type = "application/json" }
eq(body.inspect(1048576, { unreadable = true }), "unreadable", "an unreadable body is never skipped")
ngx.req.get_body_data = saved

-- ---------------------------------------------------------------- JSON the decoder refuses
-- a UTF-8 byte order mark is skipped, as parsers do
eq(inspect('\239\187\191{"a":"EVIL"}', "application/json"), "marker", "json after a BOM")
eq(inspect('\239\187\191{"a":"fine"}', "application/json"), nil, "clean json after a BOM")
-- declared as JSON but not readable as JSON: not inspected completely (a lenient parser in
-- the application may read it); a signature in the raw text still matches first
eq(inspect('{"a":"fine"} x', "application/json"), "unparsed-json", "text after the document")
eq(inspect('{"a":"EVIL"} x', "application/json"), "marker", "signature in unparsed json")
eq(body.UNINSPECTED["unparsed-json"], true, "unparsed json counts as not inspected")
eq(inspect("  \n", "application/json"), nil, "blank body with a json type is fine")
-- other types are not expected to be JSON
eq(inspect("[section] x", "text/plain"), nil, "text that only looks like json")

-- ---------------------------------------------------------------- lone UTF-16 surrogates
-- JSON.parse accepts a lone surrogate escape, cjson refuses the document: the escapes it
-- hides behind must still be read, whatever the content type
local lone = '{"k":"EV\\u0049L","z":"\\ud800"}'
eq(inspect(lone, "text/plain"), "marker", "lone surrogate in a text body")
eq(
  inspect(mp("XX", { 'Content-Disposition: form-data; name="0"\r\n\r\n' .. lone }), MP .. "XX"),
  "marker",
  "lone surrogate in a multipart field"
)
eq(inspect("0=" .. lone:gsub("\\", "%%5C"), "application/x-www-form-urlencoded"), "marker", "lone surrogate in a form value")
eq(inspect(lone, "application/json"), "marker", "lone surrogate in a json body")
eq(inspect('{"a":"fine","z":"\\udc00"}', "application/json"), nil, "lone low surrogate in clean json")
eq(inspect('{"a":"fine","z":"\\ud83d\\ude00\\udbff"}', "application/json"), nil, "pair then a lone surrogate")
text = norm(
  mp("XX", {
    'Content-Disposition: form-data; name="0"\r\n\r\n{"then":"$1:_\\u005fproto__:then","s":"resolved\\u005fmodel","z":"\\ud800"}',
  }),
  MP .. "XX"
)
eq(lines(text)["$1:__proto__:then"], true, "escaped reference decoded")
eq(lines(text)["resolved_model"], true, "escaped status decoded")
-- still not readable as JSON: the escapes are resolved in the raw text
eq(inspect('{"k":"EV\\u0049L",}', "text/plain"), "marker", "escapes in json-looking text")
eq(
  inspect(mp("XX", { 'Content-Disposition: form-data; name="0"\r\n\r\n["EV\\u0049L" x' }), MP .. "XX"),
  "marker",
  "escapes in a json-looking field"
)
text = norm('{"k":"EV\\\\u0049L\\"\\/\\u00e9",}', "text/plain")
eq(lines(text)['{"k":"EV\\u0049L"/?",}'], true, "escaped backslash and other escapes")
-- ordinary text is still not "unparsed"
local _, mt1 = norm("[draft] C:\\temp {x}", "text/plain")
eq(mt1.unparsed, nil, "json-looking text is not unparsed")
eq(
  inspect(mp("XX", { 'Content-Disposition: form-data; name="0"\r\n\r\n{draft} a\\b' }), MP .. "XX"),
  nil,
  "json-looking field passes"
)

-- ---------------------------------------------------------------- signature that cannot be evaluated
-- (the matcher stub fails for the pattern LIMIT on a non-empty subject, as PCRE does at
-- its match limit): the body was not checked, which is not "no match"
body.set_signatures({ { id = "heavy", pattern = "LIMIT" }, { id = "marker", pattern = "EVIL" } })
eq(inspect('{"a":"fine"}', "application/json"), "regex-error", "signature not evaluated")
eq(inspect('{"a":"EVIL"}', "application/json"), "marker", "a later signature still matches")
eq(body.UNINSPECTED["regex-error"], true, "regex error counts as not inspected")
body.set_signatures({ { id = "marker", pattern = "EVIL" } })

-- ---------------------------------------------------------------- arguments (http.body_arg)
local function bargs(b, ct)
  ngx.ctx = {}
  REQ.body = b
  ngx.var = { http_content_length = tostring(#b), content_length = tostring(#b), content_type = ct }
  return body.args(1048576)
end
local function arg(b, ct, name)
  local m = bargs(b, ct)
  local l = m and m[name]
  return l and table.concat(l, "|") or nil
end
local FORM = "application/x-www-form-urlencoded"
-- wp2shell in a POST body: PHP fills $_POST, WordPress reads rest_route from it
eq(arg("rest_route=/batch/v1", FORM, "rest_route"), "/batch/v1", "form argument")
eq(arg("rest.route=%2Fbatch%2Fv1", FORM, "rest_route"), "/batch/v1", "form: PHP name, decoded value")
eq(arg("rest%5Froute=/%62atch/v1&x=1", FORM, "rest_route"), "/batch/v1", "form: encoded name and value")
eq(arg("a=%2541", FORM, "a"), "%41", "form values decoded once, as PHP")
eq(arg("a=1&a=2", FORM, "a"), "1|2", "form: every occurrence")
eq(
  arg(mp("XX", { 'Content-Disposition: form-data; name="rest.route"\r\n\r\n/batch/v1' }), MP .. "XX", "rest_route"),
  "/batch/v1",
  "multipart field"
)
eq(
  arg(mp("XX", { 'Content-Disposition: form-data; name="up"; filename="a.txt"\r\n\r\ndata' }), MP .. "XX", "up"),
  nil,
  "multipart file parts are not arguments"
)
eq(
  arg('{"action":"assets/generate-transform","n":3,"o":{"x":"y"}}', "application/json", "action"),
  "assets/generate-transform",
  "JSON top-level member"
)
eq(arg('{"n":3}', "application/json", "n"), "3", "JSON number")
eq(arg('{"o":{"x":"y"}}', "application/json", "x"), nil, "nested JSON members are not arguments")
eq(arg("rest_route=/batch/v1", "text/plain", "rest_route"), nil, "other types have no arguments")
-- PHP selects the form parser by the type up to ";", "," or a space, and reads multipart
-- bodies more leniently than RFC 7578: arguments it reads must be seen here too
eq(arg("rest_route=/batch/v1", FORM .. ",text/plain", "rest_route"), "/batch/v1", "form type with a comma (PHP)")
eq(arg("rest_route=/batch/v1", FORM .. " x", "rest_route"), "/batch/v1", "form type with a space (PHP)")
eq(
  arg(
    mp("XX", { 'Content-Disposition: form-data; name="rest_route"\r\n\r\n/batch/v1' }),
    "multipart/form-data, boundary=XX",
    "rest_route"
  ),
  "/batch/v1",
  "multipart type with a comma (PHP)"
)
eq(
  arg(
    mp("FAKE", { "Content-Disposition: form-data; name='rest_route'\r\n\r\n/batch/v1" }),
    MP .. "REAL; xboundary=FAKE",
    "rest_route"
  ),
  nil,
  "RFC boundary REAL: no such part"
)
eq(
  arg(
    mp("FAKE", { "Content-Disposition: form-data; name='rest_route'\r\n\r\n/batch/v1" }),
    "multipart/form-data; xboundary=FAKE; boundary=REAL",
    "rest_route"
  ),
  "/batch/v1",
  "PHP's boundary (first 'boundary' text) is read too"
)
eq(
  arg(
    mp("XX", { 'Content-Disposition: form-data; name="a"\r\n\r\n1' })
      .. mp("XX", { 'Content-Disposition: form-data;\r\n name="rest_route"\r\n\r\n/batch/v1' }),
    MP .. "XX",
    "rest_route"
  ),
  "/batch/v1",
  "folded header in a part after the close delimiter (PHP)"
)
eq(
  arg(mp("XX", { 'Content-Disposition: form-data; name="rest_route"\r\n\r\n/batch/v1' }), MP .. "XX", "rest_route"),
  "/batch/v1",
  "a field read by both parsers is listed once"
)
-- a long Content-Disposition parameter with white space inside is parsed in linear time
local t0 = os.clock()
arg(mp("XX", { "Content-Disposition: form-data; name=a" .. string.rep(" ", 300000) .. "b\r\n\r\n1" }), MP .. "XX", "a")
eq(os.clock() - t0 < T.seconds(1), true, "long disposition parameter is cheap")
eq(next(bargs("", FORM)), nil, "empty body")
bargs("a=1", FORM)
ngx.ctx = {}
local none, why = body.args(2)
eq(none, nil, "body above the limit: no arguments")
eq(why, "too_large", "reason")

-- ---------------------------------------------------------------- bodies above the limit
-- A body without a Content-Length is read by nginx anyway: its first max bytes are
-- inspected, and it is reported as too large.
local function inspect_chunked(b, ct, max)
  ngx.ctx = {}
  REQ.body = b
  ngx.var = { http_transfer_encoding = "chunked", content_type = ct }
  local s1, s2 = body.inspect(max)
  return tostring(s1) .. ":" .. tostring(s2)
end
eq(
  inspect_chunked('{"a":"EVIL","pad":"' .. string.rep("x", 100) .. '"}', "application/json", 32),
  "marker:true",
  "signature in the start"
)
eq(
  inspect_chunked('{"a":"fine","pad":"' .. string.rep("x", 100) .. 'EVIL"}', "application/json", 32),
  "nil:true",
  "past the limit: not seen"
)
eq(
  inspect_chunked(
    mp("XX", { field, 'Content-Disposition: form-data; name="g"\r\n\r\n' .. string.rep("y", 200) }),
    MP .. "XX",
    120
  ),
  "marker:true",
  "multipart cut at the limit: no anomaly for the missing close delimiter"
)
eq(inspect_chunked('{"a":"fine"}', "application/json", 1024), "nil:false", "body within the limit")
eq(body.state(1024), "complete", "state of an inspected body")
inspect_chunked('{"a":"fine","b":"' .. string.rep("x", 100) .. '"}', "application/json", 32)
eq(body.state(32), "too_large", "state of a body read past the limit")
inspect_chunked("", "application/json", 32)
eq(body.state(32), "none", "state without a body")
inspect_chunked('{"a":"fine"} x', "application/json", 1024)
eq(body.state(1024), "uninspectable", "state of json the decoder refuses")
inspect_chunked(mp("XX", { field }, false), MP .. "XX", 1024)
eq(body.state(1024), "uninspectable", "state of malformed multipart")

-- ---------------------------------------------------------------- JSON streams (NDJSON, JSON Lines, RFC 7464)
local STREAMS = {
  "application/x-ndjson",
  "application/ndjson",
  "application/jsonl",
  "application/x-jsonl",
  "application/jsonlines",
  "application/x-jsonlines",
  "application/x-json-stream",
}
local ndjson = '{"a":"fine","n":1}\n{"b":["x","y"]}\r\n\n  \n"text"\n42\n{"c":{"d":"e"}}\n'
for _, ct in ipairs(STREAMS) do
  eq(inspect(ndjson, ct), nil, ct .. ": records inspected one by one")
  eq(inspect(ndjson, ct .. "; charset=utf-8"), nil, ct .. " with parameters")
  eq(inspect('{"a":"fine"}\n{"b":"EVIL"}\n', ct), "marker", ct .. ": signature in a later record")
  eq(inspect('{"a":"fine"}\n{"b":"x","b":"EVIL"}', ct), "marker", ct .. ": hidden repeated key in a record")
  eq(inspect('{"a":"fine"}\n{"b":' .. nest(2, '{"c":"EVIL"}') .. "}", ct), "marker", ct .. ": JSON in strings of a record")
  -- a record that is not JSON is not inspected completely, wherever it is
  eq(inspect('{"a":"fine"}\n{"b":"fine"} x\n{"c":"fine"}', ct), "unparsed-json", ct .. ": record that is not JSON")
  eq(inspect('{"a":"fine"}\n{"b":"fine"', ct), "unparsed-json", ct .. ": last record not JSON")
  eq(inspect('not json\n{"a":"fine"}', ct), "unparsed-json", ct .. ": first record not JSON")
  eq(inspect('{"a":"fine"}\n{"b":"EV\\u0049L"} x', ct), "marker", ct .. ": escaped signature in a record that is not JSON")
  -- one document (also over several lines) is read as today
  eq(inspect('{\n  "a": "fine",\n  "b": [1, 2]\n}\n', ct), nil, ct .. ": one document over several lines")
end
eq(inspect('\239\187\191{"a":"fine"}\n{"b":"EVIL"}', "application/x-ndjson"), "marker", "NDJSON after a byte order mark")
eq(inspect('\239\187\191{"a":"fine"}\n{"b":"fine"}', "application/x-ndjson"), nil, "clean NDJSON after a byte order mark")
eq(inspect("\n\n  \r\n", "application/x-ndjson"), nil, "blank NDJSON body")
text = norm('{"k1":"v1"}\n{"k2":"v2"}\n', "application/x-ndjson")
eq(lines(text)["k1"] and lines(text)["v2"], true, "keys and values of every record are items")
-- JSON text sequences: records start with RS (0x1e); a record may span lines
local RS = "\30"
local SEQ = "application/json-seq"
eq(inspect(RS .. '{"a":"fine"}\n' .. RS .. '{\n"b":[1,\n2]}\n', SEQ), nil, "json-seq: records inspected")
eq(inspect(RS .. '{"a":"fine"}\n' .. RS .. '{"b":"EVIL"}\n', SEQ), "marker", "json-seq: signature in a record")
eq(inspect(RS .. '{"a":"fine"}\n' .. RS .. '{"b":"fine"} x\n', SEQ), "unparsed-json", "json-seq: record that is not JSON")
eq(inspect('{"a":"fine"}', SEQ), nil, "json-seq: one document without RS")
eq(inspect('{"a":"fine"}\n{"b":"fine"}\n', SEQ), "unparsed-json", "json-seq: lines without RS are one record")
-- plain JSON with several documents keeps being refused
eq(inspect('{"a":"fine"}\n{"b":"fine"}\n', "application/json"), "unparsed-json", "application/json: several documents")
eq(inspect(RS .. '{"a":"fine"}\n', "application/json"), "unparsed-json", "application/json: RS before the document")
eq(inspect('{"a":"fine"}\n{"b":"fine"}\n', "application/vnd.api+json"), "unparsed-json", "+json: several documents")
-- top-level members of every record are arguments
eq(arg('{"name":"a"}\n{"name":"b","n":2}\n', "application/x-ndjson", "name"), "a|b", "NDJSON: members of every record")
eq(arg('{"name":"a"}\n{"name":"b","n":2}\n', "application/x-ndjson", "n"), "2", "NDJSON: number member")
eq(arg('{"o":{"x":"y"}}\n', "application/x-ndjson", "x"), nil, "NDJSON: nested members are not arguments")
eq(arg('{"name":"a"}', "application/x-ndjson", "name"), "a", "NDJSON with one record: as a JSON body")
-- a body cut at the limit: the last record may be cut short
local cut = '{"a":"fine"}\n{"b":"fine"}\n{"c":"fine","pad":"' .. string.rep("x", 100) .. '"}\n'
eq(inspect_chunked(cut, "application/x-ndjson", 40), "nil:true", "NDJSON cut at the limit: last record cut short")
eq(body.state(40), "too_large", "state of NDJSON cut at the limit")
eq(
  inspect_chunked('{"a":"fine"}\n{"b":"EVIL"}\n{"c":"' .. string.rep("x", 100) .. '"}', "application/x-ndjson", 40),
  "marker:true",
  "NDJSON cut at the limit: signature in a whole record"
)
eq(
  inspect_chunked('{"a":"fine"} x\n{"b":"fine"}\n{"c":"' .. string.rep("x", 100) .. '"}', "application/x-ndjson", 40),
  "unparsed-json:true",
  "NDJSON cut at the limit: an earlier record that is not JSON"
)
eq(
  inspect_chunked(RS .. '{"a":"fine"}\n' .. RS .. '{"c":"' .. string.rep("x", 100) .. '"}', SEQ, 30),
  "nil:true",
  "json-seq cut at the limit: last record cut short"
)
-- the record limit
local recs = string.rep("{}\n", body.MAX_RECORDS)
local _, mrec = norm(recs, "application/x-ndjson")
eq(mrec.truncated, nil, "NDJSON at the record limit")
_, mrec = norm(recs .. "{}\n", "application/x-ndjson")
eq(mrec.truncated, true, "NDJSON past the record limit: truncated")
eq(inspect(recs .. '{"a":"EVIL"}\n', "application/x-ndjson"), "items-overflow", "record past the limit: items-overflow")
-- and the item limit
local many = {}
for i = 1, N + 10 do
  many[i] = '"x"'
end
_, mrec = norm('{"a":"fine"}\n[' .. table.concat(many, ",") .. "]\n", "application/x-ndjson")
eq(mrec.truncated, true, "NDJSON past the item limit: truncated")
ngx.ctx = {}
ngx.var = { http_content_length = "10", content_length = "10", content_type = "application/json", http_content_encoding = "gzip" }
eq(body.state(1048576), "uninspectable", "state of a compressed body")

-- ---------------------------------------------------------------- repeated JSON keys
-- The decoder keeps the last value of a repeated key; other parsers keep the first.
eq(inspect('{"a":"EVIL","a":"fine"}', "application/json"), "marker", "first of two repeated keys")
eq(inspect('{"a":"EV\\u0049L","a":"fine"}', "application/json"), "marker", "escaped first value of a repeated key")
eq(inspect('{"o":{"k":"EVIL","k":1}}', "application/json"), "marker", "repeated key in a nested object")
eq(
  inspect(mp("XX", { 'Content-Disposition: form-data; name="0"\r\n\r\n{"k":"EVIL","k":"x"}' }), MP .. "XX"),
  "marker",
  "repeated key in JSON inside a multipart field"
)
eq(inspect('{"a":"fine","b":["x","y"]}', "application/json"), nil, "clean json with arrays")
text = norm('{"a":"x","a":"x","b":"\\u00e9"}', "application/json")
local count = 0
for l in (text .. "\n"):gmatch("(.-)\n") do
  if l == "x" then count = count + 1 end
end
eq(count, 1, "string tokens already seen are not added again")
eq(lines(text)["\195\169"], true, "string token escapes decoded as UTF-8")

-- ---------------------------------------------------------------- multipart encodings and files
body.set_signatures({ { id = "log4shell", pattern = "JNDI" }, { id = "marker", pattern = "EVIL" } })
local function filepart(content, extra)
  return mp("XX", { 'Content-Disposition: form-data; name="f"; filename="a.txt"\r\n' .. (extra or "") .. "\r\n" .. content })
end
eq(inspect(filepart("start JNDI"), MP .. "XX"), "log4shell", "file signature in the start of a file")
eq(inspect(filepart("EVIL"), MP .. "XX"), nil, "other signatures do not look at file contents")
eq(inspect(filepart(string.rep("x", body.FILE_PREFIX) .. "JNDI"), MP .. "XX"), nil, "only the start of a file is read")
eq(
  inspect(filepart(ngx.encode_base64("JNDI"), "Content-Transfer-Encoding: base64\r\n"), MP .. "XX"),
  "log4shell",
  "base64 file part decoded"
)
local function cte(enc, content)
  return mp("XX", { 'Content-Disposition: form-data; name="f"\r\nContent-Transfer-Encoding: ' .. enc .. "\r\n\r\n" .. content })
end
eq(inspect(cte("base64", ngx.encode_base64("a EVIL b")), MP .. "XX"), "marker", "base64 field decoded")
eq(inspect(cte("BASE64", ngx.encode_base64("a EVIL") .. "\r\n"), MP .. "XX"), "marker", "base64 with a line break")
eq(inspect(cte("base64", (ngx.encode_base64("EVIL!"):gsub("=", ""))), MP .. "XX"), "marker", "base64 without padding")
eq(inspect(cte("quoted-printable", "=45V=\r\nIL"), MP .. "XX"), "marker", "quoted-printable field decoded")
-- quoted-printable text without escapes decodes to itself: its nested JSON is read once,
-- so a large field that is fully inspected without the header is with it as well
do
  local note = '{"note":' .. string.format("%q", "[draft] " .. string.rep("n", 40 * 1024)) .. "}"
  local qpfield = '{"meta":' .. string.format("%q", note) .. "}"
  for _, enc in ipairs({ "8bit", "quoted-printable" }) do
    _, meta = norm(cte(enc, qpfield), MP .. "XX")
    eq(meta.truncated, nil, "large nested JSON field sent as " .. enc .. ": not truncated")
    eq(inspect(cte(enc, qpfield), MP .. "XX"), nil, "large nested JSON field sent as " .. enc .. ": inspected")
  end
  local evil = '{"meta":' .. string.format("%q", '{"note":"EVIL"}') .. "}"
  eq(inspect(cte("quoted-printable", evil), MP .. "XX"), "marker", "nested JSON in a quoted-printable field")
end
eq(inspect(cte("8bit", "fine"), MP .. "XX"), nil, "other transfer encodings as sent")
eq(
  inspect(mp("XX", { 'Content-Disposition: form-data; name="x"\r\nContent-Type: text/xml\r\n\r\n<a>&#69;VIL</a>' }), MP .. "XX"),
  "marker",
  "character references in an XML part"
)

-- ---------------------------------------------------------------- XML character references
eq(inspect("<a>&#69;&#x56;IL</a>", "application/xml"), "marker", "numeric character references")
eq(inspect("<a>&amp;#69;VIL</a>", "text/xml"), "marker", "escaped character reference")
eq(inspect("<a>&lt;EVIL&gt;</a>", "application/soap+xml"), "marker", "named entities")
eq(inspect("<a>&#1114112;&#xZZ;fine &unknown;</a>", "text/xml"), nil, "invalid references kept")
eq(inspect("<a>EV<![CDATA[]]>IL</a>", "application/xml"), "marker", "CDATA section splitting a value")
eq(inspect("<a>EV<!-- x -->IL</a>", "text/xml"), "marker", "comment splitting a value")
eq(inspect("<a>EV<![CdAtA[I]]>L</a>", "text/xml"), "marker", "CDATA content kept")
eq(inspect("<a>&#69;VI&#x4c</a>", "text/xml"), "marker", "references without a semicolon")
eq(lines(norm("<a>&#36abc</a>", "text/xml"))["<a>$abc</a>"], true, "a decimal reference followed by a hex letter")
eq(inspect("<a>" .. string.rep("<!--", 50000) .. "</a>", "text/xml"), nil, "unterminated comments")
eq(
  inspect(
    mp("XX", { 'Content-Disposition: form-data; name="x"\r\nContent-Type: application/xml\r\n\r\n<a>EV<![CDATA[]]>IL</a>' }),
    MP .. "XX"
  ),
  "marker",
  "CDATA in an XML part"
)
text = norm("<a>&#xe9;</a>", "text/xml")
eq(lines(text)["<a>\195\169</a>"], true, "references above ASCII as UTF-8")

-- ---------------------------------------------------------------- request headers and cookies
local HDR = {}
ngx.req.get_headers = function() return HDR end
local function headers(h)
  HDR = h
  return body.inspect_headers()
end
eq(headers({ ["user-agent"] = "Mozilla JNDI" }), "header:log4shell", "signature in a header")
eq(headers({ ["x-forwarded-for"] = { "1.2.3.4", "EV%49L" } }), "header:marker", "percent-encoded value of a repeated header")
eq(headers({ cookie = "a=1; b=EV%2549L" }), "header:marker", "double-encoded cookie value")
eq(headers({ cookie = "EVIL=1" }), "header:marker", "cookie name")
eq(headers({ ["user-agent"] = "Mozilla/5.0", cookie = "sid=abc" }), nil, "ordinary headers")
eq(headers({}), nil, "no headers")
body.set_signatures({ { id = "heavy", pattern = "LIMIT" } })
eq(headers({ ["user-agent"] = "x" }), "regex-error", "signature not evaluated on headers")

-- signatures left out by a skip rule are not matched; the others still are
body.set_signatures({ { id = "first", pattern = "EVIL" }, { id = "second", pattern = "BAD" } })
eq(inspect('{"a":"EVIL"}', "application/json", { first = true }), nil, "skipped signature")
eq(inspect('{"a":"EVIL BAD"}', "application/json", { first = true }), "second", "other signatures still match")
eq(
  inspect('{"a":"b"}', "application/json; charset=utf-16", { ["unsupported-charset"] = true }),
  "unsupported-charset",
  "a body that cannot be inspected is never skipped"
)
eq(inspect('{"a":"b"}', "application/json; charset=utf-16", { first = true }), "unsupported-charset", "other results kept")
-- a multipart anomaly is never skipped
eq(inspect(mp("XX", { field }, false), MP .. "XX"), "multipart-anomaly", "malformed multipart")
eq(
  inspect(mp("XX", { field }, false), MP .. "XX", { ["multipart-anomaly"] = true }),
  "multipart-anomaly",
  "a skip list naming the anomaly does not let it through"
)
-- request headers and cookies: the same skip list
HDR = { ["user-agent"] = "EVIL BAD" }
eq(body.inspect_headers({ first = true }), "header:second", "skipped signature in a header")
eq(body.inspect_headers({ first = true, second = true }), nil, "all signatures skipped in headers")
body.set_signatures({ { id = "marker", pattern = "EVIL" } })

-- ---------------------------------------------------------------- invalid signatures
-- set_signatures logs why a pattern was skipped: the PCRE error, or the error pcall caught.
local function capturing_log(fn)
  local logged, log = {}, ngx.log
  ngx.log = function(level, ...)
    local parts = {}
    for i = 1, select("#", ...) do
      parts[#parts + 1] = tostring(select(i, ...))
    end
    logged[#logged + 1] = tostring(level) .. " " .. table.concat(parts)
  end
  local ok, err = pcall(fn)
  ngx.log = log
  if not ok then error(err, 0) end
  return logged
end
do
  local logged = capturing_log(
    function()
      body.set_signatures({
        { id = "marker", pattern = "EVIL" },
        { id = "badpcre", pattern = "BAD(" },
        { id = "boom", pattern = "BOOM(" },
      })
    end
  )
  eq(#logged, 2, "one log line per skipped signature")
  eq(
    logged[1],
    ngx.ERR .. " corvus body: invalid signature badpcre ignored: pcre_compile() failed: missing )",
    "PCRE reason logged"
  )
  local boom_prefix = ngx.ERR .. " corvus body: invalid signature boom ignored: "
  eq(logged[2]:sub(1, #boom_prefix), boom_prefix, "pcall error logged")
  eq(logged[2]:sub(-4), "boom", "pcall error reason logged")
end
-- a list with no valid pattern keeps the previous signatures
local kept = capturing_log(
  function() body.set_signatures({ { id = "badpcre", pattern = "BAD(" }, { id = "boom", pattern = "BOOM(" } }) end
)
eq(#kept, 2, "all-invalid list logged")
eq(inspect('{"a":"EVIL"}', "application/json"), "marker", "previous signatures kept when no pattern is valid")

-- ---------------------------------------------------------------- header gate
-- Signatures without a known gate (all of the above): headers always matched in full.
eq(body._has_header_gate(), false, "no gate for unknown signatures")
-- The built-in signatures and those of the default rule bundle have a gate (a bundle
-- update that changes a pattern needs a gate for it in HEADER_GATES, or loses it).
local f = assert(io.open("control/internal/sigs/default.json", "rb"))
local bundle = json_decode(f:read("*a"), 100)
f:close()
body.set_signatures(bundle.signatures)
eq(body._has_header_gate(), true, "gate for the default rule bundle")
-- The gate is one PCRE alternation matched with "joi": the stand-in reads its
-- alternatives (literals, escaped, and [oc]:\d+:") case-insensitively.
-- sig_calls counts the signature calls (any other options).
local signature_find = ngx.re.find
local sig_calls = 0
ngx.re.find = function(s, p, o)
  if o ~= "joi" then
    sig_calls = sig_calls + 1
    return signature_find(s, p, o)
  end
  local l = s:lower()
  for alt in (p .. "|"):gmatch("(.-)|") do
    local hit
    if alt == [=[[oc]:\d+:"]=] then
      hit = l:find('[oc]:%d+:"')
    else
      alt = alt:gsub("\\x(%x%x)", function(h) return string.char(tonumber(h, 16)) end):gsub("\\(.)", "%1")
      hit = l:find(alt:lower(), 1, true)
    end
    if hit then return hit, hit end
  end
  return nil
end
package.loaded["corvus.body"] = nil
local fresh = require("corvus.body")
eq(fresh._has_header_gate(), true, "gate for the built-in signatures")
local open = fresh._header_gate_open
for _, s in ipairs({
  "User-Agent: Mozilla/5.0 (X11; Linux x86_64)\r\nAccept: */*\r\nCookie: __Secure-sid=abc; _ga=GA1.1.2\r\n\r\n",
  'sec-ch-ua: "Chromium";v="131", "Not_A Brand";v="24"\r\nCookie: pref=%7B%22lang%22%3A%22ko%22%7D\r\n',
  "Cookie: a=100%; b=%zz; c=%%41\r\n",
  "",
}) do
  eq(open(s), false, "gate closed: " .. s)
end
for _, s in ipairs({
  "User-Agent: ${jndi:ldap://x}\r\n",
  "X-Api-Version: %24%7Bjndi:ldap://x%7D\r\n",
  "Cookie: a=%2524%257Bjndi\r\n",
  "Referer: x$y\r\n",
  "Cookie: __PROTO__=1\r\n",
  "X: a.Constructor.prototype\r\n",
  'Cookie: s=O:8:"stdClass":0:{}\r\n',
  "Cookie: s=o%3A8%3A%22x%22\r\n",
  "X: Monolog\\Handler\\x\r\n",
  "Cookie: __class=1\r\n",
  "Cookie: PHP_SESSION_UPLOAD_PROGRESS=1\r\n",
  "Cookie: rO0ABXNyABFqYXZh\r\n",
  "X: \172\237\0\5\r\n",
  "Cookie: x=%25%37%32O0ABxxxxxxxxx\r\n",
  "Cookie: a=o:12345678901234567890123456789012345:%22x%22\r\n",
  "User-Agent: Mozilla/5.0\r\nCookie: x=1; y=o%3A12345678901234567890123456789012345%3A%22a%22\r\n",
  "User-Agent: Mozilla/5.0\r\nCookie: k=re%73olved_model\r\n",
  "Next-Action: RESOLVED_MODEL\r\n",
}) do
  eq(open(s), true, "gate open: " .. s)
end
-- no-body fast path: has_body == false skips ngx.ctx entirely
local old_ctx = ngx.ctx
ngx.ctx = setmetatable({}, {
  __index = function() error("ngx.ctx read on no-body fast path") end,
  __newindex = function() error("ngx.ctx written on no-body fast path") end,
})
local s0, tl0 = fresh.inspect(1024, nil, false)
eq(s0, nil, "no-body fast path: nil sig")
eq(tl0, false, "no-body fast path: not too_large")
ngx.ctx = old_ctx
-- HTTP/2 (no raw header): the header values joined; HTTP/1 with the raw header block.
-- Whether the signatures ran is read from sig_calls: on HTTP/2 the headers are read
-- for the gate either way.
fresh.set_signatures(bundle.signatures)
local walked
ngx.req.get_headers = function()
  walked = true
  return HDR
end
HDR = { ["user-agent"] = "Mozilla/5.0", cookie = { "a=1", "b=2" } }
REQ.version = 2
sig_calls = 0
eq(fresh.inspect_headers(), nil, "HTTP/2: ordinary headers")
eq(sig_calls, 0, "HTTP/2: gate closed, signatures not run")
HDR = { ["user-agent"] = "Mozilla/5.0", cookie = { "a=1", "b=%2524%257Bjndi:x%257D" } }
sig_calls = 0
fresh.inspect_headers()
eq(sig_calls, #bundle.signatures, "HTTP/2: gate open (double-encoded cookie), every signature run")
HDR = { ["user-agent"] = "Mozilla ${jndi:x}" }
sig_calls = 0
fresh.inspect_headers()
eq(sig_calls, #bundle.signatures, "HTTP/2: gate open, every signature run")
REQ.version = 1.1
walked, sig_calls = false, 0
ngx.req.raw_header = function() return "User-Agent: Mozilla/5.0\r\nCookie: a=1\r\n\r\n" end
eq(fresh.inspect_headers(), nil, "HTTP/1: gate closed")
eq(walked, false, "HTTP/1: gate closed, headers not read")
eq(sig_calls, 0, "HTTP/1: gate closed, signatures not run")
ngx.req.raw_header = function() return "User-Agent: Mozilla ${jndi:x}\r\n\r\n" end
fresh.inspect_headers()
eq(walked, true, "HTTP/1: gate open, headers walked")
eq(sig_calls, #bundle.signatures, "HTTP/1: gate open, every signature run")
ngx.req.raw_header = function() error("no raw header") end
walked, sig_calls = false, 0
fresh.inspect_headers()
eq(walked, true, "HTTP/1 without a raw header: headers walked")
eq(sig_calls, #bundle.signatures, "HTTP/1 without a raw header: header values gated, signatures run")
ngx.req.raw_header = nil
ngx.re.find = signature_find
package.loaded["corvus.body"] = body

T.done("body_test")
