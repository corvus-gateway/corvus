-- Micro-benchmark for verified bots (not run by CI): the cost of the User-Agent claim
-- check for ordinary browsers, the only new work on hosts that judge bots. It needs
-- nginx's PCRE (ngx.re), so it runs in an OpenResty worker, e.g. in the gateway image
-- from the repository root with a file bench.conf of
--   daemon off; master_process off; pid /tmp/nginx.pid; events {}
--   http { lua_package_path "/w/gateway/lua/?.lua;;";
--          init_worker_by_lua_block { dofile("/w/gateway/test/goodbot_bench.lua") os.exit(0) } }
--   docker run --rm -v "$PWD:/w" --entrypoint openresty ghcr.io/corvus-gateway/gateway -c /w/bench.conf
-- (about 350 ns per browser request on an arm64 server, 2026-12).
-- ADR-011 aim: at most about 1 µs per request. Hosts with fake-bot handling off and
-- under attack off run no new code apart from a nil field check.
local gb = require("corvus.goodbot")

gb.init({
  generated = ngx.time(),
  max_age = 2592000,
  list = {
    { id = "googlebot", tokens = { "googlebot", "storebot-google", "google-inspectiontool", "googleother" }, l = {} },
    { id = "bingbot", tokens = { "bingbot" }, l = {} },
    { id = "applebot", tokens = { "applebot" }, l = {} },
    { id = "duckduckbot", tokens = { "duckduckbot" }, l = {} },
    { id = "uptimerobot", tokens = { "uptimerobot/" }, l = {} },
    { id = "pingdom", tokens = { "pingdom.com_bot" }, l = {} },
  },
})

local UAS = {
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
  "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
  "Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/27.0 Chrome/125.0.0.0 Mobile Safari/537.36",
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15",
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0",
}
local N = 200000
local var = {}
local real_var = ngx.var
ngx.var = var -- the claim reads $http_user_agent; a table stands in for the request
for round = 1, 2 do
  ngx.update_time()
  local t0 = ngx.now()
  local hits = 0
  for i = 1, N do
    var.http_user_agent = UAS[i % #UAS + 1]
    if gb.claim({}) then hits = hits + 1 end
  end
  ngx.update_time()
  local per = (ngx.now() - t0) / N * 1e9
  if round == 2 then
    io.stdout:write(string.format("claim check, browser User-Agents: %.0f ns per request (%d claims)", per, hits), "\n")
  end
end
var.http_user_agent = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"
ngx.update_time()
local t0 = ngx.now()
for _ = 1, N do
  gb.claim({})
end
ngx.update_time()
io.stdout:write(string.format("claim check, Googlebot User-Agent: %.0f ns per request", (ngx.now() - t0) / N * 1e9), "\n")
ngx.var = real_var
