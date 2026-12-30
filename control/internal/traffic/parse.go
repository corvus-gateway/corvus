package traffic

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The gateway's access log format (log_format corvus_log in nginx.conf.tmpl): one line of
// tab-separated fields after the version tag "c1", every value escaped by nginx with
// escape=json (so a value never contains a raw tab or newline). It is parsed without
// reflection; the older JSON format (log_format corvus_json) is still accepted, e.g. from
// a gateway that still runs the previous configuration during an upgrade.
//
//	c1 \t $msec \t $corvus_host \t $request_method \t $status \t $body_bytes_sent \t
//	$request_time \t $remote_addr \t $corvus_wr \t $corvus_exploit_log (attack pattern) \t $limit_req_status \t
//	$corvus_rule \t $corvus_cc \t $corvus_body \t $corvus_ban \t $uri \t $http_user_agent \t
//	$corvus_ref \t $arg_utm_source \t $arg_utm_medium \t $arg_utm_campaign
//	[ \t <appended fields, registry below> ]
//
// The four fields after the User-Agent (traffic sources, see source.go) were added in
// 1.6.0; records without them (an older configuration still running during an upgrade)
// or cut short in them are accepted (see minFields).
// Proxy hosts send the same records from Lua (gateway/lua/corvus/accesslog.lua), several
// per datagram.
//
// Registry of appended fields. A new field is only ever appended after the last one, in
// both log_format corvus_log and accesslog.lua (record), never inserted between
// existing fields; the tag "c1" changes only when an existing field is removed or changes
// meaning. A control plane ignores fields it does not know (every field is split, extras
// are dropped), so a gateway configuration newer than the control plane loses nothing it
// knew before. TestLogFieldRegistry checks the template, accesslog.lua and this list.
//
//	#1 $request_id   32 hex digits, the reference on block and challenge pages (1.11.0, ADR-010)
//	#2 $corvus_exc   security exceptions and skip rules used: "<flags>:<entries>" (1.11.0, ADR-010)
//	#3 $corvus_bot   verified-bot verdict "<v|f|u|p>:<bot id>" (1.11.0, ADR-011); anything after
//	                 a "|" is reserved (ADR-011 M2: score and signals) and ignored
//	#4 $corvus_why   the check that decided a refused or challenged request, e.g. "exploits:sqli",
//	                 "body:php-object@header", "rule:7" (1.12.0, ADR-010 M2). Escaped like the
//	                 client values (log_format: the bounded map $corvus_log_why; accesslog.lua
//	                 appends it after $corvus_bot), at most 160 bytes: later versions may
//	                 name a client-chosen argument after the "@". A value that is longer or not
//	                 in the form is dropped (whyField).
//	#5 $corvus_det   (reserved, ADR-009)
//
// No client value can push a record over the 64 KiB read buffer: every client-chosen field
// is bounded (see nginx.conf.tmpl), so the appended fields are never cut off in practice
// (TestMaxRecordLength).
const logTag = "c1\t"

const (
	logFields = 25 // including the tag: the fields this version reads
	// Fields after the tag up to and including $uri. The ones after it (User-Agent,
	// referrer origin, UTM values, appended fields) are optional: missing in records of a
	// configuration before 1.6.0, and missing or cut short when a datagram was longer than
	// the receive buffer (the cut falls into the last fields; nginx bounds them, see
	// nginx.conf.tmpl). Such a record is kept with what it has, so an oversized value
	// cannot hide a request.
	minFields = 15
)

// LogFieldRegistry names the appended fields in order (see the registry above).
var LogFieldRegistry = []string{"$request_id", "$corvus_exc", "$corvus_bot", "$corvus_why"}

// MaxWhy bounds the deciding-check field ($corvus_why, registry #4).
const MaxWhy = 160

var syslogSep = []byte(": ")

// parseDatagram calls fn for every record in a datagram: an nginx syslog message
// ("<pri>timestamp tag: <record>") or bare records separated by newlines. It returns
// the number of records that could not be parsed.
func parseDatagram(msg []byte, fn func(*Record)) (bad int) {
	if len(msg) > 0 && msg[0] == '<' {
		// syslog header: the record follows the first ": " (the tag has no spaces)
		if i := bytes.Index(msg, syslogSep); i >= 0 {
			msg = msg[i+2:]
		}
	}
	for len(msg) > 0 {
		line := msg
		if i := bytes.IndexByte(msg, '\n'); i >= 0 {
			line, msg = msg[:i], msg[i+1:]
		} else {
			msg = nil
		}
		if len(line) == 0 {
			continue
		}
		var r Record
		if !parseRecord(line, &r) {
			bad++
			continue
		}
		fn(&r)
	}
	return bad
}

