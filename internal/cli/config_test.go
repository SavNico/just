package cli

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
	"github.com/SavNico/just/internal/testutil"
)

var build = domain.CommandInfo{Title: "build", Command: "make", Description: "Build app", Directory: "/src"}
var testCmd = domain.CommandInfo{Title: "test", Command: "go test"}

func TestConfigConsumers(t *testing.T) {
	if testing.Short() {
		t.Skip("runs CLI subprocesses")
	}
	original := build
	original.Directory = ""
	path := testutil.SeedCommands(t, original)
	t.Setenv("JUST_TEST_CLI", "1")
	run := func(args ...string) *exec.Cmd {
		return exec.Command(os.Args[0], append([]string{"-test.run=^TestRunnerCLI$", "--"}, args...)...)
	}
	checkRunnerOutput(t, run("__complete"), 0, "build\tBuild app\n")
	checkRunnerOutput(t, run("-e", "missing"), 1, "Error: command 'missing' not found.\nRun 'just -l' to see all available commands.\n")
	testutil.CheckCommands(t, path, original)
	if err := storage.Save(path, domain.Config{}); err != nil {
		t.Fatal(err)
	}
	checkRunnerOutput(t, run("--list"), 0, "No commands registered yet.\n\n")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := run("__complete")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil || cmd.ProcessState.ExitCode() != 1 || len(out) != 0 || stderr.String() != "Error loading config: unexpected end of JSON input\n" || testutil.ReadFile(t, path) != "{" {
		t.Fatalf("completion: %v stdout=%q stderr=%q", err, out, stderr.String())
	}
}

func TestSearchConfigError(t *testing.T) {
	if testing.Short() {
		t.Skip("runs CLI subprocesses")
	}
	path := testutil.SeedCommands(t, build)
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JUST_TEST_CLI", "1")
	for _, flag := range []string{"-s", "--search"} {
		t.Run(flag, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestRunnerCLI$", "--", flag)
			checkRunnerOutput(t, cmd, 1, "Error starting TUI: unexpected end of JSON input\n")
			if testutil.ReadFile(t, path) != "{" {
				t.Fatal("search changed invalid config")
			}
		})
	}
}

func TestDeleteCLI(t *testing.T) {
	if testing.Short() {
		t.Skip("runs CLI subprocess")
	}
	for _, flag := range []string{"-d", "--delete"} {
		t.Run(flag, func(t *testing.T) {
			path := testutil.SeedCommands(t, testCmd, build)
			t.Setenv("JUST_TEST_CLI", "1")
			run := func() *exec.Cmd { return exec.Command(os.Args[0], "-test.run=^TestRunnerCLI$", "--", flag, "build") }
			checkRunnerOutput(t, run(), 0, "Command 'build' deleted successfully.\n")
			testutil.CheckCommands(t, path, testCmd)
			checkRunnerOutput(t, run(), 1, "Error: command 'build' not found.\n")
			testutil.CheckCommands(t, path, testCmd)
			testutil.CheckCommands(t, path+".bak", testCmd, build)
		})
	}
}
