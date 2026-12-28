package domain

import (
	"fmt"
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
	removed := &Deletion{cfg.Commands[i], i}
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
