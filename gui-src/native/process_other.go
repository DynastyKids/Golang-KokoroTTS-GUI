//go:build !windows

package native

import "os/exec"

func hideProcess(c *exec.Cmd) {}
