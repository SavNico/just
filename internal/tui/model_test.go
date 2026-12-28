package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SavNico/just/internal/domain"
)

func TestInitialModel(t *testing.T) {
	m := initialModel()
	if m.state != stateMenu {
		t.Errorf("expected initial state stateMenu (%d), got %d", stateMenu, m.state)
	}

	expectedChoices := []string{"Add Command", "Edit Command", "List Commands", "Delete Command", "Search Commands", "Exit"}
	if len(m.choices) != len(expectedChoices) {
		t.Fatalf("expected %d choices, got %d", len(expectedChoices), len(m.choices))
	}
	for i, ch := range expectedChoices {
		if m.choices[i] != ch {
			t.Errorf("choice %d expected %q, got %q", i, ch, m.choices[i])
		}
	}
}

func TestStartEditing(t *testing.T) {
	m := initialModel()
	cmd := domain.CommandInfo{
		Title:       "myalias",
		Command:     "npm start",
		Description: "Run dev server",
		Directory:   "/projects/frontend",
	}

	updatedModel, _ := m.startEditing(cmd)
	if updatedModel.state != stateEditDirectoryInput {
		t.Errorf("expected state stateEditDirectoryInput, got %d", updatedModel.state)
	}
	if updatedModel.editingOriginalTitle != "myalias" {
		t.Errorf("expected editingOriginalTitle 'myalias', got %q", updatedModel.editingOriginalTitle)
	}
	if updatedModel.editDirectory != "/projects/frontend" {
		t.Errorf("expected editDirectory '/projects/frontend', got %q", updatedModel.editDirectory)
	}
	if updatedModel.editCommand != "npm start" {
		t.Errorf("expected editCommand 'npm start', got %q", updatedModel.editCommand)
	}
	if updatedModel.editTitle != "myalias" {
		t.Errorf("expected editTitle 'myalias', got %q", updatedModel.editTitle)
	}
	if updatedModel.editDesc != "Run dev server" {
		t.Errorf("expected editDesc 'Run dev server', got %q", updatedModel.editDesc)
	}
	if updatedModel.textInput.Value() != "/projects/frontend" {
		t.Errorf("expected textInput pre-filled with directory, got %q", updatedModel.textInput.Value())
	}
}

func TestExpandTilde(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("HOME", temp)
	t.Setenv("USERPROFILE", temp)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("unable to get user home dir")
	}

	res := expandTilde("~/Desktop")
	expected := filepath.Join(home, "Desktop")
	if res != expected {
		t.Errorf("expected %q, got %q", expected, res)
	}

	resWindowsSlash := expandTilde(`~\Desktop`)
	if resWindowsSlash != expected {
		t.Errorf("expected %q, got %q", expected, resWindowsSlash)
	}

	resBareTilde := expandTilde("~")
	if resBareTilde != home {
		t.Errorf("expected %q, got %q", home, resBareTilde)
	}

	noTilde := "/var/log"
	if expandTilde(noTilde) != noTilde {
		t.Errorf("expected %q, got %q", noTilde, expandTilde(noTilde))
	}
}

func TestWrapText(t *testing.T) {
	text := "one two three four five"
	lines := wrapText(text, 10)
	if len(lines) == 0 {
		t.Fatal("expected wrapped lines")
	}
	for _, l := range lines {
		if len(l) > 10 {
			t.Errorf("line %q exceeds limit 10", l)
		}
	}
}

func TestPadRight(t *testing.T) {
	padded := padRight("test", 8)
	if len(padded) != 8 {
		t.Errorf("expected length 8, got %d", len(padded))
	}
	if !strings.HasPrefix(padded, "test") {
		t.Errorf("expected prefix 'test', got %q", padded)
	}
}
