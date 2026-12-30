package main

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps the black console window of the compiler from flashing up.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
