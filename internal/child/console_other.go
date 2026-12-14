//go:build !windows

package child

import "os/exec"

func HideConsole(cmd *exec.Cmd) {}
