//go:build !windows

package antigravity

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writeScript(t *testing.T, path string, script string) {
	t.Helper()
	if errMkdir := os.MkdirAll(filepath.Dir(path), 0o755); errMkdir != nil {
		t.Fatal(errMkdir)
	}
	if errWrite := os.WriteFile(path, []byte(script), 0o755); errWrite != nil {
		t.Fatal(errWrite)
	}
}

func TestFindAgy(t *testing.T) {
	home := t.TempDir()
	pathDir := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", pathDir)

	if _, errFind := findAgy(); errFind == nil {
		t.Fatal("findAgy found agy where none is installed")
	}

	installed := filepath.Join(home, ".local", "bin", "agy")
	writeScript(t, installed, "#!/bin/sh\n")
	if got, errFind := findAgy(); errFind != nil || got != installed {
		t.Fatalf("findAgy() = %q, %v; want the default install path %q", got, errFind, installed)
	}

	onPath := filepath.Join(pathDir, "agy")
	writeScript(t, onPath, "#!/bin/sh\n")
	if got, errFind := findAgy(); errFind != nil || got != onPath {
		t.Fatalf("findAgy() = %q, %v; want PATH to win with %q", got, errFind, onPath)
	}
}

func TestReadCLIUsageDisablesAgyAutoUpdate(t *testing.T) {
	pathDir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", pathDir)
	t.Setenv("AGY_CLI_DISABLE_AUTO_UPDATE", "1")
	writeScript(t, filepath.Join(pathDir, "agy"), `#!/bin/sh
[ "$AGY_CLI_DISABLE_AUTO_UPDATE" = true ] || { echo "auto-update enabled" >&2; exit 1; }
echo '{"command":{"data":{"groups":[{"name":"Gemini Models","buckets":[{"id":"gemini-5h","remaining_fraction":1}]}]}}}'
`)

	if _, errRead := ReadCLIUsage(context.Background()); errRead != nil {
		t.Fatal(errRead)
	}
}
