package storage

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/SavNico/just/internal/domain"
)

func usageDir() (string, error) {
	path, err := GlobalPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "usage"), nil
}

// Publish immutable events, never read-modify-write a shared counter. Toggles
// commute, so even simultaneous changes don't need a lock or a shared clock.
func writeEvent(kind string, value any) error {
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

func RecordRun(run domain.Execution) error {
	return writeEvent("run", run)
}

func ToggleFavorite(alias string) error {
	return writeEvent("favorite", alias)
}

func LoadUsage() (domain.Usage, error) {
	dir, err := usageDir()
	if err != nil {
		return domain.Usage{}, err
	}
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return domain.Summarize(nil, nil), nil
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
func usageSnapshot(dir string, compact bool) (domain.Usage, error) {
	lock, err := lockUsage(dir, compact)
	if err != nil {
		return domain.Usage{}, err
	}
	defer lock.Close()

	files, err := os.ReadDir(dir)
	if err != nil {
		return domain.Usage{}, err
	}
	var loose []string
	for _, file := range files {
		if eventKind(file.Name()) != "" && file.Type().IsRegular() {
			loose = append(loose, file.Name())
		}
	}
	if compact && len(loose) < 128 {
		return domain.Usage{}, nil
	}
	events, err := readEvents(dir, loose)
	if err != nil {
		return domain.Usage{}, err
	}
	var runs []domain.Execution
	var toggles []string
	for _, event := range events {
		name, data := event.Name, event.Data
		if eventKind(name) == "favorite" {
			var alias string
			if json.Unmarshal(data, &alias) != nil || alias == "" {
				return domain.Usage{}, fmt.Errorf("invalid favorite in %s", name)
			}
			toggles = append(toggles, alias)
		} else {
			var run domain.Execution
			if json.Unmarshal(data, &run) != nil || run.Alias == "" || run.At.IsZero() || run.Delegated != (run.Result == nil) {
				return domain.Usage{}, fmt.Errorf("invalid execution in %s", name)
			}
			runs = append(runs, run)
		}
	}
	if compact {
		// Non-UTF-8 Unix names remain readable but cannot round-trip through JSON.
		for _, name := range loose {
			if !utf8.ValidString(name) {
				return domain.Usage{}, fmt.Errorf("cannot archive non-UTF-8 filename %q", name)
			}
		}
		return domain.Usage{}, compactEvents(dir, lock, events, loose)
	}
	return domain.Summarize(runs, toggles), nil
}
