-- Unit tests for corvus/args.lua (decoded, PHP-style query/form arguments and the
-- normalised path). Run with plain LuaJIT from the repository root (CI lua job):
--   luajit gateway/test/args_test.lua
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
local eq = T.eq
local args = require("corvus.args")

-- ---------------------------------------------------------------- decode
eq(args.decode("a+b%20c"), "a b c", "plus and %20 are spaces")
eq(args.decode("%2Fbatch%2fv1"), "/batch/v1", "hex digits in either case")
eq(args.decode("%252e"), "%2e", "decoded once")
eq(args.decode("100%"), "100%", "lone percent kept")
eq(args.decode("%zz%4"), "%zz%4", "invalid escapes kept")
eq(args.decode("%00x"), "\0x", "NUL decoded")

-- ---------------------------------------------------------------- names
eq(args.name("rest_route"), "rest_route", "plain name")
eq(args.name("rest.route"), "rest_route", "dot becomes underscore (PHP)")
eq(args.name("rest route"), "rest_route", "space becomes underscore (PHP)")
eq(args.name("  rest_route"), "rest_route", "leading spaces removed (PHP)")
eq(args.name("REST_Route"), "rest_route", "compared in lower case")
eq(args.name("rest_route[]"), "rest_route", "array argument")
eq(args.name("rest_route[a][b]"), "rest_route", "nested array argument")
eq(args.name("rest[route"), "rest_route", "unclosed bracket becomes underscore (PHP)")
eq(args.name("a.b[c.d"), "a_b_c.d", "text after an unclosed bracket is kept (PHP)")
eq(args.name("rest_route\0junk"), "rest_route", "NUL ends the name (PHP)")
eq(args.name("   "), "", "blank name ignored")
eq(args.name("[x]"), "", "array without a name ignored")

-- ---------------------------------------------------------------- parse
local function vals(q, name)
  local m = args.parse(q)
  local l = m[name]
  return l and table.concat(l, "|") or nil
end
-- wp2shell: every way PHP still reads rest_route=/batch/v1
eq(vals("rest_route=/batch/v1", "rest_route"), "/batch/v1", "plain")
eq(vals("rest_route=/%62atch/v1", "rest_route"), "/batch/v1", "percent-encoded value")
eq(vals("rest%5Froute=/batch/v1", "rest_route"), "/batch/v1", "percent-encoded name")
eq(vals("rest.route=/batch/v1", "rest_route"), "/batch/v1", "dot in the name")
eq(vals("rest+route=/batch/v1", "rest_route"), "/batch/v1", "plus (space) in the name")
eq(vals("rest%2eroute=%2Fbatch%2Fv1", "rest_route"), "/batch/v1", "encoded dot and slashes")
eq(vals("x=1&rest_route=/a&rest_route=/batch/v1", "rest_route"), "/a|/batch/v1", "every occurrence kept")
-- other virtual patches
eq(vals("lang=../../usr/local/lib/php/pearcm%64", "lang"), "../../usr/local/lib/php/pearcmd", "pearcmd encoded")
eq(vals("p=actions/assets/generate%2Dtransform", "p"), "actions/assets/generate-transform", "craft encoded")
eq(vals("flag&a=", "flag"), "", "argument without = has an empty value")
eq(vals("a=b=c", "a"), "b=c", "value runs to the next &")
eq(vals("&&a=1&&", "a"), "1", "empty pairs skipped")
eq(vals("", "a"), nil, "empty query")
eq(next((args.parse(nil))), nil, "no query")
local m, cut = args.parse("a=1&b=2&c=3", 2)
eq(m.b and m.b[1], "2", "pairs below the limit read")
eq(m.c, nil, "pairs above the limit not read")
eq(cut, true, "limit reported")

eq(args.decoded_query("q=pearcm%64&x=generate%2Dtransform"), "q=pearcmd&x=generate-transform", "decoded query")
eq(args.decoded_query(nil), "", "no query")

-- ---------------------------------------------------------------- path
eq(args.path("/admin/"), "/admin/", "ordinary path unchanged")
eq(args.path("/public/..;/admin/"), "/admin/", "..; resolved (Tomcat)")
eq(args.path("/;x/admin/"), "/admin/", "empty segment with parameters")
eq(args.path("/admin;jsessionid=1/users"), "/admin/users", "segment parameters removed")
eq(args.path("/public/..;x=1/admin"), "/admin", "..;params resolved")
eq(args.path("/public\\..\\admin"), "/admin", "backslash as separator")
eq(args.path("//admin"), "/admin", "repeated slashes merged")
eq(args.path("/a/./b/../c/"), "/a/c/", "dot segments")
eq(args.path("/..;/..;/admin"), "/admin", "cannot climb above the root")
eq(args.path("/a/.."), "/", "final .. names the parent directory")
eq(args.path("/a/b/.."), "/a/", "final .. keeps a trailing slash")
eq(args.path("/.well-known/x"), "/.well-known/x", "dot files unchanged")
eq(args.path("/"), "/", "root")
eq(args.path(""), "", "empty")

T.done("args_test")
