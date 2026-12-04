//go:build windows

package cli

import (
	"os/exec"
	"syscall"
)

// configureDetached starts the service in its own process group without a
// console window. DETACHED_PROCESS (0x8) keeps it alive when the launching
// terminal closes; CREATE_NEW_PROCESS_GROUP (0x200) isolates Ctrl+C.
func configureDetached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x00000008 | 0x00000200,
		HideWindow:    true,
	}
}
