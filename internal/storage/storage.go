package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SavNico/just/internal/domain"
)

func GlobalPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "just", "just.json"), nil
}

// LoadGlobal returns the path used to load the config for a later Save.
func LoadGlobal() (string, domain.Config, error) {
	path, err := GlobalPath()
	if err != nil {
		return "", domain.Config{}, err
	}
	cfg, err := Load(path)
	return path, cfg, err
}

func Load(path string) (domain.Config, error) {
	cfg, _, err := readConfig(path)
	return cfg, err
}

func readConfig(path string) (domain.Config, []byte, error) {
	var cfg domain.Config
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
		// encoding/json exposes the Go package name for malformed command
		// values. Keep the pre-split diagnostic for existing callers.
		if e, ok := err.(*json.UnmarshalTypeError); ok && e.Struct == "" {
			err = errors.New(strings.Replace(e.Error(), "domain.CommandInfo", "main.CommandInfo", 1))
		}
		return domain.Config{}, nil, err
	}
	return cfg, data, cfg.Validate()
}

func Save(path string, cfg domain.Config) error {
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
