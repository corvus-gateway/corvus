package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeProc is a procfs stand-in: one directory per process with stat and cmdline.
type fakeProc struct {
	t    *testing.T
	root string
}

func newFakeProc(t *testing.T) *fakeProc {
	t.Helper()
	return &fakeProc{t: t, root: t.TempDir()}
}

// set writes process pid (state, parent, start time) titled title, the way the kernel
// shows it: the command name in parentheses, the command line NUL-separated.
func (p *fakeProc) set(pid int, comm string, state byte, ppid int, start int, title string) {
	p.t.Helper()
	dir := filepath.Join(p.root, strconv.Itoa(pid))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		p.t.Fatal(err)
	}
	// fields 3..22 (state, ppid, pgrp, session, tty_nr, tpgid, flags, minflt, cminflt,
	// majflt, cmajflt, utime, stime, cutime, cstime, priority, nice, num_threads,
	// itrealvalue, starttime) and a few more
	stat := strconv.Itoa(pid) + " (" + comm + ") " + string(state) + " " + strconv.Itoa(ppid) +
		" 1 1 0 -1 4194624 10 0 0 0 1 2 0 0 20 0 1 0 " + strconv.Itoa(start) + " 1000 200 18446744073709551615\n"
	p.write(filepath.Join(dir, "stat"), stat)
	p.write(filepath.Join(dir, "cmdline"), strings.ReplaceAll(title, " ", "\x00")+"\x00")
}

func (p *fakeProc) title(pid int, title string) {
	p.t.Helper()
	p.write(filepath.Join(p.root, strconv.Itoa(pid), "cmdline"), title+"\x00")
}

func (p *fakeProc) remove(pid int) {
	p.t.Helper()
	if err := os.RemoveAll(filepath.Join(p.root, strconv.Itoa(pid))); err != nil {
		p.t.Fatal(err)
	}
}

func (p *fakeProc) write(name, content string) {
	p.t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		p.t.Fatal(err)
	}
	tmp := name + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		p.t.Fatal(err)
	}
	if err := os.Rename(tmp, name); err != nil { // the poller never reads a half-written file
		p.t.Fatal(err)
	}
}

const master = 40

// a master with workers of two generations, a cache manager and unrelated processes
func masterWithWorkers(t *testing.T) *fakeProc {
	p := newFakeProc(t)
	p.set(1, "corvus-control", 'S', 0, 100, "/usr/local/bin/corvus-control")
	p.set(master, "openresty", 'S', 1, 200, "nginx: master process /usr/local/openresty/bin/openresty -e stderr -c /data/nginx/current/nginx.conf -g daemon off;")
	p.set(41, "openresty", 'S', master, 300, "nginx: worker process")
	p.set(42, "openresty", 'R', master, 300, "nginx: worker process")
	p.set(43, "openresty", 'S', master, 250, "nginx: worker process is shutting down") // previous reload
	p.set(44, "openresty", 'Z', master, 250, "")                                       // exited, not reaped yet
	p.set(45, "openresty", 'S', master, 300, "nginx: cache manager process")
	p.set(46, "valkey-server", 'S', 1, 150, "valkey-server 127.0.0.1:6379")
	p.set(47, "weird) name (x", 'S', 1, 150, "nginx: worker process") // another master's worker
	p.write(filepath.Join(p.root, "self"), "")
	p.write(filepath.Join(p.root, "uptime"), "1.0 1.0\n")
	return p
}

func TestAcceptingWorkers(t *testing.T) {
	p := masterWithWorkers(t)
	ws, err := acceptingWorkers(p.root, master)
	if err != nil {
		t.Fatal(err)
	}
	want := []procWorker{{41, "300"}, {42, "300"}}
	if len(ws) != len(want) || ws[0] != want[0] || ws[1] != want[1] {
		t.Fatalf("accepting workers = %+v, want %+v", ws, want)
	}
	// a child forked a moment ago still shows the master's title: a worker of a reload
	// in progress, not yet titled
	p.set(48, "openresty", 'R', master, 400, "nginx: master process /usr/local/openresty/bin/openresty")
	ws, err = acceptingWorkers(p.root, master)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 3 || ws[2] != (procWorker{48, "400"}) {
		t.Fatalf("accepting workers with a fresh fork = %+v", ws)
	}
	if _, err := acceptingWorkers(filepath.Join(p.root, "missing"), master); err == nil {
		t.Fatal("an unreadable procfs must be reported")
	}
}

func TestReadProcStat(t *testing.T) {
	p := masterWithWorkers(t)
	st, err := readProcStat(p.root, 47)
	if err != nil {
		t.Fatal(err)
	}
	if st.state != 'S' || st.ppid != 1 || st.start != "150" {
		t.Fatalf("stat with parentheses in the name = %+v", st)
	}
	p.write(filepath.Join(p.root, "48", "stat"), "48 (x) S 40 1\n")
	if _, err := readProcStat(p.root, 48); err == nil {
		t.Fatal("truncated stat accepted")
	}
	p.write(filepath.Join(p.root, "48", "stat"), "48 x S 40")
	if _, err := readProcStat(p.root, 48); err == nil {
		t.Fatal("stat without a command name accepted")
	}
}

