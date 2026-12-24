// Command kronk-tick is the Windows GUI-subsystem entry point for Task Scheduler.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func main() {
	launcher, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}

	// Only run the CLI shipped alongside this launcher, regardless of PATH.
	tick := exec.Command(filepath.Join(filepath.Dir(launcher), "kronk.exe"), "tick")
	tick.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if err := tick.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		os.Exit(1)
	}
}
