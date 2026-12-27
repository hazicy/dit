//go:build !windows

package mihomo

import "os/exec"

func configureCmd(*exec.Cmd) {}
