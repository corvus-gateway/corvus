-- Client keys: IPv4 address, IPv6 /64 (automatic bans, per-client limits), and the IPv6
-- network prefixes behind them (also the access queue's token binding, /48).
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
local eq = T.eq
local k = require("corvus.ipkey")

eq(k.client("192.0.2.7"), "192.0.2.7", "IPv4 as is")
eq(k.client("2001:db8:1:2:aaaa::1"), "2001:0db8:0001:0002", "IPv6 /64")
eq(k.client("2001:DB8:1:2:bbbb:cccc:dddd:eeee"), "2001:0db8:0001:0002", "same /64, other address")
-- IPv4-mapped IPv6 addresses (a trusted proxy on a dual-stack socket) are IPv4 clients:
-- corvus-control stores bans and networks in IPv4 form
eq(k.client("::ffff:192.0.2.1"), "192.0.2.1", "IPv4-mapped: keyed by the IPv4 address")
eq(k.client("::FFFF:192.0.2.1"), "192.0.2.1", "IPv4-mapped, upper case")
eq(k.client("0:0:0:0:0:ffff:192.0.2.1"), "192.0.2.1", "IPv4-mapped, full form")
eq(k.client("::ffff:c000:201"), "192.0.2.1", "IPv4-mapped, hex form")
eq(k.unmap("::ffff:192.0.2.1"), "192.0.2.1", "unmap: dotted")
eq(k.unmap("::ffff:0:0"), "0.0.0.0", "unmap: hex zero")
eq(k.unmap("::ffff:ffff:ffff"), "255.255.255.255", "unmap: hex all ones")
eq(k.unmap("::ffff:192.0.2.300"), "::ffff:192.0.2.300", "unmap: octet out of range kept")
eq(k.unmap("::192.0.2.1"), "::192.0.2.1", "IPv4-compatible (deprecated) is not mapped")
eq(k.unmap("::fffe:192.0.2.1"), "::fffe:192.0.2.1", "other prefix kept")
eq(k.unmap("64:ff9b::192.0.2.1"), "64:ff9b::192.0.2.1", "NAT64 prefix kept")
eq(k.unmap("2001:db8::1"), "2001:db8::1", "plain IPv6 kept")
eq(k.unmap("192.0.2.1"), "192.0.2.1", "IPv4 kept")
eq(k.unmap(nil), nil, "no address")
eq(k.client("64:ff9b::192.0.2.1"), "64:ff9b::192.0.2.1", "other embedded IPv4 forms: full address")
local mapped = string.rep("\0", 10) .. "\255\255\192\0\2\1"
eq(k.unmap_bin(mapped), "\192\0\2\1", "unmap_bin: mapped → 4 bytes")
eq(k.unmap_bin("\192\0\2\1"), "\192\0\2\1", "unmap_bin: IPv4 kept")
local v6 = "\32\1\13\184" .. string.rep("\0", 6) .. "\255\255\192\0\2\1"
eq(k.unmap_bin(v6), v6, "unmap_bin: a global address with ffff in it is kept")
eq(k.unmap_bin(nil), nil, "unmap_bin: no address")

-- remote(): the request's address in both forms, mapped addresses as IPv4
ngx.var = { remote_addr = "::ffff:192.0.2.1", binary_remote_addr = mapped }
local t, b = k.remote()
eq(t .. "|" .. #b, "192.0.2.1|4", "remote: mapped client as IPv4")
eq(b, "\192\0\2\1", "remote: binary IPv4")
ngx.var = { remote_addr = "2001:db8::1", binary_remote_addr = v6 }
t, b = k.remote()
eq(t .. "|" .. #b, "2001:db8::1|16", "remote: IPv6 unchanged")
ngx.var = { remote_addr = "unix:" }
t, b = k.remote()
eq(t .. "|" .. tostring(b), "unix:|nil", "remote: no binary address")
eq(k.client(nil), "", "no address")

local p = k.v6_prefix
eq(p("2001:db8::a:b:c:d", 3), "2001:0db8:0000", "compressed in the middle")
eq(p("2001:db8:0:0:a::", 3), "2001:0db8:0000", "same /48, other spelling")
eq(p("2001:DB8:0:0:a::", 4), "2001:0db8:0000:0000", "upper case, /64")
eq(p("2001:db8:1:2:3:4:5:6", 4), "2001:0db8:0001:0002", "full form")
eq(p("::1", 3), "0000:0000:0000", "loopback")
eq(p("fe80::", 4), "fe80:0000:0000:0000", "trailing ::")
eq(p("::ffff:192.0.2.1", 3), nil, "embedded IPv4 is not handled (see unmap)")
eq(p("1:2:3:4:5:6:7", 3), nil, "too few groups")
eq(p("1::2::3", 3), nil, "two ::")

-- Edge cases of the hand-written parser. The expected values come from reading v6_prefix;
-- if one of these ever fails, the parser changed, not the test.
eq(p("::", 4), "0000:0000:0000:0000", "all-zero address")
eq(p("::1:2:3:4:5:6:7", 4), "0000:0001:0002:0003", ":: stands for a single group")
eq(p("1:2:3:4::5:6:7:8", 4), nil, ":: must stand for at least one group")
eq(p("1:2:3:4:5:6:7:8:9", 4), nil, "nine groups")
eq(p(":1:2:3:4:5:6:7", 4), nil, "single leading colon")
eq(p("12345::1", 4), nil, "group longer than four digits")
eq(p("2001:db8::g", 4), nil, "not hex")
eq(p("fe80::1%eth0", 4), nil, "zone ID is not handled")
eq(k.client("fe80::1%eth0"), "fe80::1%eth0", "unreadable address kept as is")
eq(p("2001:db8:1:2:3:4:5:6", 8), "2001:0db8:0001:0002:0003:0004:0005:0006", "all eight groups")
eq(k.client(""), "", "empty address")

-- Round trip with corvus-control: the keys it pushes for each address (see
-- control/internal/autoban/key_test.go, same file)
local rows = 0
for line in io.lines("gateway/test/testdata/clientkeys.tsv") do
  local addr, key = line:match("^([^#\t][^\t]*)\t(.+)$")
  if addr then
    eq(k.client(addr), key, "same key as corvus-control: " .. addr)
    rows = rows + 1
  end
end
eq(rows > 5, true, "round-trip table read")

T.done("ipkey_test")
