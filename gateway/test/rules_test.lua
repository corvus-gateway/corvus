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
-- pattern "ERR..." stands for a regex PCRE fails to evaluate (e.g. match limit exceeded);
-- pattern "BAD..." for one PCRE refuses to compile;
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
    if p:sub(1, 3) == "BAD" then return nil, nil, "pcre_compile() failed: missing closing parenthesis" end
    if p:sub(1, 3) == "ERR" and s ~= "" then return nil, nil, "pcre_exec() failed: -8" end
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
local logged, last = 0, nil
ngx.log = function(_, ...)
  logged = logged + 1
  last = table.concat({ ... })
end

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

-- the messages name the rule or exception and show the start of the pattern
T.set_time(1800000200)
local rc = compile({ f = "http.path", op = "matches", v = { "ERR" } }, false, "security rule 7")
rc.on_error = true
run(rc, "/x")
eq(
  last,
  'corvus rules: regex could not be evaluated in security rule 7 (pattern "ERR": pcre_exec() failed: -8), '
    .. "condition treated as matching",
  "evaluation error names the rule"
)
T.set_time(1800000300)
local ec = compile({ f = "http.path", op = "matches", v = { "ERR" } }, true, "security exception 3")
ec.on_error = false
run(ec, "/x")
eq(last:find("in security exception 3 ", 1, true) ~= nil, true, "evaluation error names the exception")
eq(last:find("rule condition", 1, true), nil, "an exception's condition is not called a rule condition")
eq(last:find("treated as not matching", 1, true) ~= nil, true, "exception: treated as not matching")
-- still once a minute with a label
logged = 0
run(ec, "/x")
eq(logged, 0, "labelled error still logged at most once a minute")
-- a long pattern is cut in the message
T.set_time(1800000400)
local long = compile({ f = "http.path", op = "matches", v = { "ERR" .. string.rep("a", 100) } }, false, "security rule 9")
long.on_error = true
run(long, "/x")
eq(last:find('(pattern "ERR' .. string.rep("a", 61) .. '...":', 1, true) ~= nil, true, "long pattern cut to 64 bytes")

-- load time: an invalid pattern names its source and shows the pattern
last = nil
local bad = compile({ f = "http.path", op = "matches", v = { "BAD(" } }, true, "security exception 4")
eq(bad.re, nil, "invalid regex ignored")
eq(
  last,
  'corvus rules: invalid regex ignored in security exception 4 (pattern "BAD("): '
    .. "pcre_compile() failed: missing closing parenthesis",
  "load-time message names the exception and the pattern"
)

-- ---------------------------------------------------------------- normalised fields
-- Virtual patches must see what the application sees: http.query stays the raw query,
-- the new fields are decoded and normalised (corvus/args.lua).
-- body conditions read the body within the client's body budget (corvus/limiter.lua):
-- without the shared dict there is no budget
ngx.shared = {}
ngx.now = ngx.time
ngx.req = { http_version = function() return 1.1 end }
package.loaded["corvus.ipkey"].remote = function() return "192.0.2.1", "\192\0\2\1" end
package.loaded["corvus.ipkey"].client = function(ip) return ip end
local function req(f, o, vars, name)
  local c = compile({ f = f, op = o.op, n = name, ci = o.ci, v = o.v })
  c.on_error = o.action ~= "allow" and o.action ~= "log"
  c.every = o.action == "allow"
  ngx.var = vars
  return test({}, c, { body_max = 1024 })
end
local batch = { op = "contains", v = { "/batch/v1" }, ci = true }
for _, q in ipairs({
  "rest_route=/batch/v1",
  "rest_route=/%62atch/v1",
  "rest%5Froute=/batch/v1",
  "rest.route=/batch/v1",
  "REST_ROUTE=/BATCH/v1",
  "x=1&rest_route=/wp/v2&rest_route=/batch/v1",
}) do
  eq(req("http.query_arg", batch, { args = q }, "rest_route"), true, "query_arg sees " .. q)
end
eq(req("http.query", batch, { args = "rest_route=/%62atch/v1" }), false, "http.query stays raw")
eq(req("http.query_arg", batch, { args = "other=/batch/v1" }, "rest_route"), false, "other argument")
eq(req("http.query_arg", batch, { args = nil }, "rest_route"), false, "no query")
eq(req("http.query_arg", batch, { args = "rest_route=/batch/v1" }, "rest.route"), true, "rule name normalised too")
-- repeated arguments: the application may read any occurrence (PHP the last one), so
-- block/challenge/log rules hold when any value satisfies the condition (negative
-- operators included: a=good&a=evil must not pass "a not_in [good]"), allow rules only
-- when every value does
local two = { args = "a=good&a=evil" }
eq(req("http.query_arg", { op = "eq", v = { "evil" } }, two, "a"), true, "eq: any value")
eq(req("http.query_arg", { op = "ne", v = { "good" } }, two, "a"), true, "ne: a decoy value does not hide evil")
eq(req("http.query_arg", { op = "not_in", v = { "good" } }, two, "a"), true, "not_in: decoy first")
eq(req("http.query_arg", { op = "not_in", v = { "good" } }, { args = "a=evil&a=good" }, "a"), true, "not_in: decoy last")
eq(req("http.query_arg", { op = "not_contains", v = { "goo" } }, two, "a"), true, "not_contains: any value")
eq(req("http.query_arg", { op = "not_in", v = { "good", "evil" } }, two, "a"), false, "not_in: all values in")
eq(req("http.query_arg", { op = "in", v = { "x", "evil" } }, two, "a"), true, "in: any value")
eq(req("http.query_arg", { op = "eq", v = { "evil" }, action = "log" }, two, "a"), true, "log rule: any value")
-- allow rules: every value
eq(req("http.query_arg", { op = "eq", v = { "good" }, action = "allow" }, two, "a"), false, "allow: one value differs")
eq(
  req("http.query_arg", { op = "eq", v = { "good" }, action = "allow" }, { args = "a=good&a=good" }, "a"),
  true,
  "allow: all equal"
)
eq(req("http.query_arg", { op = "ne", v = { "evil" }, action = "allow" }, two, "a"), false, "allow: ne needs every value")
eq(req("http.query_arg", { op = "exists", v = {} }, { args = "flag" }, "flag"), true, "exists without a value")
eq(req("http.query_arg", { op = "not_exists", v = {} }, { args = "x=1" }, "flag"), true, "not_exists")
eq(req("http.query_arg", { op = "ne", v = { "x" } }, { args = "" }, "a"), true, "absent: negative operator holds")
-- a regex error on any value fails closed for block rules only
eq(req("http.query_arg", { op = "matches", v = { "ERR" } }, two, "a"), true, "regex error: block rule")
eq(req("http.query_arg", { op = "not_matches", v = { "ERR" } }, two, "a"), true, "regex error: block, not_matches")
eq(req("http.query_arg", { op = "matches", v = { "ERR" }, action = "allow" }, two, "a"), false, "regex error: allow rule")

