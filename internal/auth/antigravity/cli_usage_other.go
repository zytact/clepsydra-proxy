//go:build !windows

package antigravity

import (
	"os"
	"os/exec"
	"path/filepath"
)

func defaultAgyPath() (string, bool) {
	home, errHome := os.UserHomeDir()
	if errHome != nil {
		return "", false
	}
	return filepath.Join(home, ".local", "bin", "agy"), true
}

func hideConsoleWindow(*exec.Cmd) {}
