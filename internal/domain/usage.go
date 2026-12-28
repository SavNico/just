package domain

import (
	"slices"
	"time"
)

// A successful shell handoff has no observable command result.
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
	stats := u.ByAlias[alias]
	stats.Favorite = !stats.Favorite
	u.ByAlias[alias] = stats
}

// Summarize orders runs newest first, independent of filesystem order.
func Summarize(runs []Execution, toggles []string) Usage {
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
