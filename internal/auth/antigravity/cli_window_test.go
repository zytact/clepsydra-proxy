package antigravity

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	fakeAgyOutputEnv = "FAKE_AGY_PRINT_OUTPUT"
	fakeAgyExitEnv   = "FAKE_AGY_PRINT_EXIT"
	fakeAgyLogEnv    = "FAKE_AGY_LOG"
)

func TestMain(m *testing.M) {
	if logPath := os.Getenv(fakeAgyLogEnv); logPath != "" {
		os.Exit(runFakeAgy(logPath))
	}
	os.Exit(m.Run())
}

func runFakeAgy(logPath string) int {
	log, errOpen := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if errOpen != nil {
		return 2
	}
	defer func() { _ = log.Close() }()
	_, _ = fmt.Fprintln(log, strings.Join(os.Args[1:], " "))
	if len(os.Args) > 1 && (os.Args[1] == "--print" || os.Args[1] == "models") {
		fmt.Print(os.Getenv(fakeAgyOutputEnv))
		if os.Getenv(fakeAgyExitEnv) != "" {
			return 1
		}
	}
	return 0
}

func installFakeAgy(t *testing.T, output string, fails bool) string {
	t.Helper()
	dir := t.TempDir()
	name := "agy"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	self, errSelf := os.Executable()
	if errSelf != nil {
		t.Fatal(errSelf)
	}
	copyFile(t, self, filepath.Join(dir, name))
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("LOCALAPPDATA", dir)
	logPath := filepath.Join(dir, "calls.log")
	t.Setenv(fakeAgyLogEnv, logPath)
	t.Setenv(fakeAgyOutputEnv, output)
	exit := ""
	if fails {
		exit = "1"
	}
	t.Setenv(fakeAgyExitEnv, exit)
	return logPath
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	source, errOpen := os.Open(from)
	if errOpen != nil {
		t.Fatal(errOpen)
	}
	defer func() { _ = source.Close() }()
	target, errCreate := os.OpenFile(to, os.O_CREATE|os.O_WRONLY, 0o755)
	if errCreate != nil {
		t.Fatal(errCreate)
	}
	if _, errCopy := io.Copy(target, source); errCopy != nil {
		t.Fatal(errCopy)
	}
	if errClose := target.Close(); errClose != nil {
		t.Fatal(errClose)
	}
}

func fakeAgyCalls(t *testing.T, logPath string) []string {
	t.Helper()
	data, errRead := os.ReadFile(logPath)
	if errRead != nil {
		t.Fatal(errRead)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

const pingConversationID = "0b9d3f8e-4c1a-4f5e-9a51-2f0c6d7e8a90"

func TestStartCLIWindowPingsThenDeletesOnlyItsConversation(t *testing.T) {
	logPath := installFakeAgy(t, `{"conversation_id":"`+pingConversationID+`","status":"SUCCESS","response":"OK"}`, false)

	if errStart := StartCLIWindow(context.Background(), "gemini-4-neon-low"); errStart != nil {
		t.Fatal(errStart)
	}

	want := []string{
		"--print OK --model gemini-4-neon-low --print-timeout 60s --output-format json",
		"conversations clean --yes " + pingConversationID,
	}
	if got := fakeAgyCalls(t, logPath); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("agy calls = %q, want %q", got, want)
	}
}

func TestStartCLIWindowDeletesTheConversationOfAFailedPing(t *testing.T) {
	logPath := installFakeAgy(t, `{"conversation_id":"`+pingConversationID+`","status":"ERROR","error":"quota exhausted"}`, true)

	if errStart := StartCLIWindow(context.Background(), "gemini-4-neon-low"); errStart == nil {
		t.Fatal("StartCLIWindow succeeded on a failed ping")
	}

	if calls := fakeAgyCalls(t, logPath); len(calls) != 2 || calls[1] != "conversations clean --yes "+pingConversationID {
		t.Fatalf("agy calls = %q, want the ping and its cleanup", calls)
	}
}

func TestStartCLIWindowNeverPassesANonUUIDToClean(t *testing.T) {
	logPath := installFakeAgy(t, `{"conversation_id":"--older-than=0d","status":"SUCCESS"}`, false)

	if errStart := StartCLIWindow(context.Background(), "gemini-4-neon-low"); errStart == nil {
		t.Fatal("StartCLIWindow accepted a conversation id that is not a uuid")
	}

	if calls := fakeAgyCalls(t, logPath); len(calls) != 1 {
		t.Fatalf("agy calls = %q, want only the ping", calls)
	}
}

func TestListCLIModelsReadsTheIDOfEachListedModel(t *testing.T) {
	installFakeAgy(t, "Available models:\r\ngemini-4-neon-high\tGemini 4 Neon (High)\r\nclaude-opus-5-5-low\tClaude Opus 5.5 (Low)\r\n", false)

	models, errList := ListCLIModels(context.Background())
	if errList != nil {
		t.Fatal(errList)
	}
	if strings.Join(models, ",") != "gemini-4-neon-high,claude-opus-5-5-low" {
		t.Fatalf("models = %q", models)
	}
}

func TestListCLIModelsFailsWhenAgyListsNothing(t *testing.T) {
	installFakeAgy(t, "", false)

	if models, errList := ListCLIModels(context.Background()); errList == nil {
		t.Fatalf("ListCLIModels returned %q with no error for an empty listing", models)
	}
}
