package storage_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
	"github.com/SavNico/just/internal/testutil"
)

const legacyRun = `{"alias":"job","at":"1970-01-01T00:00:01Z","delegated":true}`

func putUsage(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func legacyUsage(t *testing.T, count int) string {
	t.Helper()
	dir := filepath.Join(filepath.Dir(testutil.SeedCommands(t)), "usage")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for i := range count {
		putUsage(t, dir, fmt.Sprintf("run-%03d.json", i), legacyRun)
	}
	return dir
}

func checkUsage(t *testing.T, runs []domain.Execution, favorites ...string) {
	t.Helper()
	got, err := storage.LoadUsage()
	if err != nil || !reflect.DeepEqual(got, domain.Summarize(runs, favorites)) {
		t.Fatalf("got %d runs, stats %+v, error %v; want %d runs and favorites %v", len(got.History), got.ByAlias, err, len(runs), favorites)
	}
}

func TestLegacyUnixUsageFilename(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("backslash is a path separator")
	}
	dir := legacyUsage(t, 0)
	putUsage(t, dir, `run-back\up.json`, legacyRun)
	putUsage(t, dir, `favorite-back\up.json`, `"job"`)
	runs := []domain.Execution{{Alias: "job", At: time.Unix(1, 0).UTC(), Delegated: true}}
	checkUsage(t, runs, "job")
	for range 126 {
		if err := storage.ToggleFavorite("other"); err != nil {
			t.Fatal(err)
		}
	}
	checkUsage(t, runs, "job", "other", "other")
}

func TestUsageCompaction(t *testing.T) {
	dir := legacyUsage(t, 124)
	archive := filepath.Join(dir, "history.json.gz")
	putUsage(t, dir, "favorite-old.json", `"job"`)
	putUsage(t, dir, "run-z.json", `{"alias":"job","at":"1970-01-01T00:00:01Z","result":{"duration_ns":42,"exit_code":3}}`)
	putUsage(t, dir, "notes.json", "untouched")
	run := domain.Execution{Alias: "job", At: time.Unix(1, 0).UTC(), Delegated: true}
	var runs []domain.Execution
	for range 124 {
		runs = append(runs, run)
	}
	runs = append(runs, domain.Execution{Alias: "job", At: run.At, Result: &domain.Result{Duration: 42, ExitCode: 3}})
	if err := storage.ToggleFavorite("other"); err != nil {
		t.Fatal(err)
	}
	checkUsage(t, runs, "job", "other")
	if _, err := os.Stat(archive); !os.IsNotExist(err) {
		t.Fatalf("unexpected archive below threshold: %v", err)
	}
	if err := storage.ToggleFavorite("job"); err != nil {
		t.Fatal(err)
	}
	checkUsage(t, runs, "other", "job", "job")
	info, err := os.Stat(archive)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("archive mode %o", info.Mode().Perm())
	}

	// Simulate a stop after publication but before the last two removals.
	putUsage(t, dir, "run-000.json", legacyRun)
	putUsage(t, dir, "favorite-old.json", `"job"`)
	putUsage(t, dir, "run-000a.json", `{"alias":"other","at":"1970-01-01T00:00:01Z","delegated":true}`)
	runs = append([]domain.Execution{run, {Alias: "other", At: run.At, Delegated: true}}, runs[1:]...)
	checkUsage(t, runs, "other", "job", "job")
	for i := range 125 {
		next := domain.Execution{Alias: "job", At: time.Unix(int64(i+2), 0).UTC(), Delegated: true}
		if err := storage.RecordRun(next); err != nil {
			t.Fatal(err)
		}
		runs = append(runs, next)
	}
	checkUsage(t, runs, "other", "job", "job")
	if loose, err := filepath.Glob(filepath.Join(dir, "*-*.json")); err != nil || len(loose) != 0 {
		t.Fatalf("loose events after second compaction: %v, %v", loose, err)
	}
	if testutil.ReadFile(t, filepath.Join(dir, "notes.json")) != "untouched" {
		t.Fatal("changed unrelated file")
	}
}

func TestUsageRejectsCorruptionWithoutCleanup(t *testing.T) {
	archived := func(name, data string) string {
		t.Helper()
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		if err := json.NewEncoder(w).Encode([]map[string]any{{"name": name, "data": []byte(data)}}); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	valid := archived("favorite-old.json", `"old"`)
	for _, tt := range []struct{ name, file, data string }{
		{"invalid loose", "run-bad.json", `{}`},
		{"truncated archive", "history.json.gz", valid[:len(valid)-1]},
		{"invalid archived event", "history.json.gz", archived("run-bad.json", `{}`)},
		{"unsafe archive name", "history.json.gz", archived("favorite-../../other.json", `"old"`)},
		{"conflicting duplicate", "history.json.gz", archived("run-000.json", `{"alias":"other","at":"1970-01-01T00:00:01Z","delegated":true}`)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := legacyUsage(t, 127)
			putUsage(t, dir, tt.file, tt.data)
			if err := storage.ToggleFavorite("new"); err != nil {
				t.Fatalf("maintenance changed recording result: %v", err)
			}
			if _, err := storage.LoadUsage(); err == nil {
				t.Fatal("corruption not reported")
			}
			if testutil.ReadFile(t, filepath.Join(dir, tt.file)) != tt.data || testutil.ReadFile(t, filepath.Join(dir, "run-000.json")) != legacyRun {
				t.Fatal("replaced corrupt input or lost old event")
			}
			files, err := filepath.Glob(filepath.Join(dir, "favorite-*.json"))
			if err != nil || len(files) != 1 || testutil.ReadFile(t, files[0]) != `"new"` {
				t.Fatalf("lost new toggle: %v, %v", files, err)
			}
		})
	}
}

func TestUsageConcurrentCompaction(t *testing.T) {
	dir := legacyUsage(t, 127)
	var wg sync.WaitGroup
	for worker := range 4 {
		wg.Go(func() {
			alias := fmt.Sprint(worker)
			for i := range 34 {
				if err := storage.RecordRun(domain.Execution{Alias: alias, At: time.Unix(int64(i), 0), Delegated: true}); err != nil {
					t.Error(err)
					return
				}
				u, err := storage.LoadUsage()
				if err != nil || u.ByAlias["job"].Count != 127 || u.ByAlias[alias].Count != i+1 {
					t.Errorf("inconsistent snapshot: %+v, %v", u.ByAlias, err)
					return
				}
			}
		})
	}
	wg.Wait()
	if u, err := storage.LoadUsage(); err != nil || len(u.History) != 127+4*34 {
		t.Fatalf("got %d runs, %v", len(u.History), err)
	}
	if loose, err := filepath.Glob(filepath.Join(dir, "run-*.json")); err != nil || len(loose) >= 128 {
		t.Fatalf("got %d loose events, %v", len(loose), err)
	}
}
