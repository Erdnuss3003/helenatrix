//go:build windows

package api

import (
	"fmt"
	"os"
	"os/exec"
)

func protectSFTPKey(path string) error {
	identity := os.Getenv("USERDOMAIN") + `\` + os.Getenv("USERNAME") + ":(F)"
	command := exec.Command("icacls.exe", path, "/inheritance:r", "/grant:r", identity, "*S-1-5-18:(F)", "*S-1-5-32-544:(F)")
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("restrict SFTP key ACL: %w: %s", err, output)
	}
	return nil
}
