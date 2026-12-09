package main

import (
	"fmt"
	"io"
)

const controlUsage = `usage: corvus-control [COMMAND]

Run Corvus itself when no command is given. Settings come from environment
variables; see the Configuration page of the docs.

Commands:
  reset-admin   give an administrator a new password
  version       print the running version
  help          print this message
`

// command handles the flags that must not start a control plane. handled is
// true for every argument it recognises, including unknown ones, so main can
// exit with code before run() is called.
func command(args []string, stdout, stderr io.Writer) (code int, handled bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, controlUsage)
		return 0, true
	case "-v", "--version", "version":
		fmt.Fprintf(stdout, "corvus-control %s\n", version)
		return 0, true
	case "reset-admin":
		return 0, false
	default:
		fmt.Fprint(stderr, controlUsage)
		return 2, true
	}
}