func TestStillAccepting(t *testing.T) {
	p := masterWithWorkers(t)
	w := procWorker{41, "300"}
	if !stillAccepting(p.root, w) {
		t.Fatal("running worker")
	}
	p.title(41, "nginx: worker process is shutting down")
	if stillAccepting(p.root, w) {
		t.Fatal("a shutting-down worker has closed its listening sockets")
	}
	p.set(41, "openresty", 'Z', master, 300, "")
	if stillAccepting(p.root, w) {
		t.Fatal("zombie")
	}
	p.remove(41)
	if stillAccepting(p.root, w) {
		t.Fatal("exited")
	}
	// the PID reused by a new worker (a later generation): not the one noted
	p.set(41, "openresty", 'S', master, 999, "nginx: worker process")
	if stillAccepting(p.root, w) {
		t.Fatal("reused PID taken for the old worker")
	}
}

func TestWaitWorkersShutDown(t *testing.T) {
	defer func(d time.Duration) { workerPoll = d }(workerPoll)
	workerPoll = time.Millisecond
	p := masterWithWorkers(t)
	ws := []procWorker{{41, "300"}, {42, "300"}}

	// the master signals the old workers a while after the new ones answer
	go func() {
		time.Sleep(30 * time.Millisecond)
		p.title(41, "nginx: worker process is shutting down")
		time.Sleep(30 * time.Millisecond)
		p.remove(42)
	}()
	start := time.Now()
	if err := waitWorkersShutDown(context.Background(), p.root, ws, time.Now().Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 60*time.Millisecond {
		t.Fatal("returned while old workers still accepted connections")
	}

	// bounded: a worker that never shuts down is reported, not waited for forever
	p.set(42, "openresty", 'S', master, 300, "nginx: worker process")
	err := waitWorkersShutDown(context.Background(), p.root, ws, time.Now().Add(20*time.Millisecond))
	if err == nil || !strings.Contains(err.Error(), "pid 42") || strings.Contains(err.Error(), "41") {
		t.Fatalf("timeout error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitWorkersShutDown(ctx, p.root, ws, time.Now().Add(time.Minute)); err != context.Canceled {
		t.Fatalf("cancelled wait = %v", err)
	}
}

// WaitActive returns only once the new version answers and the workers noted at the
// reload stopped accepting connections: the next request cannot reach the previous
// configuration (issue #978).
func TestWaitActiveWaitsForOldWorkers(t *testing.T) {
	defer func(d time.Duration) { workerPoll = d }(workerPoll)
	workerPoll = time.Millisecond
	p := masterWithWorkers(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("v000002")) // a new worker answers at once
	}))
	defer srv.Close()
	o := &OpenResty{StatusURL: srv.URL, running: true, procRoot: p.root}
	ws, err := acceptingWorkers(p.root, master) // what Reload notes before the signal
	if err != nil {
		t.Fatal(err)
	}
	o.oldWorkers = ws

	// closed before the titles change: WaitActive may return as soon as they have, so
	// signalling afterwards would race with it
	shutting := make(chan struct{})
	go func() {
		time.Sleep(100 * time.Millisecond) // the master's pause before it signals the old workers
		close(shutting)
		p.title(41, "nginx: worker process is shutting down")
		p.title(42, "nginx: worker process is shutting down")
	}()
	if err := o.WaitActive(context.Background(), "v000002", 5*time.Second); err != nil {
		t.Fatal(err)
	}
	select {
	case <-shutting:
	default:
		t.Fatal("WaitActive returned while workers of the previous configuration still accepted connections")
	}

	// an old worker that does not shut down within the timeout: reported (logged by
	// the deployer), not a NotAcceptedError
	p.set(42, "openresty", 'S', master, 300, "nginx: worker process")
	err = o.WaitActive(context.Background(), "v000002", 50*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "still accept connections") {
		t.Fatalf("stuck old worker = %v", err)
	}
	if _, ok := err.(*NotAcceptedError); ok {
		t.Fatal("the new configuration serves: not a rejected reload")
	}

	// without procfs nothing is noted: only /version is waited for
	o2 := &OpenResty{StatusURL: srv.URL, running: true, procRoot: filepath.Join(p.root, "missing")}
	if ws, err := acceptingWorkers(o2.proc(), master); err == nil || ws != nil {
		t.Fatalf("missing procfs = %v %v", ws, err)
	}
	if err := o2.WaitActive(context.Background(), "v000002", time.Second); err != nil {
		t.Fatal(err)
	}
}
