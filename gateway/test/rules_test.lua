-- Unit tests for condition evaluation in corvus/rules.lua: regex conditions whose
-- evaluation fails. Run with plain LuaJIT from the repository root (CI lua job):
--   luajit gateway/test/rules_test.lua
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
local eq = T.eq

-- only condition evaluation is tested: the other modules are not used
for _, m in ipairs({
  "cjson.safe",
  "corvus.body",
  "corvus.ualist",
  "corvus.challenge",
  "corvus.underattack",
  "corvus.accesslog",
  "corvus.ipkey",
}) do
  package.loaded[m] = {}
end
-- pattern "ERR" stands for a regex PCRE fails to evaluate (e.g. match limit exceeded);
-- (compiles fine, fails on a subject); other patterns are plain substrings, except the
-- Unicode patterns below, which act as PCRE does in the gateway image in byte mode (no
-- "u" option) and in checked UTF-8 mode ("u": a subject that is not valid UTF-8 fails)
local function valid_utf8(s)
  local i = 1
  while i <= #s do
    local c, n = s:byte(i), 0
    if c >= 0xF0 and c <= 0xF4 then
      n = 3
    elseif c >= 0xE0 then
      n = 2
    elseif c >= 0xC2 then
      n = 1
    elseif c >= 0x80 then
      return false
    end
    for k = i + 1, i + n do
      local d = s:byte(k)
      if not d or d < 0x80 or d > 0xBF then return false end
    end
    i = i + n + 1
  end
  return true
end
local HANGUL = { u = "[\234-\237][\128-\191][\128-\191]", b = "[\128-\237]" }
local options = {}
ngx.re = {
  find = function(s, p, opt)
    options[p] = opt
    local u = opt:find("u", 1, true) ~= nil
    if p == "ERR" and s ~= "" then return nil, nil, "pcre_exec() failed: -8" end
    if p == "\\x{4e2d}" and not u then
      return nil, nil, "pcre2_compile() failed: character code point value in \\x{} or \\o{} is too large"
    end
    if u and not valid_utf8(s) then return nil, nil, "pcre_exec() failed: -23" end
    if p == "\\p{Han}" then
      if not u then return nil end
      return s:find("\228\184[\173\128]") -- 中 or a few other Han characters
    elseif p == "\\x{4e2d}" then
      return s:find("中", 1, true)
    elseif p == "[가-힣]" then
      return s:find(u and HANGUL.u or HANGUL.b)
    end
    local a, b = s:find(p, 1, true)
    return a, b
  end,
}
local logged = 0
ngx.log = function() logged = logged + 1 end

local rules = require("corvus.rules")
local compile, test = rules._compile_cond, rules._test

local function cond(op, pattern, action)
  local c = compile({ f = "http.path", op = op, v = { pattern } })
  c.on_error = action == "block" or action == "challenge"
  return c
end
local function run(c, path)
  ngx.var = { uri = path }
  return test({}, c, {})
end

eq(run(cond("matches", "adm", "block"), "/admin"), true, "matches")
eq(run(cond("matches", "adm", "block"), "/home"), false, "no match")
eq(run(cond("not_matches", "adm", "block"), "/home"), true, "not_matches")

-- evaluation errors: block and challenge rules fire, allow and log rules do not
eq(run(cond("matches", "ERR", "block"), "/x"), true, "error: block rule, matches")
eq(run(cond("not_matches", "ERR", "block"), "/x"), true, "error: block rule, not_matches")
eq(run(cond("matches", "ERR", "challenge"), "/x"), true, "error: challenge rule")
eq(run(cond("matches", "ERR", "allow"), "/x"), false, "error: allow rule, matches")
eq(run(cond("not_matches", "ERR", "allow"), "/x"), false, "error: allow rule, not_matches")
eq(run(cond("matches", "ERR", "log"), "/x"), false, "error: log rule")

-- patterns that need Unicode semantics run in checked UTF-8 mode, the way RE2 validated
-- them; other patterns keep byte mode
eq(run(cond("matches", "\\p{Han}", "block"), "/中文"), true, "\\p{Han} matches Han text")
eq(run(cond("matches", "\\p{Han}", "block"), "/abc"), false, "\\p{Han} ignores ASCII")
eq(cond("matches", "\\x{4e2d}", "block").re, "\\x{4e2d}", "\\x{4e2d} compiles")
eq(run(cond("matches", "\\x{4e2d}", "block"), "/中"), true, "\\x{4e2d} matches")
eq(run(cond("matches", "[가-힣]", "block"), "/café"), false, "Hangul class ignores other text")
eq(run(cond("matches", "[가-힣]", "block"), "/안녕"), true, "Hangul class matches Hangul")
eq(options["\\p{Han}"], "jou", "Unicode class: UTF-8 mode")
eq(options["[가-힣]"], "jou", "non-ASCII pattern: UTF-8 mode")
eq(compile({ f = "http.path", op = "matches", ci = true, v = { "\\xe9" } }).reopt, "joui", "\\x escape, ignore case")
eq(compile({ f = "http.path", op = "matches", v = { "\\101" } }).reopt, "jou", "octal escape")
eq(options["adm"], "jo", "ASCII pattern: byte mode")
eq(compile({ f = "http.path", op = "matches", ci = true, v = { "adm" } }).reopt, "joi", "ASCII, ignore case")
-- a subject that is not valid UTF-8 cannot be evaluated: fail closed as for other errors
eq(run(cond("matches", "[가-힣]", "block"), "/\255"), true, "invalid UTF-8: block rule")
eq(run(cond("not_matches", "[가-힣]", "block"), "/\255"), true, "invalid UTF-8: block rule, not_matches")
eq(run(cond("matches", "[가-힣]", "allow"), "/\255"), false, "invalid UTF-8: allow rule")
eq(run(cond("matches", "adm", "block"), "/adm\255"), true, "invalid UTF-8, ASCII pattern: matched as bytes")

-- logged at most once a minute
logged = 0
T.set_time(1800000000)
run(cond("matches", "ERR", "block"), "/x")
run(cond("matches", "ERR", "block"), "/x")
eq(logged, 1, "error logged once")
T.set_time(1800000061)
run(cond("matches", "ERR", "block"), "/x")
eq(logged, 2, "logged again after a minute")

T.done("rules_test")