eq(req("http.query_decoded", { op = "contains", v = { "pearcmd" } }, { args = "lang=../pearcm%64" }), true, "query_decoded")
eq(req("http.query", { op = "contains", v = { "pearcmd" } }, { args = "lang=../pearcm%64" }), false, "raw query")

-- body arguments come from corvus/body.lua (tested in body_test.lua)
local BODY = package.loaded["corvus.body"]
local STATE = "complete"
BODY.state = function() return STATE end
BODY.args = function() return { rest_route = { "/batch/v1" } } end
eq(req("http.body_arg", batch, {}, "rest_route"), true, "body_arg")
eq(req("http.body_arg", batch, {}, "other"), false, "body_arg: other name")
BODY.args = function() return nil, "too_large" end
eq(req("http.body_arg", batch, {}, "rest_route"), false, "body not read: argument absent")
eq(req("http.body_arg", { op = "not_contains", v = { "x" } }, {}, "rest_route"), true, "body not read: negative holds")
-- A body that cannot be inspected completely (here: compressed) is treated as for
-- http.body: block and challenge rules hold unless what was read decides them, allow and
-- log rules do not
STATE = "uninspectable"
BODY.args = function() return nil, "encoded" end
eq(req("http.body_arg", batch, {}, "rest_route"), true, "uninspectable body: block rule holds")
eq(req("http.body_arg", { op = "not_contains", v = { "x" } }, {}, "rest_route"), true, "uninspectable: block, negative")
eq(
  req("http.body_arg", { op = "contains", v = { "/batch" }, action = "allow" }, {}, "rest_route"),
  false,
  "uninspectable: allow rule does not hold"
)
eq(
  req("http.body_arg", { op = "not_exists", v = {}, action = "log" }, {}, "rest_route"),
  false,
  "uninspectable: log rule does not hold"
)
-- read in part (a normalisation limit): a value read decides an any-value condition
BODY.args = function() return { rest_route = { "/batch/v1" } } end
eq(
  req("http.body_arg", { op = "contains", v = { "/batch" }, action = "log" }, {}, "rest_route"),
  true,
  "value read decides a log rule"
)
eq(
  req("http.body_arg", { op = "eq", v = { "/batch/v1" }, action = "allow" }, {}, "rest_route"),
  false,
  "allow needs every value: not decided"
)
eq(req("http.body_arg", { op = "not_exists", v = {}, action = "log" }, {}, "other"), false, "absence is not decided")
STATE = "complete"

-- normalised path: the /admin recipe with Ignore case
local admin = { op = "starts_with", v = { "/admin" }, ci = true }
for _, p in ipairs({ "/admin/", "/public/..;/admin/", "/;x/admin/", "/ADMIN/users", "/x\\..\\admin" }) do
  eq(req("http.path_normalized", admin, { uri = p }), true, "path_normalized sees " .. p)
end
eq(req("http.path", admin, { uri = "/public/..;/admin/" }), false, "http.path stays as nginx decoded it")
eq(req("http.path_normalized", admin, { uri = "/public/admin" }), false, "other path")

-- ends_with: suffix match, ignore case, absent value and repeated arguments
eq(req("http.path", { op = "ends_with", v = { ".php" } }, { uri = "/x/index.php" }), true, "ends_with: suffix matches")
eq(req("http.path", { op = "ends_with", v = { ".php" } }, { uri = "/x/index.html" }), false, "ends_with: no match")
eq(
  req("http.path", { op = "ends_with", v = { "/index.php" } }, { uri = ".php" }),
  false,
  "ends_with: rule value longer than subject"
)
eq(req("http.path", { op = "ends_with", v = { ".PHP" }, ci = true }, { uri = "/A.Php" }), true, "ends_with: ignore case")
eq(req("http.user_agent", { op = "ends_with", v = { "bot" } }, {}), false, "ends_with: absent value is false")
local two_ext = { args = "f=a.txt&f=b.exe" }
eq(req("http.query_arg", { op = "ends_with", v = { ".exe" } }, two_ext, "f"), true, "ends_with: block rule, any value")
eq(
  req("http.query_arg", { op = "ends_with", v = { ".exe" }, action = "allow" }, two_ext, "f"),
  false,
  "ends_with: allow rule, every value"
)

T.done("rules_test")
