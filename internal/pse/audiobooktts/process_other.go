//go:build !linux

package audiobooktts

import "os/exec"

func configureProcess(c *exec.Cmd) {}
func stopProcess(c *exec.Cmd)      { _ = c.Process.Kill() }
func killProcess(c *exec.Cmd)      { _ = c.Process.Kill() }
