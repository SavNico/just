package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/testutil"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func searchMenu(t *testing.T) model {
	t.Helper()
	m := press(initialModel(), "j", "j", "j", "j", "enter")
	if m.err != nil || !strings.Contains(m.View(), "Search") || strings.Contains(m.View(), "USAGE") {
		t.Fatalf("expected a dedicated search view, got %v: %s", m.err, m.View())
	}
	return m
}

func key(m model, k tea.KeyType) model {
	next, _ := m.Update(tea.KeyMsg{Type: k})
	return next.(model)
}

func TestSearchHelp(t *testing.T) {
	help := Help(80)
	for _, s := range []string{"-s, --search", "just -s", "-l, --list", "just -l", "--history", "--recent", "--favorites", "Ctrl+F"} {
		if !strings.Contains(help, s) {
			t.Errorf("missing %q from help", s)
		}
	}
}

func TestSearchResults(t *testing.T) {
	commands := []domain.CommandInfo{
		{Title: "aaa", Description: "Deploy Local", Command: "run"},
		{Title: "bbb", Command: "DOcker push latest"},
		{Title: "ccc", Directory: "/dpl", Command: "echo"},
		{Title: "deploy", Command: "make"},
		{Title: "dplx", Command: "prefix"},
		{Title: "dpl", Command: "exact"},
	}
	path := testutil.SeedCommands(t, commands...)
	m := press(searchMenu(t), "D", "p", "L")
	for _, want := range []string{"dpl", "dplx", "deploy", "aaa", "bbb", "bbb"} {
		next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if next.(model).commandToRun != want || cmd == nil || cmd() != tea.Quit() {
			t.Fatalf("expected to run %q and quit: %s", want, m.View())
		}
		m = key(m, tea.KeyDown)
	}
	if got := press(key(m, tea.KeyUp), "enter").commandToRun; got != "aaa" {
		t.Fatalf("up selected %q", got)
	}
	m = press(m, "j", "k", "e", "d", "x", "y", "u", "q", "f", " ", "up")
	m = key(m, tea.KeyCtrlF)
	if v := m.View(); !strings.Contains(v, "DpLjkedxyuqf up") || !strings.Contains(v, "No matches") {
		t.Fatalf("typing triggered an action: %s", v)
	}
	m = key(press(m, "enter"), tea.KeyCtrlE)
	if m.commandToRun != "" || !strings.Contains(m.View(), "No matches") {
		t.Fatal("acted on an empty result set")
	}
	m = press(key(m, tea.KeyCtrlU), "DpLx", "!")
	m = key(m, tea.KeyBackspace)
	if press(m, "enter").commandToRun != "dplx" || press(m, "esc").state != stateMenu {
		t.Fatal("query correction or Esc failed")
	}
	testutil.CheckCommands(t, path, commands...)
}

func TestSearchViewScroll(t *testing.T) {
	var commands []domain.CommandInfo
	for i := range 50 {
		commands = append(commands, domain.CommandInfo{
			Title: fmt.Sprintf("job%02d", i), Command: fmt.Sprintf("echo %d\n", i) + strings.Repeat("世", 90),
			Description: strings.Repeat("界", 90), Directory: "/src",
		})
	}
	testutil.SeedCommands(t, commands...)
	m := searchMenu(t)
	for range 49 {
		m = key(m, tea.KeyDown)
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 32, Height: 9}} {
		next, _ := m.Update(size)
		v := next.View()
		if lipgloss.Width(v) > size.Width || lipgloss.Height(v) > size.Height {
			t.Errorf("view exceeds %+v: %s", size, v)
		}
		for _, want := range []string{"❯ job49", "echo 49", "/src", "Ctrl+E", "Ctrl+Y", "Ctrl+F", "Esc", "Enter"} {
			if !strings.Contains(v, want) {
				t.Errorf("missing %q: %s", want, v)
			}
		}
	}
}

func TestSearchFavorite(t *testing.T) {
	path := testutil.SeedCommands(t, build, testCmd)
	m := key(searchMenu(t), tea.KeyDown)
	m = key(m, tea.KeyCtrlF)
	if !strings.Contains(m.View(), "❯ test ★") || !strings.Contains(m.View(), "0 runs") || press(m, "enter").commandToRun != "test" {
		t.Fatalf("favorite lost selection: %s", m.View())
	}
	m = searchMenu(t)
	if press(m, "enter").commandToRun != "test" || !strings.Contains(m.View(), "❯ test ★") {
		t.Fatalf("favorite not restored first: %s", m.View())
	}
	m = key(m, tea.KeyCtrlF)
	if strings.Contains(m.View(), "★") || press(m, "enter").commandToRun != "test" || press(searchMenu(t), "enter").commandToRun != "build" {
		t.Fatalf("unfavorite lost selection or order: %s", m.View())
	}
	testutil.CheckCommands(t, path, build, testCmd)
}

func TestSearchCopy(t *testing.T) {
	original := domain.CommandInfo{Title: "script", Command: "echo one\necho two", Directory: "/src"}
	path := testutil.SeedCommands(t, build, original)
	m := press(searchMenu(t), "scr")
	var copied []string
	m.search.copy = func(s string) error {
		copied = append(copied, s)
		if len(copied) == 2 {
			return fmt.Errorf("clipboard unavailable")
		}
		return nil
	}
	for _, want := range []string{"Copied", "clipboard unavailable"} {
		m = key(m, tea.KeyCtrlY)
		if !strings.Contains(m.View(), want) || m.commandToRun != "" || m.err != nil {
			t.Fatalf("expected %q without leaving search: %s", want, m.View())
		}
	}
	m = key(press(m, "!"), tea.KeyCtrlY)
	if len(copied) != 2 || copied[0] != original.Command || copied[1] != original.Command || !strings.Contains(m.View(), "No matches") {
		t.Fatalf("unexpected copies: %q", copied)
	}
	testutil.CheckCommands(t, path, build, original)
}

func TestSearchDirectCancel(t *testing.T) {
	testutil.SeedCommands(t)
	m := searchMenu(t)
	m.fromCLI = true
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !strings.Contains(m.View(), "No commands") || cmd == nil || cmd() != tea.Quit() || next.(model).commandToRun != "" {
		t.Fatal("Esc from empty CLI search must quit without executing")
	}
}

func TestSearchEdit(t *testing.T) {
	path := testutil.SeedCommands(t, build, testCmd)
	m := key(press(searchMenu(t), "Tst"), tea.KeyCtrlE)
	if m.state != stateEditDirectoryInput || m.editCommand != "go test" {
		t.Fatal("edit did not target filtered selection")
	}
	m = press(m, "esc")
	if !strings.Contains(m.View(), "Tst") || press(m, "enter").commandToRun != "test" {
		t.Fatal("edit cancellation lost the search")
	}
	m = press(key(m, tea.KeyCtrlE), "enter", " -v", "enter", "enter", "enter")
	if m.err != nil || !strings.Contains(m.View(), "go test -v") || m.commandToRun != "" {
		t.Fatalf("expected refreshed preview after edit: %v %s", m.err, m.View())
	}
	testutil.CheckCommands(t, path, build, domain.CommandInfo{Title: "test", Command: "go test -v"})
}
