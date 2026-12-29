//go:build !unix

package app

import "os/exec"

// The optional Python helper requires Unix (fcntl).
func whisperProcessGroup(_ *exec.Cmd) {}
