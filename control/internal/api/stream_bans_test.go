package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"corvus/control/internal/npmimport"
)

// ignore_bans (ADR-008 M1): a new stream applies the bans unless the field says
// otherwise; an update without the field keeps the value; the NPM import (which builds
// streams without the field) applies them too.
func TestStreamIgnoreBansAPI(t *testing.T) {
	e := newFullEnv(t)
	m := e.must(201, "POST", "/api/streams", map[string]any{"incoming_port": 2222, "forward_host": "ssh", "forward_port": 22})
	s := objOf(t, m, "stream")
	if s["ignore_bans"] != false {
		t.Fatalf("new stream: %v", s)
	}
	sid := itoa(id(s))
	conf := func() string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(e.dir, "nginx", "current", "streams", sid+".conf"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if !strings.Contains(conf(), `require("corvus.stream").check(`+sid+`)`) {
		t.Fatalf("bans not checked:\n%s", conf())
	}
	m = e.must(200, "PUT", "/api/streams/"+sid, map[string]any{"incoming_port": 2222, "forward_host": "ssh", "forward_port": 22, "ignore_bans": true})
	if objOf(t, m, "stream")["ignore_bans"] != true || strings.Contains(conf(), "corvus.stream") {
		t.Fatalf("opt-out: %v\n%s", m, conf())
	}
	// omitted: unchanged
	m = e.must(200, "PUT", "/api/streams/"+sid, map[string]any{"incoming_port": 2222, "forward_host": "ssh", "forward_port": 2200})
	if objOf(t, m, "stream")["ignore_bans"] != true {
		t.Fatalf("omitted field changed the value: %v", m)
	}
	// the enable switch keeps it too
	m = e.must(200, "PATCH", "/api/streams/"+sid, map[string]any{"enabled": true})
	if objOf(t, m, "stream")["ignore_bans"] != true {
		t.Fatalf("toggle changed the value: %v", m)
	}
	m = e.must(201, "POST", "/api/streams", map[string]any{"incoming_port": 2223, "forward_host": "ssh", "forward_port": 22, "ignore_bans": true})
	if objOf(t, m, "stream")["ignore_bans"] != true {
		t.Fatalf("created opted out: %v", m)
	}

	// the list carries the refused connections per stream
	e.s.Traffic.NoteStreamBans([]byte(`{"written":`+itoa(time.Now().Unix())+`,"epoch":"e1","snapshot":"x.bin","ok":1,"ranges":3,"rejects":{"`+sid+`":4},"errors":0}`), time.Now(), time.Minute)
	code, list := e.callList("GET", "/api/streams")
	if code != 200 || len(list) != 2 {
		t.Fatalf("list: %d %v", code, list)
	}
	for _, x := range list {
		o := x.(map[string]any)
		want := float64(0)
		if itoa(int64(o["id"].(float64))) == sid {
			want = 4
		}
		if o["ban_rejects"] != want {
			t.Fatalf("ban_rejects: %v", o)
		}
	}

	x := npmStream(npmimport.Stream{IncomingPort: 25, ForwardHost: "mail", ForwardPort: 25, TCP: true, Enabled: true}, nil)
	if x.IgnoreBans {
		t.Fatal("NPM import skips bans")
	}
}

// The stream ban metrics appear once corvus-control reads the status file.
func TestStreamBanMetrics(t *testing.T) {
	e := newFullEnv(t)
	t.Cleanup(func() { tokenTouched.Range(func(k, _ any) bool { tokenTouched.Delete(k); return true }) })
	tok, _ := e.createToken("prom", "viewer", 0)
	w, _ := e.do("GET", "/metrics", nil, withBearer(tok))
	if strings.Contains(w.Body.String(), "corvus_stream_ban") {
		t.Fatal("stream ban metrics without a status reading")
	}
	now := time.Now()
	e.s.Traffic.NoteStreamBans([]byte(`{"written":`+itoa(now.Unix())+`,"epoch":"e1","snapshot":"x.bin","ok":1,"ranges":7,"rejects":{"3":5,"12":1},"errors":2}`), now, time.Minute)
	w, _ = e.do("GET", "/metrics", nil, withBearer(tok))
	types, samples := parseProm(t, w.Body.String())
	for name, typ := range map[string]string{"corvus_stream_ban_rejects_total": "counter", "corvus_stream_bans_snapshot_ok": "gauge",
		"corvus_stream_bans_entries": "gauge", "corvus_stream_ban_check_errors_total": "counter"} {
		if types[name] != typ {
			t.Errorf("%s: type %q", name, types[name])
		}
	}
	got := map[string]string{}
	for _, s := range samples {
		if strings.HasPrefix(s.name, "corvus_stream_ban") {
			got[s.name+"/"+s.labels["stream"]] = s.value
		}
	}
	want := map[string]string{"corvus_stream_ban_rejects_total/3": "5", "corvus_stream_ban_rejects_total/12": "1",
		"corvus_stream_bans_snapshot_ok/": "1", "corvus_stream_bans_entries/": "7", "corvus_stream_ban_check_errors_total/": "2"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q\n%s", k, got[k], v, grepLines(w.Body.String(), "stream_ban"))
		}
	}
	if len(got) != len(want) {
		t.Errorf("samples: %v", got)
	}
}
