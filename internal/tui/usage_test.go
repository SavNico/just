package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
	"github.com/SavNico/just/internal/testutil"
	tea "github.com/charmbracelet/bubbletea"
)

func TestUsageRanking(t *testing.T) {
	var commands []domain.CommandInfo
	for _, alias := range []string{"go", "go-a", "go-b", "go-c", "go-d", "go-e", "go-f"} {
		commands = append(commands, domain.CommandInfo{Title: alias, Command: "echo " + alias})
	}
	path := testutil.SeedCommands(t, commands...)
	for i, alias := range []string{"go-e", "go-e", "go-c", "go-d"} {
		if err := storage.RecordRun(domain.Execution{Alias: alias, At: time.Unix(int64(i), 0), Delegated: true}); err != nil {
			t.Fatal(err)
		}
	}
	m := key(press(searchMenu(t), "go-f"), tea.KeyCtrlF)
	m = key(m, tea.KeyCtrlU)
	if press(m, "enter").commandToRun != "go-f" {
		t.Fatalf("favorite should lead an empty query: %s", m.View())
	}
	m = press(searchMenu(t), "go")
	for _, alias := range []string{"go", "go-f", "go-e", "go-d", "go-c", "go-a", "go-b"} {
		if press(m, "enter").commandToRun != alias {
			t.Fatalf("expected %s: %s", alias, m.View())
		}
		if alias == "go-e" && !strings.Contains(m.View(), "2 runs") {
			t.Fatalf("missing count: %s", m.View())
		}
		m = key(m, tea.KeyDown)
	}
	testutil.CheckCommands(t, path, commands...)
}

func TestFavoriteWriteFailure(t *testing.T) {
	path := testutil.SeedCommands(t, build)
	m := searchMenu(t)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "usage"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	m = key(m, tea.KeyCtrlF)
	if !strings.Contains(m.View(), "Favorite failed:") || strings.Contains(m.View(), "★") || press(m, "enter").commandToRun != "build" {
		t.Fatalf("failed toggle changed selection or favorite: %s", m.View())
	}
	testutil.CheckCommands(t, path, build)
}
