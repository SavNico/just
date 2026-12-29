package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type CommandInfo struct {
	Title       string `json:"title"`
	Command     string `json:"command"`
	Description string `json:"description"`
	Directory   string `json:"directory"`
}

type Config struct {
	Commands []CommandInfo `json:"commands"`
}

func (cfg Config) Validate() error {
	seen := make(map[string]bool)
	for i, cmd := range cfg.Commands {
		if strings.TrimSpace(cmd.Title) == "" || strings.TrimSpace(cmd.Command) == "" {
			return fmt.Errorf("config entry %d needs a title and command", i+1)
		}
		if seen[cmd.Title] {
			return fmt.Errorf("duplicate alias %q in config", cmd.Title)
		}
		seen[cmd.Title] = true
	}
	return nil
}

// ValidAlias applies to new form input. Existing files can contain spaces.
func ValidAlias(title string) bool {
	return strings.TrimSpace(title) != "" && !strings.Contains(title, " ")
}

func (cfg Config) index(title string) int {
	return slices.IndexFunc(cfg.Commands, func(cmd CommandInfo) bool { return cmd.Title == title })
}

func (cfg Config) Lookup(title string) (CommandInfo, bool) {
	i := cfg.index(title)
	if i < 0 {
		return CommandInfo{}, false
	}
	return cfg.Commands[i], true
}

// SortedCommands keeps the stored order intact for completion and undo.
func (cfg Config) SortedCommands() []CommandInfo {
	commands := slices.Clone(cfg.Commands)
	sort.Slice(commands, func(i, j int) bool {
		return commands[i].Title < commands[j].Title
	})
	return commands
}

func (cfg *Config) Upsert(cmd CommandInfo) {
	if i := cfg.index(cmd.Title); i >= 0 {
		cfg.Commands[i] = cmd
	} else {
		cfg.Commands = append(cfg.Commands, cmd)
	}
}

func (cfg *Config) Edit(original string, cmd CommandInfo) error {
	i := cfg.index(original)
	if i < 0 {
		return fmt.Errorf("command '%s' not found", original)
	}
	if cmd.Title != original && cfg.index(cmd.Title) >= 0 {
		return fmt.Errorf("alias '%s' is already in use by another command", cmd.Title)
	}
	cfg.Commands[i] = cmd
	return nil
}

type Deletion struct {
	command CommandInfo
	index   int
}

func (cfg *Config) DeleteAlias(title string, expected *CommandInfo) (*Deletion, error) {
	i := cfg.index(title)
	if i < 0 {
		return nil, fmt.Errorf("command '%s' not found", title)
	}
	if expected != nil && cfg.Commands[i] != *expected {
		return nil, fmt.Errorf("command %q changed; reopen the list to review it", title)
	}
	removed := &Deletion{command: cfg.Commands[i], index: i}
	cfg.Commands = slices.Delete(cfg.Commands, i, i+1)
	return removed, nil
}

func (d Deletion) Restore(cfg *Config) error {
	if cfg.index(d.command.Title) >= 0 {
		return fmt.Errorf("cannot undo: alias %q is already in use", d.command.Title)
	}
	cfg.Commands = slices.Insert(cfg.Commands, min(d.index, len(cfg.Commands)), d.command)
	return nil
}

func getGlobalConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "just", "just.json"), nil
}

func expandTilde(path string) string {
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			rest := strings.TrimPrefix(path, "~")
			rest = strings.TrimPrefix(rest, "/")
			rest = strings.TrimPrefix(rest, "\\")
			if rest == "" {
				return home
			}
			return filepath.Join(home, rest)
		}
	}
	return path
}

func loadConfig(path string) (Config, error) {
	cfg, _, err := readConfig(path)
	return cfg, err
}

func readConfig(path string) (Config, []byte, error) {
	var cfg Config
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if _, statErr := os.Lstat(path); os.IsNotExist(statErr) {
			return cfg, nil, nil
		}
	}
	if err != nil {
		return cfg, nil, err
	}
	// Older versions wrote {"commands":null} after the last deletion.
	var raw struct {
		Commands json.RawMessage `json:"commands"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return cfg, nil, err
	}
	if raw.Commands == nil {
		return cfg, nil, fmt.Errorf("missing commands in %s", path)
	}
	if err := json.Unmarshal(raw.Commands, &cfg.Commands); err != nil {
		return Config{}, nil, err
	}
	return cfg, data, cfg.Validate()
}

func saveConfig(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	_, previous, err := readConfig(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if previous != nil {
		if err := replacePrivate(path+".bak", previous); err != nil {
			return fmt.Errorf("backing up config: %w", err)
		}
	}
	return replacePrivate(path, data)
}

func replacePrivate(path string, data []byte) error {
	// CreateTemp uses 0600. Keep both files on the same filesystem for rename.
	f, err := os.CreateTemp(filepath.Dir(path), ".just-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
