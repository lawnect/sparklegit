//go:build !windows

package main

import "syscall"

func execRestart(execPath string, argv, envv []string) error {
	return syscall.Exec(execPath, argv, envv)
}
