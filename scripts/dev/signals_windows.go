//go:build windows

package main

import (
	"os"
	"syscall"
)

func sigZero() os.Signal { return syscall.SIGTERM } // Signal(0) tak didukung; alive() fallback ke healthz
func sigTerm() os.Signal { return syscall.SIGTERM } // di Windows Signal() gagal -> stop lanjut ke Kill()

func nullFile() *os.File {
	f, err := os.OpenFile("NUL", os.O_RDONLY, 0)
	if err != nil {
		return nil
	}
	return f
}
