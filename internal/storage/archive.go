package storage

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const archiveName = "history.json.gz"

// Preserve the exact bytes of each immutable event, including legacy JSON.
// Its filename is both the identity and the tie-breaker for equal timestamps.
type usageEvent struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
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
