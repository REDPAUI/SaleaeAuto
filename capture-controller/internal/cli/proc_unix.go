//go:build !windows

package cli

import (
	"os/exec"
	"syscall"
)

// configureDetached puts the service in a new session so it survives the
// launching shell.
func configureDetached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
