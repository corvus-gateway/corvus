//go:build linux

package gateway

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The real procfs: a child titled like an nginx worker is found, and no longer counts
// once it exited.
func TestAcceptingWorkersRealProc(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("no sleep binary")
	}
	cmd := exec.Command(sleep, "30")
	cmd.Args[0] = "nginx: worker process" // the title nginx gives its workers
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	ws, err := acceptingWorkers("/proc", os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	var w *procWorker
	for i := range ws {
		if ws[i].pid == cmd.Process.Pid {
			w = &ws[i]
		}
	}
	if w == nil {
		t.Fatalf("worker %d not found in %+v", cmd.Process.Pid, ws)
	}
	if !stillAccepting("/proc", *w) {
		t.Fatal("running worker")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if stillAccepting("/proc", *w) {
		t.Fatal("exited worker")
	}
}

// Reload notes the master's accepting workers before it signals the master.
func TestReloadNotesOldWorkers(t *testing.T) {
	dir := t.TempDir()
	o := &OpenResty{Bin: writeScript(t, dir, "openresty", fakeOpenResty), CurrentConf: "/etc/corvus/current/nginx.conf"}
	p := newFakeProc(t)
	o.procRoot = p.root
	if err := o.Start(); err != nil {
		t.Fatal(err)
	}
	defer o.Stop(5 * time.Second)
	// the fake master records SIGHUP once it started
	waitFor(t, func() bool { b, _ := os.ReadFile(filepath.Join(dir, "args")); return len(b) > 0 })
	pid := o.cmd.Process.Pid
	p.set(pid, "openresty", 'S', 1, 200, "nginx: master process")
	p.set(pid+1, "openresty", 'S', pid, 300, "nginx: worker process")
	p.set(pid+2, "openresty", 'S', pid, 250, "nginx: worker process is shutting down")
	if err := o.Reload(); err != nil {
		t.Fatal(err)
	}
	o.mu.Lock()
	ws := o.oldWorkers
	o.mu.Unlock()
	if len(ws) != 1 || ws[0] != (procWorker{pid + 1, "300"}) {
		t.Fatalf("noted workers = %+v", ws)
	}
	waitFor(t, func() bool {
		b, _ := os.ReadFile(filepath.Join(dir, "hups"))
		return strings.Count(string(b), "hup") == 1
	})

	// without procfs the reload still goes ahead, noting nothing
	o.procRoot = filepath.Join(p.root, "missing")
	if err := o.Reload(); err != nil {
		t.Fatal(err)
	}
	o.mu.Lock()
	ws = o.oldWorkers
	o.mu.Unlock()
	if len(ws) != 0 {
		t.Fatalf("noted workers without procfs = %+v", ws)
	}
}