// parseRecord parses one record in the tab-separated format, or JSON (older format).
func parseRecord(line []byte, r *Record) bool {
	if bytes.HasPrefix(line, []byte(logTag)) {
		return parseTSV(line[len(logTag):], r)
	}
	if i := bytes.IndexByte(line, '{'); i >= 0 {
		return json.Unmarshal(line[i:], r) == nil
	}
	return false
}

func parseTSV(b []byte, r *Record) bool {
	return parseTSVWith(b, r, nil)
}

func parseTSVWith(b []byte, r *Record, hosts map[string]*series) bool {
	// the last field may end in "\r" (syslog adds nothing after it)
	b = bytes.TrimRight(b, "\r")
	// Every field is split: fields appended by a newer configuration are dropped, never
	// read as part of the last field this version knows.
	var f [logFields - 1][]byte
	n := 0
	for n < len(f) {
		i := bytes.IndexByte(b, '\t')
		if i < 0 {
			f[n] = b
			n++
			break
		}
		f[n], b = b[:i], b[i+1:]
		n++
	}
	if n < minFields {
		return false
	}
	var err error
	if r.T, err = parseFloat(f[0]); err != nil {
		return false
	}
	if hosts != nil && len(f[1]) > 0 && bytes.IndexByte(f[1], '\\') < 0 && isASCII(f[1]) {
		if hs := hosts[string(f[1])]; hs != nil && hs.name != "" {
			r.H = hs.name
		} else {
			r.H = string(f[1])
		}
	} else {
		r.H = unescape(f[1])
	}
	r.M = unescapeMethod(f[2])
	s, ok := parseInt(f[3])
	if !ok {
		return false
	}
	r.S = s
	if len(f[4]) > 0 {
		v, ok := parseInt64(f[4])
		if !ok {
			return false
		}
		r.B = v
	}
	if r.RT, err = parseFloat(f[5]); err != nil {
		return false
	}
	r.IP = unescape(f[6])
	if len(f[7]) == 1 && f[7][0] == '-' {
		r.WR = "-"
	} else {
		r.WR = unescape(f[7])
	}
	r.X = unescape(f[8])
	r.RL = unescape(f[9])
	r.R = unescape(f[10])
	r.CC = unescape(f[11])
	r.BD = unescape(f[12])
	r.BN = unescape(f[13])
	if len(f[14]) == 1 && f[14][0] == '/' {
		r.U = "/"
	} else {
		r.U = unescape(f[14])
	}
	r.UA = unescape(f[15])
	r.RF = unescape(f[16])
	r.US = unescape(f[17])
	r.UM = unescape(f[18])
	r.UC = unescape(f[19])
	r.RID = requestID(f[20])
	r.EXC = unescape(f[21])
	r.BOT = botField(f[22])
	r.WHY = whyField(unescape(f[23]))
	if n > 23 && len(f[23]) == 0 && r.X != "" && !strings.HasPrefix(r.X, ExploitExemptPrefix) {
		// A gateway that logs $corvus_why (1.12.0) sets it whenever an attack pattern
		// refuses a request: with it empty, the detection was logged only and any 403 came
		// from the backend. Records before 1.12.0 lack the field and are explained from
		// the status (exceptions.View.Deciding).
		r.WHY = WhyNone
	}
	return true
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

func unescapeMethod(b []byte) string {
	switch len(b) {
	case 3:
		if b[0] == 'G' && b[1] == 'E' && b[2] == 'T' {
			return "GET"
		}
		if b[0] == 'P' && b[1] == 'U' && b[2] == 'T' {
			return "PUT"
		}
	case 4:
		if b[0] == 'P' && b[1] == 'O' && b[2] == 'S' && b[3] == 'T' {
			return "POST"
		}
		if b[0] == 'H' && b[1] == 'E' && b[2] == 'A' && b[3] == 'D' {
			return "HEAD"
		}
	case 5:
		if b[0] == 'P' && b[1] == 'A' && b[2] == 'T' && b[3] == 'C' && b[4] == 'H' {
			return "PATCH"
		}
	case 6:
		if string(b) == "DELETE" {
			return "DELETE"
		}
	case 7:
		if string(b) == "OPTIONS" {
			return "OPTIONS"
		}
	}
	return unescape(b)
}

func parseInt(b []byte) (int, bool) {
	if len(b) == 0 || len(b) > 9 {
		v, err := strconv.Atoi(string(b))
		return v, err == nil
	}
	v := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			n, err := strconv.Atoi(string(b))
			return n, err == nil
		}
		v = v*10 + int(c-'0')
	}
	return v, true
}

