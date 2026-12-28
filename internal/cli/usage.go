package cli

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/SavNico/just/internal/domain"
	"github.com/SavNico/just/internal/storage"
	"github.com/SavNico/just/internal/tui"
)

func listUsage(flag string) int {
	usage, err := storage.LoadUsage()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error loading usage:", err)
		return 1
	}
	if flag == "--history" {
		if len(usage.History) == 0 {
			fmt.Println("No entries yet.")
			return 0
		}
		fmt.Println("ALIAS\tTIME (UTC)\tDURATION\tEXIT")
		for _, run := range usage.History {
			fmt.Printf("%s\t%s\n", tui.SingleLine(run.Alias), runDetails(run))
		}
		return 0
	}

	_, cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	commands := slices.DeleteFunc(cfg.SortedCommands(), func(cmd domain.CommandInfo) bool {
		stats := usage.ByAlias[cmd.Title]
		if flag == "--favorites" {
			return !stats.Favorite
		}
		return stats.Count == 0
	})
	if flag == "--recent" {
		slices.SortStableFunc(commands, func(a, b domain.CommandInfo) int {
			return usage.ByAlias[b.Title].Last.At.Compare(usage.ByAlias[a.Title].Last.At)
		})
	}
	if len(commands) == 0 {
		fmt.Println("No entries yet.")
		return 0
	}
	fmt.Println("ALIAS\tRUNS\tLAST RUN (UTC)\tDURATION\tEXIT")
	for _, cmd := range commands {
		stats := usage.ByAlias[cmd.Title]
		fmt.Printf("%s\t%d\t%s\n", tui.SingleLine(cmd.Title), stats.Count, runDetails(stats.Last))
	}
	return 0
}

func runDetails(run domain.Execution) string {
	if run.At.IsZero() {
		return "-\t-\t-"
	}
	at := run.At.UTC().Format(time.RFC3339Nano)
	if run.Delegated {
		return at + "\t-\tdelegated"
	}
	return fmt.Sprintf("%s\t%s\t%d", at, run.Result.Duration, run.Result.ExitCode)
}
