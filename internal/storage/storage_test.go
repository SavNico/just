package storage_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
	"github.com/SavNico/just/internal/testutil"
)

func TestPrivateAtomicConfigAndBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "just", "just.json")
	cfg := domain.Config{Commands: []domain.CommandInfo{{Title: "build", Command: "make"}}}
	if err := storage.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	stat := func(path string) os.FileInfo {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Errorf("%s has mode %o", path, info.Mode().Perm())
		}
		return info
	}
	original := stat(path)
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatal("first save should not create a backup")
	}
	const legacy = "{\"commands\":null}\n"
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	if err := storage.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if os.SameFile(original, stat(path)) || testutil.ReadFile(t, path+".bak") != legacy {
		t.Fatal("expected atomic replacement and exact previous bytes")
	}
	backup := stat(path + ".bak")
	previous := testutil.ReadFile(t, path)
	if err := storage.Save(path, domain.Config{}); err != nil {
		t.Fatal(err)
	}
	if os.SameFile(backup, stat(path+".bak")) || testutil.ReadFile(t, path+".bak") != previous {
		t.Fatal("backup was not atomically refreshed")
	}
}

func TestSaveRejectsInvalidConfig(t *testing.T) {
	for _, bad := range []string{"{", "null", `{ "other": [] }`, `{"commands":[null]}`, `{"commands":[{"title":"a","command":"one"},{"title":"a","command":"two"}]}`} {
		t.Run(bad, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "just.json")
			for file, data := range map[string]string{path: bad, path + ".bak": `{"commands":[]}`} {
				if err := os.WriteFile(file, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := storage.Save(path, domain.Config{}); err == nil || testutil.ReadFile(t, path) != bad || testutil.ReadFile(t, path+".bak") != `{"commands":[]}` {
				t.Fatal("save must reject invalid input without changing either file")
			}
		})
	}
}

func TestConfigLoadSave(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "just.json")

	// Test loading nonexistent file returns empty config
	cfg, err := storage.Load(configPath)
	if err != nil {
		t.Fatalf("expected no error for nonexistent file, got: %v", err)
	}
	if len(cfg.Commands) != 0 {
		t.Fatalf("expected 0 commands, got: %d", len(cfg.Commands))
	}

	// Test saving config
	sampleCmds := []domain.CommandInfo{
		{
			Title:       "build",
			Command:     "go build -o app",
			Description: "Compile the application",
			Directory:   "/tmp",
		},
		{
			Title:       "test",
			Command:     "go test ./...",
			Description: "Run test suite",
			Directory:   "",
		},
	}
	cfg.Commands = sampleCmds
	if err := storage.Save(configPath, cfg); err != nil {
		t.Fatalf("failed to save config: %v", err)
	}

	// Test loading saved config
	loadedCfg, err := storage.Load(configPath)
	if err != nil {
		t.Fatalf("failed to load saved config: %v", err)
	}
	if len(loadedCfg.Commands) != 2 {
		t.Fatalf("expected 2 commands, got: %d", len(loadedCfg.Commands))
	}
	if loadedCfg.Commands[0].Title != "build" || loadedCfg.Commands[1].Title != "test" {
		t.Fatalf("unexpected commands in loaded config: %+v", loadedCfg.Commands)
	}
}
