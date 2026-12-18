package gateway

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Gateway that outlives a corvus-control crash.
//
// In the container a small supervisor is PID 1 (cmd/corvus-control/supervisor_linux.go).
// It runs corvus-control as its child, which starts openresty as before. When
// corvus-control dies unexpectedly (a panic, the OOM killer) openresty is re-parented to
// the supervisor and keeps serving with its shared memory (bans, counters, sessions)
// intact; the supervisor starts corvus-control again, which adopts the running master
// (Adopt) instead of starting a second one. The gateway's stderr goes to a pipe the
// supervisor holds (Stderr), so a crash of corvus-control does not leave openresty
// writing into a closed pipe; the supervisor copies it to the container log and passes
// it on to the current corvus-control (FeedLog).

// FindAdoptable returns the pid of a running gateway master that corvus-control can
// adopt, or 0: the process named in pidFile (nginx's pid directive) runs, is a child of
// parent (the supervisor) and runs bin. root is the procfs mount ("/proc").
func FindAdoptable(root, pidFile, bin string, parent int) int {
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 1 || pid == parent {
		return 0
	}
	st, err := readProcStat(root, pid)
	if err != nil || st.ppid != parent || gone(st.state) {
		return 0
	}
	if !sameExecutable(root, pid, bin) {
		return 0
	}
	return pid
}

// sameExecutable reports whether process pid runs the program bin (symbolic links
// resolved: /usr/local/openresty/bin/openresty points to nginx/sbin/nginx).
func sameExecutable(root string, pid int, bin string) bool {
	exe, err := os.Readlink(filepath.Join(root, strconv.Itoa(pid), "exe"))
	if err != nil {
		return false
	}
	want, err := filepath.EvalSymlinks(bin)
	if err != nil {
		want = bin
	}
	return strings.TrimSuffix(exe, " (deleted)") == want
}

// FeedLog makes r (the gateway's stderr as passed on by the supervisor) the source of
// the kept serious lines and upstream failures, instead of the stderr of a process
// started here. The lines are not written out again: the supervisor already logged them.
func (o *OpenResty) FeedLog(r io.Reader) {
	o.mu.Lock()
	l := newErrLog(io.Discard)
	o.errs = l
	o.mu.Unlock()
	go func() { _, _ = io.Copy(l, r) }()
}

// adoptPoll is how often an adopted gateway is checked for having exited (it is not a
// child of corvus-control, so there is no wait status).
var adoptPoll = 500 * time.Millisecond

// Adopt takes over a running gateway master that corvus-control did not start (see
// FindAdoptable): Reload, Stop, Status and Supervise then work with it as with a started
// one. Its exit is noticed by polling procfs.
func (o *OpenResty) Adopt(pid int) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.running {
		return errors.New("gateway already started")
	}
	st, err := readProcStat(o.proc(), pid)
	if err != nil {
		return err
	}
	if gone(st.state) {
		return errors.New("gateway process has exited")
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if o.errs == nil {
		o.errs = newErrLog(os.Stderr)
	}
	o.cmd, o.process, o.pid = nil, p, pid
	o.started = procStartTime(o.proc(), st.start)
	o.version = confVersion(o.CurrentConf)
	o.running = true
	o.exitErr = nil
	o.oldWorkers, o.unwaited = nil, false
	exited := make(chan struct{})
	o.exited = exited
	go o.watchAdopted(pid, st.start, exited)
	slog.Info("gateway adopted: it kept running while corvus-control restarted", "pid", pid, "conf", o.CurrentConf)
	return nil
}

// watchAdopted closes exited once the adopted process pid (start time start) is gone.
func (o *OpenResty) watchAdopted(pid int, start string, exited chan struct{}) {
	for {
		time.Sleep(adoptPoll)
		st, err := readProcStat(o.proc(), pid)
		if err != nil || st.start != start || gone(st.state) {
			break
		}
	}
	o.mu.Lock()
	o.running, o.exitErr = false, nil
	o.mu.Unlock()
	close(exited)
}

// procStartTime converts the start time of a process (field 22 of /proc/<pid>/stat, in
// clock ticks after boot; USER_HZ is 100 on Linux) to wall-clock time. Now when it
// cannot be read.
func procStartTime(root, ticks string) time.Time {
	t, err := strconv.ParseInt(ticks, 10, 64)
	if err != nil {
		return time.Now()
	}
	b, err := os.ReadFile(filepath.Join(root, "stat"))
	if err != nil {
		return time.Now()
	}
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "btime" {
			if boot, err := strconv.ParseInt(f[1], 10, 64); err == nil {
				at := time.Unix(boot, 0).Add(time.Duration(t) * time.Second / 100)
				if at.After(time.Now()) {
					return time.Now()
				}
				return at
			}
		}
	}
	return time.Now()
}
