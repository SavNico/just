package cli

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/SavNico/just/internal/testutil"
)

func TestUpdateCLI(t *testing.T) {
	if len(os.Args) > 2 && os.Args[2] == "--" {
		selfUpdate = func(current string, install bool) (string, error) {
			if current != version || install != (os.Args[3] == "--update") {
				return "", errors.New("incorrect update mode")
			}
			if os.Getenv("JUST_TEST_RELEASE") == "error" {
				return "", errors.New("checksum mismatch")
			}
			return os.Getenv("JUST_TEST_RELEASE"), nil
		}
		os.Exit(Run(os.Args[3:]))
	}
	if testing.Short() {
		t.Skip("runs CLI subprocesses")
	}
	path := testutil.SeedCommands(t, build)
	before := testutil.ReadFile(t, path)
	for _, tt := range []struct {
		args, release, out, stderr string
		code                       int
	}{
		{"--check-update", "v1.0.0", "Update available: " + version + " -> v1.0.0. Run just --update to install.\n", "", 0},
		{"--update", "v1.0.0", "Updated just from " + version + " to v1.0.0.\n", "", 0},
		{"--update", "", "just " + version + " is up to date.\n", "", 0},
		{"--check-update", "error", "", "Error: checksum mismatch\n", 1},
		{"--update", "error", "", "Error: checksum mismatch\n", 1},
		{"--update extra", "error", "", "Usage: just --update\n", 1},
		{"--check-update extra", "error", "", "Usage: just --check-update\n", 1},
		{"--version", "error", "just version " + version + "\n", "", 0},
		{"-v", "error", "just version " + version + "\n", "", 0},
	} {
		t.Run(tt.args+"/"+tt.release, func(t *testing.T) {
			t.Setenv("JUST_TEST_RELEASE", tt.release)
			cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestUpdateCLI$", "--"}, strings.Fields(tt.args)...)...)
			var stderr strings.Builder
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tt.code || string(out) != tt.out || stderr.String() != tt.stderr {
				t.Errorf("exit %v, %v: stdout=%q stderr=%q", cmd.ProcessState, err, out, stderr.String())
			}
			if testutil.ReadFile(t, path) != before {
				t.Fatal("configuration changed")
			}
		})
	}
	t.Setenv("JUST_TEST_CLI", "1")
	help := usageOutput(t, "--help")
	for _, flag := range []string{"--version", "--check-update", "--update", "--list", "--completion"} {
		if !strings.Contains(help, flag) {
			t.Errorf("missing %s in help", flag)
		}
	}
	checkRunnerOutput(t, usageCLI("-h"), 0, help)
	checkRunnerOutput(t, usageCLI("--history"), 0, "No entries yet.\n")
}
