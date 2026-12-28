package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

var build = CommandInfo{Title: "build", Command: "make", Description: "Build app", Directory: "/src"}
var testCmd = CommandInfo{Title: "test", Command: "go test"}

func seedCommands(t *testing.T, commands ...CommandInfo) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path, err := getGlobalConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := saveConfig(path, Config{Commands: commands}); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkCommands(t *testing.T, path string, want ...CommandInfo) {
	t.Helper()
	cfg, err := loadConfig(path)
	if err != nil || !slices.Equal(cfg.Commands, want) {
		t.Fatalf("got %+v, %v; want %+v", cfg.Commands, err, want)
	}
}

func press(m model, keys ...string) model {
	for _, key := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
		switch key {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		}
		next, _ := m.Update(msg)
		m = next.(model)
	}
	return m
}

func TestDeleteConfirmation(t *testing.T) {
	for _, tt := range []struct {
		menu string
		keys []string
	}{
		{"Edit Command", []string{"j", "enter"}},
		{"List Commands", []string{"j", "j", "enter"}},
		{"Delete Command", []string{"j", "j", "j", "enter"}},
	} {
		for _, key := range []string{"d", "x", "enter"} {
			if key == "enter" && tt.menu != "Delete Command" {
				continue
			}
			t.Run(tt.menu+"/"+key, func(t *testing.T) {
				path := seedCommands(t, testCmd, build)
				m := press(initialModel(), tt.keys...)
				for _, cancel := range []string{"n", "esc"} {
					m = press(m, key, "j", "enter")
					checkCommands(t, path, testCmd, build)
					if !strings.Contains(m.View(), `Delete "build"?`) || !strings.Contains(m.View(), "y confirm") {
						t.Fatal("missing confirmation for selected alias")
					}
					m = press(m, cancel, "y")
					if m.state != stateList || m.listCursor != 0 || m.commandToRun != "" {
						t.Fatal("cancel did not return to same selection")
					}
					checkCommands(t, path, testCmd, build)
					if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
						t.Fatal("cancel wrote a backup")
					}
				}
				m = press(m, key, "y")
				checkCommands(t, path, testCmd)
				if !strings.Contains(m.View(), "u undo") || len(m.commands) != 1 {
					t.Fatal("delete did not refresh list and offer undo")
				}
				m = press(m, "u", "u")
				checkCommands(t, path, testCmd, build)
				if m.err != nil || strings.Contains(m.View(), "u undo") {
					t.Fatal("undo was not consumed")
				}
			})
		}
	}
}

func TestUndoOnlyLastDeletePreservesChanges(t *testing.T) {
	path := seedCommands(t, testCmd, build)
	m := press(initialModel(), "j", "j", "enter", "j", "d", "y", "x", "y")
	checkCommands(t, path)
	if m.listCursor != 0 || !strings.Contains(m.View(), "u undo") {
		t.Fatal("empty list must still offer undo")
	}
	other := CommandInfo{Title: "other", Command: "new"}
	if err := saveConfig(path, Config{Commands: []CommandInfo{other}}); err != nil {
		t.Fatal(err)
	}
	m = press(m, "u", "u")
	checkCommands(t, path, build, other)
	if !slices.Equal(m.commands, []CommandInfo{build, other}) {
		t.Fatal("undo did not refresh the list")
	}
}

func TestDeleteErrorsVisibleAndNonDestructive(t *testing.T) {
	for _, name := range []string{"load", "confirm", "backup", "changed alias", "missing alias", "undo conflict", "edit conflict"} {
		t.Run(name, func(t *testing.T) {
			path := seedCommands(t, build)
			m := initialModel()
			if name != "load" {
				m = press(m, "j", "j", "enter")
				if name == "edit conflict" {
					m = press(m, "e", "enter", "enter")
					m.textInput.SetValue("test")
					m = press(m, "enter")
				} else {
					m = press(m, "d")
				}
			}
			keys := []string{"y"}
			var err error
			switch name {
			case "load", "confirm":
				if name == "load" {
					keys = []string{"j", "j", "enter"}
				}
				err = os.WriteFile(path, []byte("{"), 0600)
			case "backup":
				err = os.Mkdir(path+".bak", 0700)
			case "missing alias":
				err = saveConfig(path, Config{})
			case "edit conflict":
				keys = []string{"enter"}
				err = saveConfig(path, Config{Commands: []CommandInfo{build, testCmd}})
			default:
				if name == "undo conflict" {
					m = press(m, "y")
					keys = []string{"u"}
				}
				err = saveConfig(path, Config{Commands: []CommandInfo{{Title: build.Title, Command: "different"}}})
			}
			if err != nil {
				t.Fatal(err)
			}
			before := readFile(t, path)
			m = press(m, keys...)
			if m.err == nil || !strings.Contains(m.View(), "Error:") || readFile(t, path) != before {
				t.Fatalf("expected visible error and unchanged config, got %v", m.err)
			}
			if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) > 2 {
				t.Fatalf("unexpected scratch files: %v, %v", files, err)
			}
		})
	}
}

func TestConfigConsumers(t *testing.T) {
	if testing.Short() {
		t.Skip("runs CLI subprocesses")
	}
	original := build
	original.Directory = ""
	path := seedCommands(t, original)
	t.Setenv("JUST_TEST_CLI", "1")
	run := func(args ...string) *exec.Cmd {
		return exec.Command(os.Args[0], append([]string{"-test.run=^TestRunnerCLI$", "--"}, args...)...)
	}
	checkRunnerOutput(t, run("__complete"), 0, "build\tBuild app\n")
	checkRunnerOutput(t, run("-e", "missing"), 1, "Error: command 'missing' not found.\nRun 'just -l' to see all available commands.\n")
	m := press(initialModel(), "j", "j", "enter")
	if press(m, "enter").commandToRun != "build" {
		t.Fatal("list Enter no longer selects a command to run")
	}
	m = press(m, "e", "enter", "enter", "enter", "enter")
	if !m.editSaved || m.err != nil {
		t.Fatalf("could not save existing command: %v", m.err)
	}
	checkCommands(t, path, original)
	if err := saveConfig(path, Config{}); err != nil {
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
	if err == nil || cmd.ProcessState.ExitCode() != 1 || len(out) != 0 || stderr.String() != "Error loading config: unexpected end of JSON input\n" || readFile(t, path) != "{" {
		t.Fatalf("completion: %v stdout=%q stderr=%q", err, out, stderr.String())
	}
}

func TestDeleteCLI(t *testing.T) {
	if testing.Short() {
		t.Skip("runs CLI subprocess")
	}
	for _, flag := range []string{"-d", "--delete"} {
		t.Run(flag, func(t *testing.T) {
			path := seedCommands(t, testCmd, build)
			t.Setenv("JUST_TEST_CLI", "1")
			run := func() *exec.Cmd { return exec.Command(os.Args[0], "-test.run=^TestRunnerCLI$", "--", flag, "build") }
			checkRunnerOutput(t, run(), 0, "Command 'build' deleted successfully.\n")
			checkCommands(t, path, testCmd)
			checkRunnerOutput(t, run(), 1, "Error: command 'build' not found.\n")
			checkCommands(t, path, testCmd)
			checkCommands(t, path+".bak", testCmd, build)
		})
	}
}