func parseInt64(b []byte) (int64, bool) {
	if len(b) == 0 || len(b) > 18 {
		v, err := strconv.ParseInt(string(b), 10, 64)
		return v, err == nil
	}
	var v int64
	for _, c := range b {
		if c < '0' || c > '9' {
			n, err := strconv.ParseInt(string(b), 10, 64)
			return n, err == nil
		}
		v = v*10 + int64(c-'0')
	}
	return v, true
}

// WhyNone is the deciding-check field of a record whose gateway logs $corvus_why but
// left it empty although the record names an attack pattern: Corvus did not refuse the
// request. Only such records carry it (the field stays empty otherwise, as in records
// before 1.12.0).
const WhyNone = "-"

// whyField keeps the deciding-check field ($corvus_why) when it is in the form the
// gateway writes: "<check>" or "<check>@<where>", printable ASCII without spaces, quotes
// or backslashes, at most MaxWhy bytes. Anything else is dropped: the field is only
// shown and used to suggest an exception, never counted.
func whyField(v string) string {
	if v == "" || len(v) > MaxWhy {
		return ""
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c <= ' ' || c >= 0x7f || c == '"' || c == '\\' || c == '<' || c == '>' {
			return ""
		}
	}
	return v
}

// botField keeps the verdict part of $corvus_bot ("<v|f|u|p>:<bot id>"): what follows a
// "|" is reserved for later versions, and anything not in this form is dropped.
func botField(b []byte) string {
	if i := bytes.IndexByte(b, '|'); i >= 0 {
		b = b[:i]
	}
	if len(b) < 3 || len(b) > 34 || b[1] != ':' || bytes.IndexByte([]byte("vfup"), b[0]) < 0 {
		return ""
	}
	for _, c := range b[2:] {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return ""
		}
	}
	return string(b)
}

// requestID keeps a request id only in the form nginx writes it (32 lowercase hex digits).
func requestID(b []byte) string {
	if len(b) != 32 {
		return ""
	}
	for _, c := range b {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return ""
		}
	}
	return string(b)
}

var pow10 = [10]float64{1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9}

func parseFloat(b []byte) (float64, error) {
	n := len(b)
	if n == 0 {
		return 0, nil
	}
	if n <= 18 {
		var ip, fp int64
		digits := 0
		frac := 0
		dot := false
		ok := true
		for i := 0; i < n; i++ {
			c := b[i]
			if c >= '0' && c <= '9' {
				digits++
				if dot {
					if frac >= 9 {
						ok = false
						break
					}
					fp = fp*10 + int64(c-'0')
					frac++
				} else {
					ip = ip*10 + int64(c-'0')
				}
			} else if c == '.' && !dot {
				dot = true
			} else {
				ok = false
				break
			}
		}
		if ok && digits > 0 {
			if frac == 0 {
				return float64(ip), nil
			}
			return float64(ip) + float64(fp)/pow10[frac], nil
		}
	}
	return strconv.ParseFloat(string(b), 64)
}

// unescape reverses nginx's escape=json: \" \\ \n \r \t \b \f and \u00XX. Other bytes
// are copied; invalid UTF-8 is replaced (as encoding/json does).
func unescape(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	hasEscape := false
	nonASCII := false
	for _, c := range b {
		if c == '\\' {
			hasEscape = true
			break
		}
		if c >= 0x80 {
			nonASCII = true
		}
	}
	if !hasEscape {
		if !nonASCII || utf8.Valid(b) {
			return string(b)
		}
		return string(bytes.ToValidUTF8(b, []byte("�")))
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		c := b[i]
		if c != '\\' || i+1 >= len(b) {
			out = append(out, c)
			continue
		}
		i++
		switch b[i] {
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'u':
			if i+4 < len(b) {
				if v, err := strconv.ParseUint(string(b[i+1:i+5]), 16, 16); err == nil {
					out = utf8.AppendRune(out, rune(v))
					i += 4
					continue
				}
			}
			out = append(out, '\\', 'u')
		default: // \" \\ \/ and anything unexpected: the character itself
			out = append(out, b[i])
		}
	}
	if !utf8.Valid(out) {
		out = bytes.ToValidUTF8(out, []byte("�"))
	}
	return string(out)
}
