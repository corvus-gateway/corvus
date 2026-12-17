package gateway

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Worker processes of the previous configuration after a reload.
//
// On SIGHUP the nginx master starts workers with the new configuration, sleeps 100 ms
// and only then tells the old workers to shut down. Until an old worker handles that
// message it keeps accepting connections on the listening sockets all workers share, and
// serves them with the old configuration. /version answered by a new worker therefore
// does not mean the old configuration is gone: right after it, a request may still reach
// an old worker (an IP list just changed, a rule still allowing what it should block).
//
// A worker that handles the shutdown message sets its title to "worker process is
// shutting down" and, in the same step, closes its listening sockets and idle keep-alive
// connections; it finishes requests already in progress (up to worker_shutdown_timeout)
// but accepts no new connections. So Reload notes the master's workers before the signal
// and WaitActive also waits until each of them shows that title or has exited. Exited
// workers are not waited for: long-lived connections (WebSockets, streams) may keep a
// shutting-down worker alive for minutes.
//
// The processes are read from procfs (Linux; corvus-control and openresty run in the same
// container, the master is its child). Where it cannot be read nothing is noted and
// WaitActive only waits for /version, as before.

// procWorker identifies a worker process; start (field 22 of /proc/<pid>/stat) tells a
// reused PID apart.
type procWorker struct {
	pid   int
	start string
}

// procStat holds the fields of /proc/<pid>/stat that are needed.
type procStat struct {
	state byte
	ppid  int
	start string
}

// readProcStat parses /proc/<pid>/stat. The command name (field 2) is in parentheses
// and may contain spaces and parentheses: the fields after it follow the last ")".
func readProcStat(root string, pid int) (procStat, error) {
	b, err := os.ReadFile(filepath.Join(root, strconv.Itoa(pid), "stat"))
	if err != nil {
		return procStat{}, err
	}
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return procStat{}, fmt.Errorf("malformed stat of process %d", pid)
	}
	f := strings.Fields(string(b[i+1:])) // f[0] = field 3 (state)
	if len(f) < 20 || len(f[0]) != 1 {
		return procStat{}, fmt.Errorf("malformed stat of process %d", pid)
	}
	ppid, err := strconv.Atoi(f[1])
	if err != nil {
		return procStat{}, fmt.Errorf("malformed stat of process %d", pid)
	}
	return procStat{state: f[0][0], ppid: ppid, start: f[19]}, nil
}

// readTitle returns the command line of a process (nginx overwrites it with its process
// title, for example "nginx: worker process"), NUL bytes as spaces.
func readTitle(root string, pid int) (string, error) {
	b, err := os.ReadFile(filepath.Join(root, strconv.Itoa(pid), "cmdline"))
	if err != nil {
		return "", err
	}
	return string(bytes.ReplaceAll(b, []byte{0}, []byte{' '})), nil
}

const shuttingDown = "worker process is shutting down"

// gone reports whether state is that of an exited process (zombie or dead).
func gone(state byte) bool { return state == 'Z' || state == 'X' || state == 'x' }

// acceptingWorkers lists the worker processes of master that still accept connections:
// children titled "worker process" that are not shutting down. A child still showing the
// master's title was just forked and has not set its own yet (a worker of a reload in
// progress): it counts too. Cache manager and loader processes accept none and are left
// out. An error means procfs cannot be read.
func acceptingWorkers(root string, master int) ([]procWorker, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []procWorker
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		st, err := readProcStat(root, pid)
		if err != nil || st.ppid != master || gone(st.state) {
			continue // exited meanwhile, or not a child of the master
		}
		title, err := readTitle(root, pid)
		if err != nil || strings.Contains(title, shuttingDown) ||
			!strings.Contains(title, "worker process") && !strings.Contains(title, "master process") {
			continue
		}
		out = append(out, procWorker{pid: pid, start: st.start})
	}
	return out, nil
}

// stillAccepting reports whether worker w may still accept connections: it runs (the
// same process, not a reused PID) and has not started shutting down.
func stillAccepting(root string, w procWorker) bool {
	st, err := readProcStat(root, w.pid)
	if err != nil || st.start != w.start || gone(st.state) {
		return false
	}
	title, err := readTitle(root, w.pid)
	if err != nil {
		return false // exited between the two reads
	}
	return !strings.Contains(title, shuttingDown)
}

// workerPoll is how often waitWorkersShutDown looks at the old workers.
var workerPoll = 10 * time.Millisecond

// waitWorkersShutDown waits until none of workers accepts connections any more, or
// until deadline (an error naming the workers that still do).
func waitWorkersShutDown(ctx context.Context, root string, workers []procWorker, deadline time.Time) error {
	left := workers
	for {
		var still []procWorker
		for _, w := range left {
			if stillAccepting(root, w) {
				still = append(still, w)
			}
		}
		if len(still) == 0 {
			return nil
		}
		left = still
		if time.Now().After(deadline) {
			pids := make([]string, len(left))
			for i, w := range left {
				pids[i] = strconv.Itoa(w.pid)
			}
			return fmt.Errorf("worker processes of the previous configuration (pid %s) still accept connections", strings.Join(pids, ", "))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(workerPoll):
		}
	}
}
