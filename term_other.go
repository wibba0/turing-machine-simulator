//go:build !(darwin || linux || freebsd || openbsd || netbsd)

package main

// enableRaw is not supported on this platform; the simulator uses line mode
// (type a command, then press Enter).
func enableRaw() (restore func(), ok bool) { return nil, false }
