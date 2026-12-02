-- Lua lint configuration (luacheck, https://luacheck.readthedocs.io), see CONTRIBUTING.md "Style".
-- Run from the repository root: luacheck gateway
std = "ngx_lua"              -- LuaJIT + the ngx.* API of OpenResty
max_line_length = false      -- line breaks are StyLua's job (stylua.toml)
ignore = { "21./_.*" }       -- names starting with "_" are deliberately unused
include_files = { "gateway/lua/**/*.lua", "gateway/redis/*.lua", "gateway/test/*.lua" }

-- Scripts that Valkey/Redis runs (EVAL): its globals, not ngx.
files["gateway/redis"] = { std = "luajit", read_globals = { "redis", "KEYS", "ARGV", "cjson" } }

-- Unit tests run under plain LuaJIT and install their own stand-in for `ngx`.
-- Some replace os.getenv to feed the module under test its environment.
files["gateway/test"] = { std = "luajit", globals = { "ngx", "os.getenv" } }
