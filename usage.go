package main

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	archiveName       = "history.json.gz"
	compactThreshold  = 128
)

// Execution records one invocation. A successful shell handoff has no
// observable command result, so Delegated is true and Result is nil.
type Execution struct {
	Alias     string    `json:"alias"`
	At        time.Time `json:"at"`
	Delegated bool      `json:"delegated,omitempty"`
	Result    *Result   `json:"result,omitempty"`
}

type Result struct {
	Duration time.Duration `json:"duration_ns"`
	ExitCode int           `json:"exit_code"`
}

type Stats struct {
	Favorite bool
	Count    int
	Last     Execution
}

type Usage struct {
	History []Execution
	ByAlias map[string]Stats
}

func (u *Usage) ToggleFavorite(alias string) {
	if u.ByAlias == nil {
		u.ByAlias = make(map[string]Stats)
	}
	stats := u.ByAlias[alias]
	stats.Favorite = !stats.Favorite
	u.ByAlias[alias] = stats
}

// summarizeUsage orders runs newest first, independent of filesystem order.
func summarizeUsage(runs []Execution, toggles []string) Usage {
	slices.SortStableFunc(runs, func(a, b Execution) int { return b.At.Compare(a.At) })
	u := Usage{History: runs, ByAlias: make(map[string]Stats)}
	for _, run := range runs {
		stats := u.ByAlias[run.Alias]
		if stats.Count == 0 {
			stats.Last = run
		}
		stats.Count++
		u.ByAlias[run.Alias] = stats
	}
	for _, alias := range toggles {
		u.ToggleFavorite(alias)
	}
	return u
}

type usageEvent struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

func usageDir() (string, error) {
	path, err := getGlobalConfigPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "usage"), nil
}

// Publish immutable events, never read-modify-write a shared counter. Toggles
// commute, so even simultaneous changes don't need a lock or a shared clock.
func writeUsageEvent(kind string, value any) error {
	dir, err := usageDir()
	if err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := replacePrivate(filepath.Join(dir, kind+"-"+rand.Text()+".json"), data); err != nil {
		return err
	}
	// The event is already committed. Reporting a maintenance failure could
	// cause a caller to retry a toggle and cancel it out.
	_, _ = usageSnapshot(dir, true)
	return nil
}

func recordRun(run Execution) error {
	return writeUsageEvent("run", run)
}

func toggleFavorite(alias string) error {
	return writeUsageEvent("favorite", alias)
}

func loadUsage() (Usage, error) {
	dir, err := usageDir()
	if err != nil {
		return Usage{}, err
	}
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return summarizeUsage(nil, nil), nil
	}
	return usageSnapshot(dir, false)
}

func eventKind(name string) string {
	// A backslash is a valid filename character on Unix.
	if filepath.Base(name) != name || strings.ContainsRune(name, 0) {
		return ""
	}
	kind, _, _ := strings.Cut(name, "-")
	if (kind == "run" || kind == "favorite") && strings.HasSuffix(name, ".json") {
		return kind
	}
	return ""
}

// Readers and compactors must see a single archive generation and its loose
// files. New events can still be atomically published outside this lock.
func usageSnapshot(dir string, compact bool) (Usage, error) {
	lock, err := lockUsage(dir, compact)
	if err != nil {
		return Usage{}, err
	}
	defer lock.Close()

	files, err := os.ReadDir(dir)
	if err != nil {
		return Usage{}, err
	}
	var loose []string
	for _, file := range files {
		if eventKind(file.Name()) != "" && file.Type().IsRegular() {
			loose = append(loose, file.Name())
		}
	}
	if compact && len(loose) < compactThreshold {
		return Usage{}, nil
	}
	events, err := readEvents(dir, loose)
	if err != nil {
		return Usage{}, err
	}
	var runs []Execution
	var toggles []string
	for _, event := range events {
		name, data := event.Name, event.Data
		if eventKind(name) == "favorite" {
			var alias string
			if json.Unmarshal(data, &alias) != nil || alias == "" {
				return Usage{}, fmt.Errorf("invalid favorite in %s", name)
			}
			toggles = append(toggles, alias)
		} else {
			var run Execution
			if json.Unmarshal(data, &run) != nil || run.Alias == "" || run.At.IsZero() || run.Delegated != (run.Result == nil) {
				return Usage{}, fmt.Errorf("invalid execution in %s", name)
			}
			runs = append(runs, run)
		}
	}
	if compact {
		// Non-UTF-8 Unix names remain readable but cannot round-trip through JSON.
		for _, name := range loose {
			if !utf8.ValidString(name) {
				return Usage{}, fmt.Errorf("cannot archive non-UTF-8 filename %q", name)
			}
		}
		return Usage{}, compactEvents(dir, lock, events, loose)
	}
	return summarizeUsage(runs, toggles), nil
}

func readArchive(path string) ([]usageEvent, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var events []usageEvent
	if err := dec.Decode(&events); err != nil {
		return nil, err
	}
	// Reading to EOF also verifies the gzip trailer and checksum.
	if dec.Decode(new(any)) != io.EOF || len(events) == 0 {
		return nil, fmt.Errorf("invalid archive contents")
	}
	for i, event := range events {
		if eventKind(event.Name) == "" || (i > 0 && events[i-1].Name >= event.Name) {
			return nil, fmt.Errorf("invalid or duplicate event name %q", event.Name)
		}
	}
	return events, nil
}

func readEvents(dir string, loose []string) ([]usageEvent, error) {
	archived, err := readArchive(filepath.Join(dir, archiveName))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", archiveName, err)
	}
	events := archived
	for _, name := range loose {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		// Cleanup may have stopped after publication. Only identical copies
		// are safe to count once and discard at the next compaction.
		i, found := slices.BinarySearchFunc(archived, name, func(e usageEvent, key string) int {
			return strings.Compare(e.Name, key)
		})
		if found {
			if !bytes.Equal(archived[i].Data, data) {
				return nil, fmt.Errorf("conflicting usage event %s", name)
			}
			continue
		}
		events = append(events, usageEvent{Name: name, Data: data})
	}
	slices.SortFunc(events, func(a, b usageEvent) int { return strings.Compare(a.Name, b.Name) })
	return events, nil
}

func compactEvents(dir string, lock *os.File, events []usageEvent, loose []string) error {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if err := json.NewEncoder(w).Encode(events); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	if err := replacePrivate(filepath.Join(dir, archiveName), buf.Bytes()); err != nil {
		return err
	}
	if err := syncUsageDir(lock); err != nil {
		return err
	}
	// Never derive deletion paths from the archive. Only remove the regular
	// files actually read from this directory in this snapshot.
	for _, name := range loose {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}
