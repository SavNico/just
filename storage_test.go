package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPrivateAtomicConfigAndBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "just", "just.json")
	cfg := Config{Commands: []CommandInfo{{Title: "build", Command: "make"}}}
	if err := saveConfig(path, cfg); err != nil {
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
	if err := saveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	if os.SameFile(original, stat(path)) || readFile(t, path+".bak") != legacy {
		t.Fatal("expected atomic replacement and exact previous bytes")
	}
	backup := stat(path + ".bak")
	previous := readFile(t, path)
	if err := saveConfig(path, Config{}); err != nil {
		t.Fatal(err)
	}
	if os.SameFile(backup, stat(path+".bak")) || readFile(t, path+".bak") != previous {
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
			if err := saveConfig(path, Config{}); err == nil || readFile(t, path) != bad || readFile(t, path+".bak") != `{"commands":[]}` {
				t.Fatal("save must reject invalid input without changing either file")
			}
		})
	}
}
