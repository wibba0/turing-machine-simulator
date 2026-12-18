//go:build darwin || linux || freebsd || openbsd || netbsd

package main

import (
	"os"
	"os/exec"
	"strings"
)

// enableRaw switches the controlling terminal to non-canonical, no-echo mode
// using the system stty tool (present on every macOS and Linux install), so
// the program needs no third-party packages. It fails, and the caller falls
// back to line mode, when stdin is not a terminal.
func enableRaw() (restore func(), ok bool) {
	saved, err := stty("-g")
	if err != nil {
		return nil, false
	}
	state := strings.TrimSpace(saved)
	// -icanon: deliver bytes without waiting for Enter
	// -echo:   do not print the keys pressed
	// -isig:   deliver Ctrl+C as a key, so the program can restore the terminal and exit cleanly
	if _, err := stty("-icanon", "-echo", "-isig", "min", "1", "time", "0"); err != nil {
		return nil, false
	}
	return func() { stty(state) }, true
}

func stty(args ...string) (string, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = os.Stdin
	out, err := cmd.Output()
	return string(out), err
}
