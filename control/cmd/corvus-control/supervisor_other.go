//go:build !linux

package main

import "os"

// The supervisor (supervisor_linux.go) needs Linux: elsewhere corvus-control runs
// unsupervised, as it always did.

func superviseIfWanted([]string) (int, bool) { return 0, false }

func supervisedGateway() (statusKey, consoleKey string, stderr, log *os.File, ok bool) {
	return "", "", nil, nil, false
}
