package testutil

import (
	"os"
	"slices"
	"testing"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
)

func SeedCommands(t *testing.T, commands ...domain.CommandInfo) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path, err := storage.GlobalPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.Save(path, domain.Config{Commands: commands}); err != nil {
		t.Fatal(err)
	}
	return path
}

func CheckCommands(t *testing.T, path string, want ...domain.CommandInfo) {
	t.Helper()
	cfg, err := storage.Load(path)
	if err != nil || !slices.Equal(cfg.Commands, want) {
		t.Fatalf("got %+v, %v; want %+v", cfg.Commands, err, want)
	}
}

func ReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
