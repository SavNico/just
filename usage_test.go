package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUsageRecordFavoriteAndCompaction(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if err := recordRun(Execution{Alias: "build", At: base, Result: &Result{Duration: time.Second, ExitCode: 0}}); err != nil {
		t.Fatal(err)
	}
	if err := recordRun(Execution{Alias: "deploy", At: base.Add(time.Minute), Delegated: true}); err != nil {
		t.Fatal(err)
	}
	if err := toggleFavorite("build"); err != nil {
		t.Fatal(err)
	}

	u, err := loadUsage()
	if err != nil {
		t.Fatal(err)
	}
	if len(u.History) != 2 || u.History[0].Alias != "deploy" || !u.History[0].Delegated {
		t.Fatalf("unexpected history: %+v", u.History)
	}
	if !u.ByAlias["build"].Favorite || u.ByAlias["build"].Count != 1 {
		t.Fatalf("unexpected build stats: %+v", u.ByAlias["build"])
	}

	// Trigger compaction at exact threshold (3 existing + 125 new = 128 loose events)
	for i := 0; i < compactThreshold-3; i++ {
		if err := recordRun(Execution{Alias: "build", At: base.Add(time.Duration(i+2) * time.Minute), Result: &Result{Duration: time.Millisecond, ExitCode: 0}}); err != nil {
			t.Fatal(err)
		}
	}
	dir, err := usageDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, archiveName)); err != nil {
		t.Fatalf("expected compacted archive %s: %v", archiveName, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if eventKind(entry.Name()) != "" {
			t.Errorf("expected loose event %s to be compacted", entry.Name())
		}
	}

	// Add 2 more runs on top of the archive to verify combined reads
	for i := 0; i < 2; i++ {
		if err := recordRun(Execution{Alias: "build", At: base.Add(time.Duration(compactThreshold+i) * time.Minute), Result: &Result{Duration: time.Millisecond, ExitCode: 0}}); err != nil {
			t.Fatal(err)
		}
	}

	u, err = loadUsage()
	if err != nil {
		t.Fatal(err)
	}
	if len(u.History) != compactThreshold+1 {
		t.Fatalf("expected %d history entries after compaction, got %d", compactThreshold+1, len(u.History))
	}
	if !u.ByAlias["build"].Favorite {
		t.Fatalf("expected favorite preserved after compaction")
	}
}

func TestUsageCLIFlags(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	path, err := getGlobalConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		Commands: []CommandInfo{
			{Title: "alpha", Command: "echo a"},
			{Title: "beta", Command: "echo b"},
		},
	}
	if err := saveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}

	capture := func(flag string) string {
		t.Helper()
		old := os.Stdout
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Stdout = w
		code := runCLI([]string{flag})
		w.Close()
		os.Stdout = old
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		r.Close()
		if code != 0 {
			t.Fatalf("%s exited %d", flag, code)
		}
		return buf.String()
	}

	if out := capture("--history"); !strings.Contains(out, "No entries yet.") {
		t.Errorf("expected empty history message, got %q", out)
	}

	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	_ = recordRun(Execution{Alias: "alpha", At: base, Result: &Result{Duration: 5 * time.Millisecond, ExitCode: 0}})
	_ = recordRun(Execution{Alias: "beta", At: base.Add(time.Minute), Delegated: true})
	_ = toggleFavorite("alpha")

	if out := capture("--history"); !strings.Contains(out, "beta") || !strings.Contains(out, "delegated") {
		t.Errorf("unexpected --history output: %q", out)
	}
	if out := capture("--favorites"); !strings.Contains(out, "alpha") || strings.Contains(out, "beta") {
		t.Errorf("unexpected --favorites output: %q", out)
	}
	recent := capture("--recent")
	if strings.Index(recent, "beta") > strings.Index(recent, "alpha") {
		t.Errorf("expected beta before alpha in --recent output: %q", recent)
	}
}
