package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSearchFuzzyRankingAndActions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	m := initialModel()
	m.commands = []CommandInfo{
		{Title: "alpha", Command: "echo alpha", Description: "first"},
		{Title: "deploy", Command: "docker up", Description: "ship app"},
		{Title: "logs", Command: "docker logs", Description: "inspect deploy logs"},
	}
	m.startSearch()
	var copied string
	m.search.copy = func(s string) error {
		copied = s
		return nil
	}
	m.search.usage = summarizeUsage([]Execution{
		{Alias: "logs", At: base.Add(time.Minute), Result: &Result{}},
		{Alias: "logs", At: base, Result: &Result{}},
	}, []string{"alpha"})
	m.filterSearch()

	// Empty query ranks favorites first, then frequency, then recency, then alpha
	if m.search.matches[0].command.Title != "alpha" || m.search.matches[1].command.Title != "logs" {
		t.Fatalf("unexpected empty-query order: %+v", m.search.matches)
	}

	// Copy selected command with Ctrl+Y
	res, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})
	m = res.(model)
	if copied != "echo alpha" || m.search.notice != "Copied command" {
		t.Fatalf("unexpected copy result: copied=%q notice=%q", copied, m.search.notice)
	}

	// Fuzzy query 'dpl' matches alias 'deploy' ahead of description match in 'logs'
	for _, r := range "dpl" {
		res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = res.(model)
	}
	if len(m.search.matches) != 2 || m.search.matches[0].command.Title != "deploy" {
		t.Fatalf("unexpected matches for 'dpl': %+v", m.search.matches)
	}

	// Toggle favorite on selected match with Ctrl+F
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlF})
	m = res.(model)
	if !m.search.usage.ByAlias["deploy"].Favorite {
		t.Fatalf("expected deploy to be favorited")
	}
	if !strings.Contains(m.View(), "★") {
		t.Errorf("expected favorite star in search view")
	}

	// Press Enter to run selected command
	res, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = res.(model)
	if m.commandToRun != "deploy" {
		t.Fatalf("expected commandToRun='deploy', got %q", m.commandToRun)
	}
}

func TestCopyToClipboardLinux(t *testing.T) {
	// Wayland prefers wl-copy
	var used string
	err := copyToClipboardOS("hello", "linux", "wayland-0",
		func(name string) (string, error) {
			if name == "wl-copy" {
				return "/usr/bin/wl-copy", nil
			}
			return "", errors.New("not found")
		},
		func(string) error { return errors.New("x11 unavailable") },
		func(name, text string, args ...string) error {
			used = name + ":" + text
			return nil
		},
	)
	if err != nil || used != "wl-copy:hello" {
		t.Fatalf("expected wl-copy:hello, got used=%q err=%v", used, err)
	}

	// No wl-copy and X11 fails -> descriptive error
	err = copyToClipboardOS("hello", "linux", "wayland-0",
		func(string) (string, error) { return "", errors.New("not found") },
		func(string) error { return errors.New("no xclip") },
		func(string, string, ...string) error { return errors.New("should not run") },
	)
	if err == nil || !strings.Contains(err.Error(), "wl-copy") || !strings.Contains(err.Error(), "xclip") {
		t.Fatalf("expected helpful Linux clipboard error, got %v", err)
	}

	// Non-Linux delegates to native writer
	calledNative := false
	err = copyToClipboardOS("hi", "darwin", "", nil, func(s string) error {
		calledNative = s == "hi"
		return nil
	}, nil)
	if err != nil || !calledNative {
		t.Fatalf("expected native write on darwin, err=%v", err)
	}
}
