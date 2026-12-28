package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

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
	return cfg, data, cfg.validate()
}

func (cfg Config) validate() error {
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

func saveConfig(path string, cfg Config) error {
	if err := cfg.validate(); err != nil {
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

func (cfg Config) index(title string) int {
	return slices.IndexFunc(cfg.Commands, func(cmd CommandInfo) bool { return cmd.Title == title })
}

type deletion struct {
	command CommandInfo
	index   int
}

func (cfg *Config) deleteAlias(title string, expected *CommandInfo) (*deletion, error) {
	i := cfg.index(title)
	if i < 0 {
		return nil, fmt.Errorf("command '%s' not found", title)
	}
	if expected != nil && cfg.Commands[i] != *expected {
		return nil, fmt.Errorf("command %q changed; reopen the list to review it", title)
	}
	removed := &deletion{cfg.Commands[i], i}
	cfg.Commands = slices.Delete(cfg.Commands, i, i+1)
	return removed, nil
}

func (d deletion) restore(cfg *Config) error {
	if cfg.index(d.command.Title) >= 0 {
		return fmt.Errorf("cannot undo: alias %q is already in use", d.command.Title)
	}
	cfg.Commands = slices.Insert(cfg.Commands, min(d.index, len(cfg.Commands)), d.command)
	return nil
}
