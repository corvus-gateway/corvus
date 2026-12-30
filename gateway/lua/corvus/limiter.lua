-- Per-client budgets for the work the rewrite phase does before nginx's rate limiting
-- (limit_req and limit_conn run later, in the preaccess phase): reading and inspecting
-- request bodies, and serving challenge pages. Without them a client over its rate limit
-- still made the gateway parse bodies and send challenge pages without end.
--
-- Token buckets in the shared dict corvus_lim, one per kind and client key (IPv4 address
-- or IPv6 /64, corvus/ipkey.lua), shared by all hosts. Each entry holds the bucket's
-- "theoretical arrival time" (GCRA, as limit_req): a request of cost c moves it c / rate
-- seconds forward, and is refused when it would end more than burst / rate seconds ahead
-- of now. Workers update entries without a lock; concurrent requests of one client may
-- slip through together, which only makes the budget slightly larger.
--
-- Without the shared dict (an nginx.conf from before the budgets) nothing is limited.

local tonumber = tonumber

local _M = {}

-- Budgets: rate in units per second, burst in units.
_M.CHALLENGE = { name = "ch", rate = 5, burst = 100 } -- challenge pages per client
_M.BODY = { name = "bd", rate = 2048, burst = 16384 } -- KiB of request body read per client

-- take(d, kind, client, cost, now): whether the client may spend cost units of kind now
-- (and if so, spends them). cost <= 0 is always allowed.
function _M.take(d, kind, client, cost, now)
  if not d or not client or cost <= 0 then return true end
  local key = kind.name .. "|" .. client
  local tat = tonumber(d:get(key)) or now
  if tat < now then tat = now end
  local new = tat + cost / kind.rate
  if new - now > kind.burst / kind.rate then return false end
  -- expires once the bucket is full again
  d:set(key, new, new - now + 1)
  return true
end

-- room(d, kind, client, now): whether the client's bucket holds at least one unit (spends
-- nothing).
function _M.room(d, kind, client, now)
  if not d or not client then return true end
  local tat = tonumber(d:get(kind.name .. "|" .. client)) or now
  if tat < now then tat = now end
  return tat + 1 / kind.rate - now <= kind.burst / kind.rate
end

-- charge(d, kind, client, cost, now): spends cost units whatever the bucket holds (the
-- client may go into debt: its next requests wait until the bucket refills). For costs
-- only known after the work was done (bodies of unannounced length).
function _M.charge(d, kind, client, cost, now)
  if not d or not client or cost <= 0 then return end
  local key = kind.name .. "|" .. client
  local tat = tonumber(d:get(key)) or now
  if tat < now then tat = now end
  local new = tat + cost / kind.rate
  d:set(key, new, new - now + 1)
end

-- body_cost(max, ver): KiB of request body the gateway will read to inspect it: the announced
-- length when it is within max (larger bodies are not read), 0 without a body, nil when
-- the length is not announced (chunked, or HTTP/2 and HTTP/3 without Content-Length).
-- Second return value: false only when the request definitely has no body (HTTP/1.x with
-- no Transfer-Encoding and absent/zero Content-Length), true otherwise (including bodies
-- larger than max, which still need the oversize check).
-- Without a length the request may well have no body: HTTP/2 browsers send no
-- Content-Length on GET. Such requests are charged once the body was read
-- (corvus/rules.lua body_budget), with the size read.
function _M.body_cost(max, ver)
  local cl = tonumber(ngx.var.http_content_length or "")
  if cl then
    if cl <= 0 then return 0, false end
    if cl > max then return 0, true end
    return math.ceil(cl / 1024), true
  end
  if (ngx.var.http_transfer_encoding or "") == "" and ((ver or ngx.req.http_version() or 1) < 2) then return 0, false end
  return nil, true
end

-- Answer for a client over its budget: 429 with a short JSON body (no page to render).
-- Counted as bad behaviour (429 is one of the default codes).
function _M.refuse()
  ngx.status = 429
  ngx.header["Content-Type"] = "application/json"
  ngx.header["Retry-After"] = "1"
  ngx.header["Cache-Control"] = "no-store"
  ngx.print('{"error":"rate_limited","message":"Too many requests"}')
  return ngx.exit(ngx.HTTP_OK)
end

return _M
