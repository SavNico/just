package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
	"github.com/SavNico/just/internal/testutil"
	tea "github.com/charmbracelet/bubbletea"
)

var build = domain.CommandInfo{Title: "build", Command: "make", Description: "Build app", Directory: "/src"}
var testCmd = domain.CommandInfo{Title: "test", Command: "go test"}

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
				path := testutil.SeedCommands(t, testCmd, build)
				m := press(initialModel(), tt.keys...)
				for _, cancel := range []string{"n", "esc"} {
					m = press(m, key, "j", "enter")
					testutil.CheckCommands(t, path, testCmd, build)
					if !strings.Contains(m.View(), `Delete "build"?`) || !strings.Contains(m.View(), "y confirm") {
						t.Fatal("missing confirmation for selected alias")
					}
					m = press(m, cancel, "y")
					if m.state != stateList || m.listCursor != 0 || m.commandToRun != "" {
						t.Fatal("cancel did not return to same selection")
					}
					testutil.CheckCommands(t, path, testCmd, build)
					if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
						t.Fatal("cancel wrote a backup")
					}
				}
				m = press(m, key, "y")
				testutil.CheckCommands(t, path, testCmd)
				if !strings.Contains(m.View(), "u undo") || len(m.commands) != 1 {
					t.Fatal("delete did not refresh list and offer undo")
				}
				m = press(m, "u", "u")
				testutil.CheckCommands(t, path, testCmd, build)
				if m.err != nil || strings.Contains(m.View(), "u undo") {
					t.Fatal("undo was not consumed")
				}
			})
		}
	}
}

func TestUndoOnlyLastDeletePreservesChanges(t *testing.T) {
	path := testutil.SeedCommands(t, testCmd, build)
	m := press(initialModel(), "j", "j", "enter", "j", "d", "y", "x", "y")
	testutil.CheckCommands(t, path)
	if m.listCursor != 0 || !strings.Contains(m.View(), "u undo") {
		t.Fatal("empty list must still offer undo")
	}
	other := domain.CommandInfo{Title: "other", Command: "new"}
	if err := storage.Save(path, domain.Config{Commands: []domain.CommandInfo{other}}); err != nil {
		t.Fatal(err)
	}
	m = press(m, "u", "u")
	testutil.CheckCommands(t, path, build, other)
	if !slices.Equal(m.commands, []domain.CommandInfo{build, other}) {
		t.Fatal("undo did not refresh the list")
	}
}

func TestDeleteErrorsVisibleAndNonDestructive(t *testing.T) {
	for _, name := range []string{"load", "confirm", "backup", "changed alias", "missing alias", "undo conflict", "edit conflict"} {
		t.Run(name, func(t *testing.T) {
			path := testutil.SeedCommands(t, build)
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
				err = storage.Save(path, domain.Config{})
			case "edit conflict":
				keys = []string{"enter"}
				err = storage.Save(path, domain.Config{Commands: []domain.CommandInfo{build, testCmd}})
			default:
				if name == "undo conflict" {
					m = press(m, "y")
					keys = []string{"u"}
				}
				err = storage.Save(path, domain.Config{Commands: []domain.CommandInfo{{Title: build.Title, Command: "different"}}})
			}
			if err != nil {
				t.Fatal(err)
			}
			before := testutil.ReadFile(t, path)
			m = press(m, keys...)
			if m.err == nil || !strings.Contains(m.View(), "Error:") || testutil.ReadFile(t, path) != before {
				t.Fatalf("expected visible error and unchanged config, got %v", m.err)
			}
			if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) > 2 {
				t.Fatalf("unexpected scratch files: %v, %v", files, err)
			}
		})
	}
}

func TestListSelectionAndEdit(t *testing.T) {
	original := build
	original.Directory = ""
	path := testutil.SeedCommands(t, original)
	m := press(initialModel(), "j", "j", "enter")
	if press(m, "enter").commandToRun != "build" {
		t.Fatal("list Enter no longer selects a command to run")
	}
	m = press(m, "e", "enter", "enter", "enter", "enter")
	if !m.editSaved || m.err != nil {
		t.Fatalf("could not save existing command: %v", m.err)
	}
	testutil.CheckCommands(t, path, original)
}
