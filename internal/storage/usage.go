package storage

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	return replacePrivate(filepath.Join(dir, kind+"-"+rand.Text()+".json"), data)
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
	files, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return domain.Usage{}, err
	}
	var runs []domain.Execution
	var toggles []string
	for _, file := range files {
		name := file.Name()
		kind, _, _ := strings.Cut(name, "-")
		if (kind != "run" && kind != "favorite") || !strings.HasSuffix(name, ".json") || !file.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return domain.Usage{}, err
		}
		if kind == "favorite" {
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
	return domain.Summarize(runs, toggles), nil
}
