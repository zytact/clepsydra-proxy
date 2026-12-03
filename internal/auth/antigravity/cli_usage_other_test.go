//go:build !windows

package antigravity

import (
	"os"
	"path/filepath"
	"testing"
)

func writeExecutable(t *testing.T, path string) {
	t.Helper()
	if errMkdir := os.MkdirAll(filepath.Dir(path), 0o755); errMkdir != nil {
		t.Fatal(errMkdir)
	}
	if errWrite := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); errWrite != nil {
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
	writeExecutable(t, installed)
	if got, errFind := findAgy(); errFind != nil || got != installed {
		t.Fatalf("findAgy() = %q, %v; want the default install path %q", got, errFind, installed)
	}

	onPath := filepath.Join(pathDir, "agy")
	writeExecutable(t, onPath)
	if got, errFind := findAgy(); errFind != nil || got != onPath {
		t.Fatalf("findAgy() = %q, %v; want PATH to win with %q", got, errFind, onPath)
	}
}
