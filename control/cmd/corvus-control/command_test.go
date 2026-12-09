package main

import (
	"bytes"
	"strings"
	"testing"
)

// command decides whether an argument is handled before main starts a control
// plane. Starting one for --help would remove the sockets of a running
// instance, so the stream and exit code matter as much as the text.
func TestCommand(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		handled bool
		code    int
		stdout  string
		stderr  string
	}{
		{args: nil, handled: false},
		{args: []string{"reset-admin", "--help"}, handled: false},
		{args: []string{"-h"}, handled: true, code: 0, stdout: "usage: corvus-control"},
		{args: []string{"--help"}, handled: true, code: 0, stdout: "usage: corvus-control"},
		{args: []string{"help"}, handled: true, code: 0, stdout: "usage: corvus-control"},
		{args: []string{"-v"}, handled: true, code: 0, stdout: "corvus-control " + version},
		{args: []string{"--version"}, handled: true, code: 0, stdout: "corvus-control " + version},
		{args: []string{"version"}, handled: true, code: 0, stdout: "corvus-control " + version},
		{args: []string{"reset-admn"}, handled: true, code: 2, stderr: "usage: corvus-control"},
		{args: []string{"--unknown"}, handled: true, code: 2, stderr: "usage: corvus-control"},
	} {
		t.Run(strings.Join(tc.args, "_"), func(t *testing.T) {
			var out, errOut bytes.Buffer
			code, handled := command(tc.args, &out, &errOut)
			if handled != tc.handled || code != tc.code {
				t.Fatalf("command(%v) = (%d, %v), want (%d, %v)", tc.args, code, handled, tc.code, tc.handled)
			}
			if got := out.String(); tc.stdout == "" && got != "" || tc.stdout != "" && !strings.Contains(got, tc.stdout) {
				t.Errorf("stdout = %q, want %q", got, tc.stdout)
			}
			if got := errOut.String(); tc.stderr == "" && got != "" || tc.stderr != "" && !strings.Contains(got, tc.stderr) {
				t.Errorf("stderr = %q, want %q", got, tc.stderr)
			}
		})
	}
}

func TestUsageListsCommands(t *testing.T) {
	var out bytes.Buffer
	command([]string{"--help"}, &out, &bytes.Buffer{})
	for _, want := range []string{"reset-admin", "version", "help", "environment", "Configuration page"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("usage does not mention %q: %q", want, out.String())
		}
	}
}
