-- Client keys: IPv4 address, IPv6 /64 (automatic bans, per-client limits), and the IPv6
-- network prefixes behind them (also the access queue's token binding, /48).
package.path = "gateway/lua/?.lua;gateway/test/?.lua;" .. package.path
local T = require("stub")
local eq = T.eq
local k = require("corvus.ipkey")

eq(k.client("192.0.2.7"), "192.0.2.7", "IPv4 as is")
eq(k.client("2001:db8:1:2:aaaa::1"), "2001:0db8:0001:0002", "IPv6 /64")
eq(k.client("2001:DB8:1:2:bbbb:cccc:dddd:eeee"), "2001:0db8:0001:0002", "same /64, other address")
eq(k.client("::ffff:192.0.2.1"), "::ffff:192.0.2.1", "unparsed form kept")
eq(k.client(nil), "", "no address")

local p = k.v6_prefix
eq(p("2001:db8::a:b:c:d", 3), "2001:0db8:0000", "compressed in the middle")
eq(p("2001:db8:0:0:a::", 3), "2001:0db8:0000", "same /48, other spelling")
eq(p("2001:DB8:0:0:a::", 4), "2001:0db8:0000:0000", "upper case, /64")
eq(p("2001:db8:1:2:3:4:5:6", 4), "2001:0db8:0001:0002", "full form")
eq(p("::1", 3), "0000:0000:0000", "loopback")
eq(p("fe80::", 4), "fe80:0000:0000:0000", "trailing ::")
eq(p("::ffff:192.0.2.1", 3), nil, "embedded IPv4 is not handled")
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

T.done("ipkey_test")
