//go:build !windows

package main

import (
	"os"
	"syscall"
)

func sigZero() os.Signal { return syscall.Signal(0) }
func sigTerm() os.Signal { return syscall.SIGTERM }

func nullFile() *os.File {
	f, err := os.OpenFile("/dev/null", os.O_RDONLY, 0)
	if err != nil {
		return nil
	}
	return f
}
