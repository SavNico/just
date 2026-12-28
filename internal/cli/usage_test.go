package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
	"github.com/SavNico/just/internal/testutil"
)

func usageCLI(args ...string) *exec.Cmd {
	return exec.Command(os.Args[0], append([]string{"-test.run=^TestRunnerCLI$", "--"}, args...)...)
}

func usageOutput(t *testing.T, flag string) string {
	t.Helper()
	cmd := usageCLI(flag)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || stderr.Len() != 0 {
		t.Fatalf("%s: %v stdout=%q stderr=%q", flag, err, out, stderr.String())
	}
	return string(out)
}

func TestUsageCLI(t *testing.T) {
	if testing.Short() {
		t.Skip("runs CLI subprocesses")
	}
	t.Setenv("JUST_TEST_CLI", "1")
	t.Setenv("JUST_RUN_FILE", "")
	ok, fail := `printf 'output:%s'`, `printf diagnostic >&2; exit 17`
	if runtime.GOOS == "windows" {
		ok = `function show { [Console]::Write('output:' + $args[0]) }; show`
		fail = `[Console]::Error.Write('diagnostic'); exit 17`
	}
	path := testutil.SeedCommands(t, domain.CommandInfo{Title: "ok", Command: ok}, domain.CommandInfo{Title: "fail", Command: fail})
	before := testutil.ReadFile(t, path)
	for _, flag := range []string{"--history", "--recent", "--favorites"} {
		checkRunnerOutput(t, usageCLI(flag), 0, "No entries yet.\n")
	}
	checkRunnerOutput(t, usageCLI("missing"), 1, "Error: command 'missing' not found.\nRun 'just -l' to see all available commands.\n")
	checkRunnerOutput(t, usageCLI("ok", "private-arg"), 0, "output:private-arg")
	cmd := usageCLI("fail")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil || cmd.ProcessState.ExitCode() != 17 || len(out) != 0 || stderr.String() != "diagnostic" {
		t.Fatalf("failure: %v stdout=%q stderr=%q", err, out, stderr.String())
	}
	runFile := filepath.Join(t.TempDir(), "run")
	t.Setenv("JUST_RUN_FILE", runFile)
	checkRunnerOutput(t, usageCLI("ok"), 0, "")
	if testutil.ReadFile(t, runFile) != ok {
		t.Fatal("handoff changed the command")
	}
	history := usageOutput(t, "--history")
	lines := strings.Split(history, "\n")
	if len(lines) != 5 || lines[0] != "ALIAS\tTIME (UTC)\tDURATION\tEXIT" || lines[4] != "" {
		t.Fatalf("unexpected history: %q", history)
	}
	last := time.Now()
	for i, want := range []struct{ alias, code string }{{"ok", "delegated"}, {"fail", "17"}, {"ok", "0"}} {
		fields := strings.Split(lines[i+1], "\t")
		if len(fields) != 4 || fields[0] != want.alias || fields[3] != want.code {
			t.Fatalf("unexpected history row: %q", fields)
		}
		at, err := time.Parse(time.RFC3339Nano, fields[1])
		if err != nil || at.After(last) || at.IsZero() {
			t.Fatalf("unexpected timestamp: %q", fields[1])
		}
		last = at
		if want.code == "delegated" {
			if fields[2] != "-" {
				t.Fatalf("delegation has a duration: %q", fields)
			}
		} else if d, err := time.ParseDuration(fields[2]); err != nil || d <= 0 {
			t.Fatalf("invalid duration: %q", fields[2])
		}
	}
	const header = "ALIAS\tRUNS\tLAST RUN (UTC)\tDURATION\tEXIT\n"
	recent := header + strings.Replace(lines[1], "ok\t", "ok\t2\t", 1) + "\n" + strings.Replace(lines[2], "fail\t", "fail\t1\t", 1) + "\n"
	checkRunnerOutput(t, usageCLI("--recent"), 0, recent)
	checkRunnerOutput(t, usageCLI("--history"), 0, history)
	checkRunnerOutput(t, usageCLI("--favorites"), 0, "No entries yet.\n")
	if testutil.ReadFile(t, path) != before || testutil.ReadFile(t, runFile) != ok {
		t.Fatal("usage changed the config or delegated command")
	}
	dir := filepath.Join(filepath.Dir(path), "usage")
	err = filepath.Walk(dir, func(name string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
			return fmt.Errorf("public usage metadata: %s", name)
		}
		if !info.IsDir() {
			data := name + testutil.ReadFile(t, name)
			for _, private := range []string{"private-arg", "output:", "diagnostic", "printf", "Console"} {
				if strings.Contains(data, private) {
					return fmt.Errorf("stored private data: %s", name)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	checkRunnerOutput(t, usageCLI("--delete", "ok"), 0, "Command 'ok' deleted successfully.\n")
	checkRunnerOutput(t, usageCLI("--recent"), 0, header+strings.Replace(lines[2], "fail\t", "fail\t1\t", 1)+"\n")
	checkRunnerOutput(t, usageCLI("--history"), 0, history)
}

func TestUsageUnavailablePreservesExecution(t *testing.T) {
	if testing.Short() {
		t.Skip("runs CLI subprocesses")
	}
	t.Setenv("JUST_TEST_CLI", "1")
	t.Setenv("JUST_RUN_FILE", "")
	job := domain.CommandInfo{Title: "job", Command: "exit 23"}
	path := testutil.SeedCommands(t, job)
	blocked := filepath.Join(filepath.Dir(path), "usage")
	if err := os.WriteFile(blocked, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	checkRunnerOutput(t, usageCLI("job"), 23, "")
	checkRunnerOutput(t, usageCLI("__complete"), 0, "job\texit 23\n")
	if testutil.ReadFile(t, blocked) != "unchanged" {
		t.Fatal("overwrote unavailable usage path")
	}
	testutil.CheckCommands(t, path, job)
}

func TestConcurrentRuns(t *testing.T) {
	if testing.Short() {
		t.Skip("runs CLI subprocesses")
	}
	testutil.SeedCommands(t, domain.CommandInfo{Title: "job", Command: "exit 0"})
	t.Setenv("JUST_TEST_CLI", "1")
	t.Setenv("JUST_RUN_FILE", "")
	t.Run("concurrent", func(t *testing.T) {
		for i := range 8 {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				checkRunnerOutput(t, usageCLI("job"), 0, "")
			})
		}
	})
	if out := usageOutput(t, "--recent"); !strings.Contains(out, "\njob\t8\t") || !strings.HasSuffix(out, "\t0\n") {
		t.Fatalf("lost concurrent runs: %q", out)
	}
}

func TestFavoritesCLI(t *testing.T) {
	if testing.Short() {
		t.Skip("runs CLI subprocesses")
	}
	t.Setenv("JUST_TEST_CLI", "1")
	path := testutil.SeedCommands(t, build, testCmd)
	for _, alias := range []string{"test", "build", "gone"} {
		if err := storage.ToggleFavorite(alias); err != nil {
			t.Fatal(err)
		}
	}
	run := domain.Execution{Alias: "test", At: time.Unix(1, 0), Result: &domain.Result{Duration: time.Second, ExitCode: 3}}
	if err := storage.RecordRun(run); err != nil {
		t.Fatal(err)
	}
	const header = "ALIAS\tRUNS\tLAST RUN (UTC)\tDURATION\tEXIT\n"
	const row = "test\t1\t1970-01-01T00:00:01Z\t1s\t3\n"
	checkRunnerOutput(t, usageCLI("--favorites"), 0, header+"build\t0\t-\t-\t-\n"+row)
	checkRunnerOutput(t, usageCLI("--recent"), 0, header+row)
	if err := storage.ToggleFavorite("build"); err != nil {
		t.Fatal(err)
	}
	checkRunnerOutput(t, usageCLI("--favorites"), 0, header+row)
	testutil.CheckCommands(t, path, build, testCmd)
	renamed := testCmd
	renamed.Title = "new"
	if err := storage.Save(path, domain.Config{Commands: []domain.CommandInfo{build, renamed}}); err != nil {
		t.Fatal(err)
	}
	checkRunnerOutput(t, usageCLI("--favorites"), 0, "No entries yet.\n")
	checkRunnerOutput(t, usageCLI("--recent"), 0, "No entries yet.\n")
	if err := storage.Save(path, domain.Config{Commands: []domain.CommandInfo{build, testCmd}}); err != nil {
		t.Fatal(err)
	}
	checkRunnerOutput(t, usageCLI("--favorites"), 0, header+row)
}
